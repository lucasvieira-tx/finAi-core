package ai

import (
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestRateLimit(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	c, fo, rec := newTestClient(t, completion(`{"kind":"x","amount":"1"}`, "stop", "", 1, 1), func(cfg *Config) {
		cfg.RateLimitPerMinute = 2
		cfg.Now = func() time.Time { return now }
	})
	for i := range 2 {
		if err := c.Structured(t.Context(), req(), &answer{}); err != nil {
			t.Fatalf("chamada %d: %v", i+1, err)
		}
	}
	err := c.Structured(t.Context(), req(), &answer{})
	if !errors.Is(err, ErrRateLimited) || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("3ª chamada: err = %v, quer ErrRateLimited (e ErrUnavailable)", err)
	}
	if len(fo.requests) != 2 || len(rec.calls) != 2 {
		t.Errorf("a recusada não chama nem registra: reqs=%d calls=%d", len(fo.requests), len(rec.calls))
	}
	now = now.Add(time.Minute)
	if err := c.Structured(t.Context(), req(), &answer{}); err != nil {
		t.Errorf("minuto seguinte: %v", err)
	}
}

func TestRateLimitTranscribe(t *testing.T) {
	c, _ := newTranscribeClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"text":"oi"}`))
	}, func(cfg *Config) { cfg.RateLimitPerMinute = 1 })
	if _, err := c.Transcribe(t.Context(), []byte("a"), "voz.ogg", "audio/ogg", 3); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Transcribe(t.Context(), []byte("a"), "voz.ogg", "audio/ogg", 3); !errors.Is(err, ErrRateLimited) {
		t.Errorf("err = %v, quer ErrRateLimited", err)
	}
}
