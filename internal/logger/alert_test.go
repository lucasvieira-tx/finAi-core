package logger

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func drain(a *Alerter) []string {
	var out []string
	for {
		select {
		case s := <-a.queue:
			out = append(out, s)
		default:
			return out
		}
	}
}

func TestAlerter(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	a := NewAlerter(true, func() time.Time { return now })
	var buf bytes.Buffer
	log := slog.New(a.Wrap(NewHandler(&buf, slog.LevelInfo))).With("app", "finai")

	log.Info("tudo bem")
	log.Warn("só aviso")
	jobLog := log.With("job", "recurrences")
	jobLog.Error("agendador: job falhou", "period", "2026-12-21", "err", errors.New("R$ 123,45 <b>"))
	jobLog.Error("agendador: job falhou", "err", errors.New("de novo"))

	got := drain(a)
	if len(got) != 1 {
		t.Fatalf("avisos = %q", got)
	}
	want := "🚨 <b>Erro:</b> agendador: job falhou (job recurrences)"
	if got[0] != want {
		t.Errorf("aviso = %q, quer %q", got[0], want)
	}
	if strings.Contains(got[0], "123") || strings.Contains(got[0], "2026-12-21") {
		t.Errorf("atributos vazaram: %q", got[0])
	}
	if !strings.Contains(buf.String(), "R$ 123,45") {
		t.Error("o log em si deve continuar completo")
	}

	// outro componente e atributo do próprio registro
	log.Error("handler falhou", "route", "/gasto", "err", "x")
	if got := drain(a); len(got) != 1 || !strings.HasSuffix(got[0], "(route /gasto)") {
		t.Errorf("rota: %q", got)
	}
	// atributo que não é componente fica de fora; HTML escapado
	log.Error("falha <x>", "user_text", "segredo")
	if got := drain(a); len(got) != 1 || got[0] != "🚨 <b>Erro:</b> falha &lt;x&gt;" {
		t.Errorf("sem componente: %q", got)
	}

	// depois de 1 hora, o mesmo aviso volta
	now = now.Add(AlertEvery)
	jobLog.Error("agendador: job falhou")
	if got := drain(a); len(got) != 1 {
		t.Errorf("depois de 1h: %q", got)
	}
	if n := a.Errors24h(); n != 5 {
		t.Errorf("Errors24h = %d", n)
	}
	now = now.Add(24 * time.Hour)
	if n := a.Errors24h(); n != 0 {
		t.Errorf("Errors24h no dia seguinte = %d", n)
	}
}

func TestAlerterDailyLimit(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	a := NewAlerter(true, func() time.Time { return now })
	log := slog.New(a.Wrap(NewHandler(&bytes.Buffer{}, slog.LevelInfo)))
	var got []string
	for i := range AlertsPerDay + 5 {
		log.Error("erro", "job", string(rune('a'+i)))
		got = append(got, drain(a)...)
	}
	if len(got) != AlertsPerDay {
		t.Fatalf("avisos = %d, quer %d", len(got), AlertsPerDay)
	}
	if !strings.Contains(got[AlertsPerDay-1], "último aviso") {
		t.Errorf("o 20º deve avisar que é o último: %q", got[AlertsPerDay-1])
	}
	if n := a.Errors24h(); n != AlertsPerDay+5 {
		t.Errorf("Errors24h = %d", n)
	}
	now = now.Add(24 * time.Hour)
	log.Error("erro", "job", "z")
	if len(drain(a)) != 1 {
		t.Error("no dia seguinte volta a avisar")
	}
}

func TestAlerterDisabled(t *testing.T) {
	a := NewAlerter(false, nil)
	log := slog.New(a.Wrap(NewHandler(&bytes.Buffer{}, slog.LevelError)))
	log.Error("erro")
	if len(drain(a)) != 0 {
		t.Error("desligado não avisa")
	}
	if a.Errors24h() != 1 {
		t.Error("desligado ainda conta")
	}
}

func TestAlerterRun(t *testing.T) {
	a := NewAlerter(true, nil)
	var logBuf bytes.Buffer
	plain := slog.New(NewHandler(&logBuf, slog.LevelInfo))
	log := slog.New(a.Wrap(NewHandler(&bytes.Buffer{}, slog.LevelInfo)))

	ctx, cancel := context.WithCancel(t.Context())
	sent := make(chan string, 2)
	done := make(chan struct{})
	go func() {
		_ = a.Run(ctx, func(_ context.Context, text string) error {
			sent <- text
			return errors.New("telegram fora https://api.telegram.org/botSEGREDO")
		}, plain)
		close(done)
	}()
	log.Error("primeiro")
	select {
	case s := <-sent:
		if !strings.Contains(s, "primeiro") {
			t.Errorf("enviado %q", s)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("aviso não foi enviado")
	}
	cancel()
	<-done
	if strings.Contains(logBuf.String(), "SEGREDO") {
		t.Errorf("erro do envio não pode ir para o log: %s", logBuf.String())
	}
	if !strings.Contains(logBuf.String(), "aviso de erro") {
		t.Errorf("falha no envio deve ser registrada: %s", logBuf.String())
	}
}
