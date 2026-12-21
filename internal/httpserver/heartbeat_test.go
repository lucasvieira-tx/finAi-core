package httpserver

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type stubCheck struct{ err atomic.Pointer[error] }

func (s *stubCheck) Name() string { return "stub" }
func (s *stubCheck) Check(context.Context) error {
	if p := s.err.Load(); p != nil {
		return *p
	}
	return nil
}

func TestHeartbeat(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ping/codigo-secreto" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		hits.Add(1)
	}))
	defer srv.Close()

	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	chk := &stubCheck{}
	h := Heartbeat{URL: srv.URL + "/ping/codigo-secreto", Checks: []HealthChecker{chk}, Log: log, Client: srv.Client()}

	if !h.beat(t.Context()) || hits.Load() != 1 {
		t.Fatalf("batimento saudável não enviado (hits=%d)", hits.Load())
	}
	bad := errors.New("banco fora")
	chk.err.Store(&bad)
	if h.beat(t.Context()) || hits.Load() != 1 {
		t.Error("com verificação falhando não deve enviar")
	}
	chk.err.Store(nil)

	h.URL = srv.URL + "/ping/outro-codigo-secreto"
	if h.beat(t.Context()) {
		t.Error("404 deve contar como falha")
	}
	srv.Close()
	h.URL = srv.URL + "/ping/codigo-secreto"
	if h.beat(t.Context()) {
		t.Error("servidor fora deve contar como falha")
	}
	if strings.Contains(buf.String(), "secreto") {
		t.Errorf("a URL vazou no log: %s", buf.String())
	}

	// Run: envia logo e para com o contexto
	srv2 := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer srv2.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	before := hits.Load()
	_ = Heartbeat{URL: srv2.URL, Interval: 50 * time.Millisecond, Log: log}.Run(ctx)
	if n := hits.Load() - before; n < 2 {
		t.Errorf("Run enviou %d batimentos", n)
	}
}
