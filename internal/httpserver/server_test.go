package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type fakeCheck struct {
	name string
	err  error
}

func (f fakeCheck) Name() string                { return f.name }
func (f fakeCheck) Check(context.Context) error { return f.err }

func get(t *testing.T, h http.Handler, method, path string) (*httptest.ResponseRecorder, healthResponse) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, path, nil))
	var body healthResponse
	if rec.Code != http.StatusMethodNotAllowed {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("resposta não é JSON: %v", err)
		}
	}
	return rec, body
}

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestHealthOK(t *testing.T) {
	s := New(":0", "1.2.3", quiet, fakeCheck{name: "db"})
	rec, body := get(t, s.Handler(), http.MethodGet, "/healthz")
	if rec.Code != http.StatusOK || body.Status != "ok" || body.Version != "1.2.3" || body.Checks["db"] != "ok" {
		t.Errorf("resposta inesperada: %d %+v", rec.Code, body)
	}
}

func TestHealthFail(t *testing.T) {
	s := New(":0", "dev", quiet, fakeCheck{name: "db"}, fakeCheck{name: "x", err: errors.New("caiu")})
	rec, body := get(t, s.Handler(), http.MethodGet, "/healthz")
	if rec.Code != http.StatusServiceUnavailable || body.Status != "fail" || body.Checks["x"] != "fail" || body.Checks["db"] != "ok" {
		t.Errorf("resposta inesperada: %d %+v", rec.Code, body)
	}
}

func TestHealthOnlyGET(t *testing.T) {
	s := New(":0", "dev", quiet)
	rec, _ := get(t, s.Handler(), http.MethodPost, "/healthz")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /healthz = %d, quer 405", rec.Code)
	}
}

func TestRunShutsDownOnCancel(t *testing.T) {
	s := New("127.0.0.1:0", "dev", quiet)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx, time.Second) }()
	cancel()
	if err := <-done; err != nil {
		t.Errorf("Run retornou erro: %v", err)
	}
}
