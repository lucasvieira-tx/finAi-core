package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

// fakeAI devolve o JSON configurado e guarda a última requisição.
type fakeAI struct {
	out      map[string]any
	err      error
	calls    int
	last     ai.Request
	noImages bool // CanReadImages = false
}

func (f *fakeAI) CanReadImages() bool { return !f.noImages }

func (f *fakeAI) Structured(_ context.Context, req ai.Request, out any) error {
	f.calls++
	f.last = req
	if f.err != nil {
		return f.err
	}
	b, _ := json.Marshal(f.out)
	return json.Unmarshal(b, out)
}

func extraction(kind, amount, date, desc, tag string) map[string]any {
	return map[string]any{"is_transaction": true, "kind": kind, "amount": amount, "date": date, "description": desc, "category_tag": tag}
}

var sp = mustLoc("America/Sao_Paulo")

func mustLoc(name string) *time.Location {
	l, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return l
}

func newFreeText(t *testing.T) (*app.FreeText, *app.Ledger, *fakeAI, time.Time) {
	t.Helper()
	l, _ := newLedger(t)
	now := time.Now().In(sp).Truncate(time.Second)
	f := &fakeAI{}
	return app.NewFreeText(l, f, sp, func() time.Time { return now }), l, f, now
}

func TestInterpretCreatesPending(t *testing.T) {
	ft, l, f, now := newFreeText(t)
	yesterday := now.AddDate(0, 0, -1)
	f.out = extraction("expense", "45,90", yesterday.Format("2006-01-02"), "ifood", "delivery")

	v, err := ft.Interpret(t.Context(), "  gastei 45,90 no ifood ontem ")
	if err != nil {
		t.Fatal(err)
	}
	if !v.Pending() || v.AmountCents != 4590 || v.Kind != app.KindExpense || v.Description != "ifood" || v.Category != "Delivery" {
		t.Errorf("lançamento: %+v", v)
	}
	at := v.OccurredAt.In(sp)
	if at.Format("2006-01-02 15:04") != yesterday.Format("2006-01-02")+" 12:00" {
		t.Errorf("data = %v, quer ontem 12:00", at)
	}

	// o que foi enviado à IA
	if f.last.User != "gastei 45,90 no ifood ontem" || f.last.SchemaName != "lancamento" || f.last.Purpose != "extract_transaction" {
		t.Errorf("requisição: %+v", f.last)
	}
	for _, want := range []string{now.Format("2006-01-02"), "- delivery: Alimentação > Delivery", "- salario: Salário"} {
		if !strings.Contains(f.last.System, want) {
			t.Errorf("prompt sem %q", want)
		}
	}

	// pendente não entra no saldo nem no extrato; confirmado entra
	if bal := balance(t, l); bal != 0 {
		t.Errorf("saldo com pendente = %d", bal)
	}
	if txs, _, _ := l.Statement(t.Context(), 0, 10); len(txs) != 0 {
		t.Errorf("extrato com pendente: %+v", txs)
	}
	if _, err := l.LastCreated(t.Context()); !errors.Is(err, app.ErrNoTransactions) {
		t.Errorf("/desfazer não deve mirar pendentes: %v", err)
	}
	c, err := l.Confirm(t.Context(), v.ID)
	if err != nil || c.Pending() {
		t.Fatalf("Confirm: %+v %v", c, err)
	}
	if bal := balance(t, l); bal != -4590 {
		t.Errorf("saldo = %d", bal)
	}
	if _, err := l.Confirm(t.Context(), v.ID); !errors.Is(err, app.ErrNotPending) {
		t.Errorf("confirmar de novo: %v", err)
	}
	if err := l.Cancel(t.Context(), v.ID); !errors.Is(err, app.ErrNotPending) {
		t.Errorf("cancelar confirmado: %v", err)
	}
}

func balance(t *testing.T, l *app.Ledger) int64 {
	t.Helper()
	bals, err := l.Balances(t.Context())
	if err != nil || len(bals) != 1 {
		t.Fatalf("Balances: %v %v", bals, err)
	}
	return bals[0].Cents
}

func TestInterpretValidation(t *testing.T) {
	ft, _, f, now := newFreeText(t)
	today := now.Format("2006-01-02")

	cases := []struct {
		name    string
		out     map[string]any
		wantErr error
		check   func(app.TxView) bool
	}{
		{"tag inexistente vira Outros", extraction("expense", "10", today, "x", "naoexiste"), nil,
			func(v app.TxView) bool { return v.Category == "Outros" && v.ParentCategory == "" }},
		{"tag de receita numa despesa vira Outros", extraction("expense", "10", today, "x", "salario"), nil,
			func(v app.TxView) bool { return v.Category == "Outros" }},
		{"receita", extraction("income", "1.200", today, "freela do site", "#freelance"), nil,
			func(v app.TxView) bool {
				return v.Kind == app.KindIncome && v.AmountCents == 120000 && v.Category == "Freelance"
			}},
		{"hoje usa a hora atual", extraction("expense", "10", today, "x", "outros"), nil,
			func(v app.TxView) bool { return v.OccurredAt.Equal(now) }},
		{"data futura vira agora", extraction("expense", "10", now.AddDate(0, 0, 2).Format("2006-01-02"), "x", ""), nil,
			func(v app.TxView) bool { return v.OccurredAt.Equal(now) }},
		{"data antiga demais vira agora", extraction("expense", "10", now.AddDate(0, 0, -61).Format("2006-01-02"), "x", ""), nil,
			func(v app.TxView) bool { return v.OccurredAt.Equal(now) }},
		{"data inválida vira agora", extraction("expense", "10", "ontem", "x", ""), nil,
			func(v app.TxView) bool { return v.OccurredAt.Equal(now) }},
		{"60 dias atrás vale", extraction("expense", "10", now.AddDate(0, 0, -60).Format("2006-01-02"), "x", ""), nil,
			func(v app.TxView) bool { return !v.OccurredAt.Equal(now) }},
		{"descrição longa é cortada", extraction("expense", "10", today, strings.Repeat("a", 300), ""), nil,
			func(v app.TxView) bool { return len(v.Description) == app.MaxDescriptionLen }},
		{"não é lançamento", map[string]any{"is_transaction": false, "kind": "expense", "amount": "", "date": "", "description": "", "category_tag": ""},
			app.ErrNotATransaction, nil},
		{"sem valor", extraction("expense", "", today, "x", ""), app.ErrMissingAmount, nil},
		{"valor ilegível", extraction("expense", "dez reais", today, "x", ""), app.ErrMissingAmount, nil},
		{"valor zero", extraction("expense", "0", today, "x", ""), app.ErrMissingAmount, nil},
		{"tipo inválido", extraction("transfer", "10", today, "x", ""), ai.ErrInvalidOutput, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f.out = tc.out
			v, err := ft.Interpret(t.Context(), "texto")
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Errorf("err = %v, quer %v", err, tc.wantErr)
				}
				return
			}
			if err != nil || !tc.check(v) {
				t.Errorf("v=%+v err=%v", v, err)
			}
		})
	}
}

func TestInterpretErrorsBeforeAndFromAI(t *testing.T) {
	ft, _, f, _ := newFreeText(t)
	if _, err := ft.Interpret(t.Context(), strings.Repeat("á", app.MaxFreeTextLen+1)); !errors.Is(err, app.ErrTextTooLong) || f.calls != 0 {
		t.Errorf("texto longo: err=%v chamadas=%d", err, f.calls)
	}
	for _, e := range []error{ai.ErrDisabled, ai.ErrBudgetExceeded, ai.ErrUnavailable} {
		f.err = e
		if _, err := ft.Interpret(t.Context(), "gastei 10"); !errors.Is(err, e) {
			t.Errorf("err = %v, quer %v", err, e)
		}
	}
}

func TestSetCategoryLearnsRule(t *testing.T) {
	ft, l, f, now := newFreeText(t)
	ctx := t.Context()
	today := now.Format("2006-01-02")
	f.out = extraction("expense", "45,90", today, "iFood", "delivery")
	v, err := ft.Interpret(ctx, "ifood 45,90")
	if err != nil {
		t.Fatal(err)
	}

	cats, _ := l.Categories(ctx, app.KindExpense)
	var restaurante, salario int64
	for _, c := range cats {
		if c.Name == "Restaurante" {
			restaurante = c.ID
		}
	}
	inc, _ := l.Categories(ctx, app.KindIncome)
	salario = inc[0].ID

	if _, err := l.SetCategory(ctx, v.ID, salario); !errors.Is(err, app.ErrWrongCategory) {
		t.Errorf("categoria de receita numa despesa: %v", err)
	}
	got, err := l.SetCategory(ctx, v.ID, restaurante)
	if err != nil || got.Category != "Restaurante" || !got.Pending() {
		t.Fatalf("SetCategory: %+v %v", got, err)
	}

	// a regra vale por cima da IA...
	f.out = extraction("expense", "30", today, " IFOOD ", "delivery")
	if v2, err := ft.Interpret(ctx, "ifood 30"); err != nil || v2.Category != "Restaurante" {
		t.Errorf("regra no texto livre: %+v %v", v2, err)
	}
	// ...e no /gasto sem tag, mas não por cima da #tag digitada
	if v3 := add(t, l, app.KindExpense, 100, "ifood", ""); v3.Category != "Restaurante" {
		t.Errorf("regra no /gasto: %+v", v3)
	}
	if v4 := add(t, l, app.KindExpense, 100, "ifood", "lazer"); v4.Category != "Lazer" {
		t.Errorf("#tag digitada deve vencer a regra: %+v", v4)
	}
	// e não vale para receitas
	if v5 := add(t, l, app.KindIncome, 100, "ifood", ""); v5.Category != "Outros" {
		t.Errorf("regra de despesa numa receita: %+v", v5)
	}

	// trocar categoria de um confirmado não é permitido
	if _, err := l.Confirm(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := l.SetCategory(ctx, v.ID, restaurante); !errors.Is(err, app.ErrNotPending) {
		t.Errorf("SetCategory em confirmado: %v", err)
	}
}

func TestCancelPending(t *testing.T) {
	ft, l, f, now := newFreeText(t)
	f.out = extraction("expense", "10", now.Format("2006-01-02"), "x", "")
	v, err := ft.Interpret(t.Context(), "x 10")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Cancel(t.Context(), v.ID); err != nil {
		t.Fatal(err)
	}
	if err := l.Cancel(t.Context(), v.ID); !errors.Is(err, app.ErrNotFound) {
		t.Errorf("cancelar de novo: %v", err)
	}
	if _, err := l.Confirm(t.Context(), v.ID); !errors.Is(err, app.ErrNotFound) {
		t.Errorf("confirmar cancelado: %v", err)
	}
}

func TestRulePattern(t *testing.T) {
	for in, want := range map[string]string{
		"  iFood  Lanche!": "ifood lanche",
		"Padaria São João": "padaria sao joao",
		"uber-x":           "uber x",
		"!!!":              "",
	} {
		if got := app.RulePattern(in); got != want {
			t.Errorf("RulePattern(%q) = %q, quer %q", in, got, want)
		}
	}
}
