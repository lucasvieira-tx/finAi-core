package telegram

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

type fakeStatusDB struct {
	down bool
	runs []sqlcgen.LastJobRunsRow
}

func (f fakeStatusDB) Check(context.Context) error {
	if f.down {
		return errors.New("conexão recusada 10.0.0.1")
	}
	return nil
}
func (f fakeStatusDB) DatabaseSize(context.Context) (int64, error) { return 12_900_000, nil }
func (f fakeStatusDB) LastJobRuns(context.Context) ([]sqlcgen.LastJobRunsRow, error) {
	return f.runs, nil
}

type statusUsage struct {
	u   ai.Usage
	err error
}

func (f statusUsage) MonthUsage(context.Context) (ai.Usage, error) { return f.u, f.err }

type fakeTicker time.Time

func (f fakeTicker) LastTick() time.Time { return time.Time(f) }

func TestStatusText(t *testing.T) {
	loc, _ := time.LoadLocation("America/Sao_Paulo")
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, loc)
	dir := t.TempDir()
	path := filepath.Join(dir, "status.json")
	if err := os.WriteFile(path, []byte(`{"ok":true,"at":"2026-12-21T03:30:05-0300","error":"","last_ok":"2026-12-21T03:30:05-0300","last_file":"f","last_size":1572864,"remote":"ok"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "restore.json"), []byte(`{"ok":true,"at":"2026-12-02T04:00:00-0300","file":"f","error":""}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := Status{
		Version: "1.0.0", Started: now.Add(-(3*24 + 4) * time.Hour),
		DB:         fakeStatusDB{runs: []sqlcgen.LastJobRunsRow{{Job: "backup_check", RanAt: time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)}}},
		BackupFile: path, BackupMaxAge: 26 * time.Hour,
		Usage:     statusUsage{u: ai.Usage{Enabled: true, CostMicro: 420_000, BudgetMicro: 5_000_000}},
		Errors24h: func() int { return 0 },
		Scheduler: fakeTicker(now.Add(-20 * time.Second)),
		Location:  loc, Now: func() time.Time { return now },
	}
	got := s.text(t.Context())
	mustContain(t, got,
		"finAi v1.0.0 · no ar há 3d 4h",
		"🗄 <b>Banco:</b> ok · 12,3 MB",
		"💾 <b>Backup:</b> 21/12 03:30 · 1,5 MB · cópia externa ok",
		"ensaio de restauração: 02/12 04:00 ok",
		"⏱ <b>Agendador:</b> última volta há 20s",
		"• backup_check: 21/12 07:00",
		"🤖 <b>IA no mês:</b> US$",
		"(8%)",
		"🚨 <b>Erros nas últimas 24h:</b> 0",
	)
	if strings.Contains(got, "⚠️") || strings.Contains(got, "docker compose logs") {
		t.Errorf("tudo certo não deveria ter avisos:\n%s", got)
	}

	// tudo dando errado
	s.DB = fakeStatusDB{down: true}
	s.BackupFile = "/nao/existe/status.json"
	s.Usage = statusUsage{err: errors.New("x")}
	s.Errors24h = func() int { return 3 }
	s.Scheduler = nil
	got = s.text(t.Context())
	mustContain(t, got, "⚠️ fora do ar", "não configurado", "<b>Agendador:</b> desligado", "<b>IA no mês:</b> indisponível",
		"24h:</b> 3", "docker compose logs app")
	if strings.Contains(got, "10.0.0.1") {
		t.Errorf("erro bruto vazou: %s", got)
	}

	s.Scheduler = fakeTicker(now.Add(-10 * time.Minute))
	mustContain(t, s.text(t.Context()), "⚠️ última volta há 10min")
}

func TestFormatBytesAndSince(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1536: "1,5 KB", 12_900_000: "12,3 MB", 3 << 30: "3,0 GB"} {
		if got := formatBytes(n); got != want {
			t.Errorf("formatBytes(%d) = %q, quer %q", n, got, want)
		}
	}
	for d, want := range map[time.Duration]string{-time.Second: "0s", 59 * time.Second: "59s", 8 * time.Minute: "8min", 5*time.Hour + 12*time.Minute: "5h 12min", 50 * time.Hour: "2d 2h"} {
		if got := since(d); got != want {
			t.Errorf("since(%s) = %q, quer %q", d, got, want)
		}
	}
}
