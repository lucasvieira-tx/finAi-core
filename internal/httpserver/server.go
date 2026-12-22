// Package httpserver expõe os endpoints HTTP do app (health check e, na Fase 2, o webhook).
package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"
)

// HealthChecker verifica uma dependência (ex.: banco). Name aparece na resposta do /healthz.
type HealthChecker interface {
	Name() string
	Check(ctx context.Context) error
}

// Server é o servidor HTTP do app.
type Server struct {
	srv    *http.Server
	mux    *http.ServeMux
	log    *slog.Logger
	checks []HealthChecker
}

// New cria o servidor em addr com os health checks dados.
func New(addr, version string, log *slog.Logger, checks ...HealthChecker) *Server {
	mux := http.NewServeMux()
	s := &Server{log: log, checks: checks, mux: mux}

	mux.HandleFunc("GET /healthz", s.handleHealth(version))

	s.srv = &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	return s
}

// Mount serve h em prefix e em tudo abaixo dele (ex.: o painel, ADR 0018). Chame antes de Run.
func (s *Server) Mount(prefix string, h http.Handler) {
	s.mux.Handle(prefix, h)
	s.mux.Handle(prefix+"/", h)
}

// Handler expõe o roteador (usado em testes).
func (s *Server) Handler() http.Handler { return s.srv.Handler }

// Run escuta até ctx ser cancelado e então encerra de forma limpa em até shutdownTimeout.
func (s *Server) Run(ctx context.Context, shutdownTimeout time.Duration) error {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", s.srv.Addr)
	if err != nil {
		return err
	}
	s.log.Info("servidor HTTP iniciado", "addr", ln.Addr().String())

	errCh := make(chan error, 1)
	go func() { errCh <- s.srv.Serve(ln) }()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	s.log.Info("encerrando servidor HTTP")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := s.srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errCh; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

type healthResponse struct {
	Status  string            `json:"status"`
	Version string            `json:"version"`
	Checks  map[string]string `json:"checks,omitempty"`
}

func (s *Server) handleHealth(version string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		resp := healthResponse{Status: "ok", Version: version}
		code := http.StatusOK
		if len(s.checks) > 0 {
			resp.Checks = make(map[string]string, len(s.checks))
		}
		for _, c := range s.checks {
			if err := c.Check(ctx); err != nil {
				s.log.Warn("health check falhou", "check", c.Name(), "err", err)
				resp.Checks[c.Name()] = "fail"
				resp.Status = "fail"
				code = http.StatusServiceUnavailable
				continue
			}
			resp.Checks[c.Name()] = "ok"
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(resp)
	}
}
