package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

type fakeRecorder struct {
	mu        sync.Mutex
	calls     []sqlcgen.RecordAICallParams
	baseCost  int64 // custo "já gasto" no mês
	lastSince time.Time
}

func (f *fakeRecorder) RecordAICall(_ context.Context, p sqlcgen.RecordAICallParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, p)
	return nil
}

func (f *fakeRecorder) AIUsageByPurposeSince(_ context.Context, since time.Time) ([]sqlcgen.AIUsageByPurposeSinceRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastSince = since
	var rows []sqlcgen.AIUsageByPurposeSinceRow
	if f.baseCost > 0 {
		rows = append(rows, sqlcgen.AIUsageByPurposeSinceRow{Purpose: "antes", CostMicroUsd: f.baseCost})
	}
	idx := map[string]int{}
	for _, c := range f.calls {
		i, ok := idx[c.Purpose]
		if !ok {
			i = len(rows)
			idx[c.Purpose] = i
			rows = append(rows, sqlcgen.AIUsageByPurposeSinceRow{Purpose: c.Purpose})
		}
		rows[i].Calls++
		rows[i].CostMicroUsd += c.CostMicroUsd
	}
	return rows, nil
}

// fakeOpenAI responde /chat/completions com o que a função devolver.
type fakeOpenAI struct {
	mu       sync.Mutex
	requests []map[string]any
	auth     string
	respond  func(w http.ResponseWriter, r *http.Request)
}

func (f *fakeOpenAI) handler(w http.ResponseWriter, r *http.Request) {
	if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
		http.NotFound(w, r)
		return
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	f.mu.Lock()
	f.requests = append(f.requests, body)
	f.auth = r.Header.Get("Authorization")
	f.mu.Unlock()
	f.respond(w, r)
}

func completion(content, finish, refusal string, in, out int) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "x", "object": "chat.completion", "created": 0, "model": "m",
			"choices": []map[string]any{{
				"index": 0, "finish_reason": finish,
				"message": map[string]any{"role": "assistant", "content": content, "refusal": refusal},
			}},
			"usage": map[string]any{"prompt_tokens": in, "completion_tokens": out, "total_tokens": in + out},
		})
	}
}

func newTestClient(t *testing.T, respond func(http.ResponseWriter, *http.Request), mutate func(*Config)) (*Client, *fakeOpenAI, *fakeRecorder) {
	t.Helper()
	fo := &fakeOpenAI{respond: respond}
	srv := httptest.NewServer(http.HandlerFunc(fo.handler))
	t.Cleanup(srv.Close)
	cfg := Config{
		Enabled: true, APIKey: "sk-test", Model: "modelo-teste",
		PriceInputPer1M: 150_000, PriceOutputPer1M: 600_000, // US$ 0,15 / US$ 0,60 por 1M tokens
		MonthlyBudgetMicro: 5 * MicroPerUSD, Timeout: 2 * time.Second, BaseURL: srv.URL + "/v1/",
	}
	if mutate != nil {
		mutate(&cfg)
	}
	rec := &fakeRecorder{}
	return New(cfg, rec, quiet), fo, rec
}

type answer struct {
	Kind   string `json:"kind"`
	Amount string `json:"amount"`
}

var schema = map[string]any{
	"type": "object", "additionalProperties": false, "required": []string{"kind", "amount"},
	"properties": map[string]any{"kind": map[string]any{"type": "string"}, "amount": map[string]any{"type": "string"}},
}

func req() Request {
	return Request{Purpose: "teste", System: "sys", User: "gastei 45", SchemaName: "answer", Schema: schema}
}

func TestStructuredSuccess(t *testing.T) {
	c, fo, rec := newTestClient(t, completion(`{"kind":"expense","amount":"45,90"}`, "stop", "", 1000, 200), nil)
	var a answer
	if err := c.Structured(t.Context(), req(), &a); err != nil {
		t.Fatalf("Structured: %v", err)
	}
	if a.Kind != "expense" || a.Amount != "45,90" {
		t.Errorf("resposta decodificada: %+v", a)
	}

	// requisição enviada corretamente
	body := fo.requests[0]
	if body["model"] != "modelo-teste" || fo.auth != "Bearer sk-test" {
		t.Errorf("modelo/autenticação: %v %q", body["model"], fo.auth)
	}
	rf, _ := body["response_format"].(map[string]any)
	js, _ := rf["json_schema"].(map[string]any)
	if rf["type"] != "json_schema" || js["strict"] != true || js["name"] != "answer" {
		t.Errorf("response_format: %v", rf)
	}
	if msgs, _ := body["messages"].([]any); len(msgs) != 2 {
		t.Errorf("mensagens: %v", body["messages"])
	}

	// registro: 1000 × 0,15/1M + 200 × 0,60/1M = 150 + 120 = 270 micro-dólares
	if len(rec.calls) != 1 {
		t.Fatalf("esperava 1 registro, veio %d", len(rec.calls))
	}
	r := rec.calls[0]
	if !r.Success || r.ErrorKind != nil || r.InputTokens != 1000 || r.OutputTokens != 200 || r.CostMicroUsd != 270 || r.Purpose != "teste" || r.Model != "modelo-teste" {
		t.Errorf("registro: %+v", r)
	}
}

func TestStructuredFailuresAreRecorded(t *testing.T) {
	cases := []struct {
		name    string
		respond func(http.ResponseWriter, *http.Request)
		want    error
		kind    string
		cost    bool // tokens cobrados mesmo na falha
	}{
		{"recusa", completion("", "stop", "não posso", 50, 5), ErrRefused, "refused", true},
		{"cortada", completion(`{"kind":"exp`, "length", "", 50, 800), ErrTruncated, "truncated", true},
		{"json inválido", completion(`isto não é json`, "stop", "", 50, 5), ErrInvalidOutput, "invalid_output", true},
		{"campo extra", completion(`{"kind":"x","amount":"1","sql":"DROP"}`, "stop", "", 50, 5), ErrInvalidOutput, "invalid_output", true},
		{"http 500", func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, `{"error":{"message":"boom"}}`, http.StatusInternalServerError)
		}, ErrUnavailable, "http_500", false},
		{"http 401", func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, `{"error":{"message":"bad key"}}`, http.StatusUnauthorized)
		}, ErrUnavailable, "http_401", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _, rec := newTestClient(t, tc.respond, nil)
			var a answer
			err := c.Structured(t.Context(), req(), &a)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, quer %v", err, tc.want)
			}
			if len(rec.calls) != 1 {
				t.Fatalf("esperava 1 registro, veio %d", len(rec.calls))
			}
			r := rec.calls[0]
			if r.Success || r.ErrorKind == nil || *r.ErrorKind != tc.kind {
				t.Errorf("registro: success=%v kind=%v, quer kind %s", r.Success, r.ErrorKind, tc.kind)
			}
			if tc.cost != (r.CostMicroUsd > 0) {
				t.Errorf("custo = %d (esperava cobrança=%v)", r.CostMicroUsd, tc.cost)
			}
		})
	}
}

func TestStructuredTimeout(t *testing.T) {
	// o handler "trava" até o cliente desistir (o contexto da requisição é cancelado)
	slow := func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }
	c, _, rec := newTestClient(t, slow, func(cfg *Config) { cfg.Timeout = 150 * time.Millisecond })

	start := time.Now()
	err := c.Structured(t.Context(), req(), &answer{})
	if !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), "timeout") {
		t.Fatalf("err = %v, quer ErrUnavailable (timeout)", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("timeout não respeitado: %v", time.Since(start))
	}
	if len(rec.calls) != 1 || *rec.calls[0].ErrorKind != "timeout" {
		t.Errorf("registro: %+v", rec.calls)
	}
}

func TestBudgetBlocksBeforeCalling(t *testing.T) {
	c, fo, rec := newTestClient(t, completion(`{"kind":"x","amount":"1"}`, "stop", "", 1, 1), nil)
	rec.baseCost = 5 * MicroPerUSD // teto de US$ 5 já atingido

	if err := c.Structured(t.Context(), req(), &answer{}); !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("err = %v, quer ErrBudgetExceeded", err)
	}
	if len(fo.requests) != 0 || len(rec.calls) != 0 {
		t.Errorf("não deveria chamar a OpenAI nem registrar: reqs=%d calls=%d", len(fo.requests), len(rec.calls))
	}
}

func TestDisabled(t *testing.T) {
	c, fo, _ := newTestClient(t, completion(`{}`, "stop", "", 1, 1), func(cfg *Config) { cfg.Enabled = false })
	if c.Enabled() {
		t.Error("Enabled deveria ser false")
	}
	if err := c.Structured(t.Context(), req(), &answer{}); !errors.Is(err, ErrDisabled) {
		t.Fatalf("err = %v, quer ErrDisabled", err)
	}
	if len(fo.requests) != 0 {
		t.Error("não deveria chamar a OpenAI")
	}
}

func TestMonthUsageUsesLocalMonthStart(t *testing.T) {
	loc, _ := time.LoadLocation("America/Sao_Paulo")
	// 01/01 às 01:00 UTC ainda é 31/12 em São Paulo
	now := time.Date(2027, 1, 1, 1, 0, 0, 0, time.UTC)
	c, _, rec := newTestClient(t, completion(`{}`, "stop", "", 1, 1), func(cfg *Config) {
		cfg.Location = loc
		cfg.Now = func() time.Time { return now }
	})
	rec.baseCost = 40_000
	u, err := c.MonthUsage(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 12, 1, 0, 0, 0, 0, loc)
	if !rec.lastSince.Equal(want) || !u.MonthStart.Equal(want) {
		t.Errorf("início do mês = %v, quer %v", rec.lastSince, want)
	}
	if u.CostMicro != 40_000 || u.BudgetMicro != 5*MicroPerUSD || !u.Enabled {
		t.Errorf("uso: %+v", u)
	}
}

func TestUSDHelpers(t *testing.T) {
	ok := map[string]int64{"5": 5_000_000, "0.15": 150_000, "0,15": 150_000, ".6": 600_000, "$2.5": 2_500_000, "0.000001": 1, "10": 10_000_000}
	for in, want := range ok {
		if got, err := ParseUSD(in); err != nil || got != want {
			t.Errorf("ParseUSD(%q) = %d, %v; quer %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "-1", "abc", "1.2.3", "0.0000001", "1,000.00"} {
		if _, err := ParseUSD(in); err == nil {
			t.Errorf("ParseUSD(%q) deveria falhar", in)
		}
	}
	fmts := map[int64]string{0: "US$ 0,00", 1: "< US$ 0,01", 9_999: "< US$ 0,01", 40_000: "US$ 0,04", 5_000_000: "US$ 5,00", 1_234_567: "US$ 1,23", 1_235_000: "US$ 1,24"}
	for in, want := range fmts {
		if got := FormatUSD(in); got != want {
			t.Errorf("FormatUSD(%d) = %q, quer %q", in, got, want)
		}
	}
	if got := Cost(1, 0, 150_000, 0); got != 1 { // 0,15 micro → arredonda para 1
		t.Errorf("Cost arredondamento = %d, quer 1", got)
	}
	if got := Cost(0, 0, 150_000, 600_000); got != 0 {
		t.Errorf("Cost zero = %d", got)
	}
}
