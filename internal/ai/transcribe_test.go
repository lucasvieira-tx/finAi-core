package ai

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestTranscribeCost(t *testing.T) {
	// US$ 0,006/min = 6000 micro/min
	cases := map[int]int64{0: 0, 1: 100, 4: 400, 59: 5900, 60: 6000, 61: 6100}
	for sec, want := range cases {
		if got := TranscribeCost(sec, 6000); got != want {
			t.Errorf("%ds: %d, quer %d", sec, got, want)
		}
	}
	if TranscribeCost(1, 7) != 1 { // arredonda para cima
		t.Error("arredondamento")
	}
}

func newTranscribeClient(t *testing.T, h http.HandlerFunc, mutate func(*Config)) (*Client, *fakeRecorder) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	cfg := Config{
		Enabled: true, APIKey: "sk-test", Model: "m", TranscribeModel: "transcreve-teste",
		PriceTranscribePerMin: 6000, MonthlyBudgetMicro: 5 * MicroPerUSD,
		MediaTimeout: 2 * time.Second, BaseURL: srv.URL + "/v1/",
	}
	if mutate != nil {
		mutate(&cfg)
	}
	rec := &fakeRecorder{}
	return New(cfg, rec, quiet), rec
}

func TestTranscribe(t *testing.T) {
	var gotModel, gotLang, gotName, gotType string
	var gotAudio []byte
	c, rec := newTranscribeClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/transcriptions" {
			http.NotFound(w, r)
			return
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("multipart: %v", err)
		}
		gotModel, gotLang = r.FormValue("model"), r.FormValue("language")
		f, hdr, err := r.FormFile("file")
		if err == nil {
			gotName, gotType = hdr.Filename, hdr.Header.Get("Content-Type")
			gotAudio, _ = io.ReadAll(f)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"text": "  gastei 45 no mercado  "})
	}, nil)

	if !c.CanTranscribe() {
		t.Fatal("deveria transcrever")
	}
	text, err := c.Transcribe(t.Context(), []byte("OggS..."), "voz.ogg", "audio/ogg", 4)
	if err != nil || text != "gastei 45 no mercado" {
		t.Fatalf("Transcribe: %q %v", text, err)
	}
	if gotModel != "transcreve-teste" || gotLang != "pt" || gotName != "voz.ogg" || gotType != "audio/ogg" || string(gotAudio) != "OggS..." {
		t.Errorf("requisição: %q %q %q %q %q", gotModel, gotLang, gotName, gotType, gotAudio)
	}
	if len(rec.calls) != 1 || rec.calls[0].Purpose != PurposeTranscribe || rec.calls[0].CostMicroUsd != 400 || !rec.calls[0].Success || rec.calls[0].Model != "transcreve-teste" {
		t.Errorf("registro: %+v", rec.calls)
	}
}

func TestTranscribeFailures(t *testing.T) {
	ok := func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"text":"x"}`)) }

	c, _ := newTranscribeClient(t, ok, func(c *Config) { c.TranscribeModel = "" })
	if c.CanTranscribe() {
		t.Error("sem modelo não transcreve")
	}
	if _, err := c.Transcribe(t.Context(), []byte("a"), "v.ogg", "audio/ogg", 1); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("sem modelo: %v", err)
	}
	c, _ = newTranscribeClient(t, ok, func(c *Config) { c.Enabled = false })
	if _, err := c.Transcribe(t.Context(), []byte("a"), "v.ogg", "audio/ogg", 1); !errors.Is(err, ErrDisabled) {
		t.Errorf("desligada: %v", err)
	}
	c, rec := newTranscribeClient(t, ok, nil)
	rec.baseCost = 5 * MicroPerUSD
	if _, err := c.Transcribe(t.Context(), []byte("a"), "v.ogg", "audio/ogg", 1); !errors.Is(err, ErrBudgetExceeded) {
		t.Errorf("teto: %v", err)
	}

	c, rec = newTranscribeClient(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":{"message":"bad"}}`, http.StatusBadRequest)
	}, nil)
	if _, err := c.Transcribe(t.Context(), []byte("a"), "v.ogg", "audio/ogg", 30); !errors.Is(err, ErrUnavailable) {
		t.Errorf("http 400: %v", err)
	}
	if len(rec.calls) != 1 || rec.calls[0].Success || *rec.calls[0].ErrorKind != "http_400" || rec.calls[0].CostMicroUsd != 0 {
		t.Errorf("registro da falha: %+v", rec.calls)
	}

	c, rec = newTranscribeClient(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
	}, func(c *Config) { c.MediaTimeout = 100 * time.Millisecond })
	if _, err := c.Transcribe(t.Context(), []byte("a"), "v.ogg", "audio/ogg", 1); !errors.Is(err, ErrUnavailable) {
		t.Errorf("timeout: %v", err)
	}
	if len(rec.calls) != 1 || *rec.calls[0].ErrorKind != "timeout" {
		t.Errorf("registro do timeout: %+v", rec.calls)
	}
}
