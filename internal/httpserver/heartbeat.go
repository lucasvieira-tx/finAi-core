package httpserver

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

// HeartbeatInterval é de quanto em quanto tempo o batimento é enviado (ADR 0016 §2).
const HeartbeatInterval = 5 * time.Minute

// Heartbeat faz um GET em URL a cada Interval enquanto todas as Checks passam. Quem avisa o
// dono quando os GETs param é o serviço externo (ex.: healthchecks.io). A URL costuma conter
// um código secreto: nunca vai para o log, nem dentro de um erro.
type Heartbeat struct {
	URL      string
	Interval time.Duration // padrão HeartbeatInterval
	Checks   []HealthChecker
	Client   *http.Client // padrão: timeout de 10s
	Log      *slog.Logger
}

// Run envia o primeiro batimento agora e depois a cada Interval, até ctx acabar.
func (h Heartbeat) Run(ctx context.Context) error {
	if h.Interval <= 0 {
		h.Interval = HeartbeatInterval
	}
	if h.Client == nil {
		h.Client = &http.Client{Timeout: 10 * time.Second}
	}
	h.Log.Info("batimento externo ligado", "every", h.Interval.String())
	t := time.NewTicker(h.Interval)
	defer t.Stop()
	failing := false
	for {
		ok := h.beat(ctx)
		switch {
		case !ok && !failing:
			failing = true
		case ok && failing:
			failing = false
			h.Log.Info("batimento externo voltou")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// beat devolve se o batimento foi enviado e aceito.
func (h Heartbeat) beat(ctx context.Context) bool {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for _, c := range h.Checks {
		if err := c.Check(cctx); err != nil {
			h.Log.Warn("batimento externo suspenso: verificação falhou", "check", c.Name())
			return false
		}
	}
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, h.URL, nil)
	if err != nil {
		h.Log.Warn("batimento externo: HEARTBEAT_URL inválida")
		return false
	}
	resp, err := h.Client.Do(req)
	if err != nil {
		if ctx.Err() == nil {
			h.Log.Warn("batimento externo: falha ao enviar") // o erro contém a URL
		}
		return false
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 300 {
		h.Log.Warn("batimento externo: resposta inesperada", "status", resp.StatusCode)
		return false
	}
	return true
}
