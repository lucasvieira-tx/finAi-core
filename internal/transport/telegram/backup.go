package telegram

import (
	"context"
	"errors"
	"html"
	"log/slog"
	"strings"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/backup"
)

// BackupCheckJob é o job "backup_check" (ADR 0016 §1): lê o status do container de backup e avisa
// o dono do que estiver errado. Sem a pasta do status (app sem o container), não faz nada.
func BackupCheckJob(d *Dispatcher, path string, maxAge time.Duration, loc *time.Location, log *slog.Logger) func(context.Context, time.Time) error {
	return func(ctx context.Context, now time.Time) error {
		st, err := backup.Read(path)
		if errors.Is(err, backup.ErrNotConfigured) {
			log.Info("verificação do backup pulada: pasta do status não existe")
			return nil
		}
		var problems []backup.Problem
		if err != nil {
			problems = []backup.Problem{{Text: "não consegui ler o status do backup", Error: err.Error()}}
		} else {
			problems = backup.Problems(st, now, maxAge, loc)
		}
		if len(problems) == 0 {
			return nil
		}
		return d.Notify(ctx, Reply{Text: backupProblemsText(problems)})
	}
}

func backupProblemsText(ps []backup.Problem) string {
	var b strings.Builder
	b.WriteString("⚠️ <b>Backup</b>")
	for _, p := range ps {
		b.WriteString("\n• " + html.EscapeString(p.Text))
		if p.Error != "" {
			e := p.Error
			if r := []rune(e); len(r) > 200 {
				e = string(r[:200]) + "…"
			}
			b.WriteString("\n  <code>" + html.EscapeString(e) + "</code>")
		}
	}
	b.WriteString("\n\nDetalhes: <code>docker compose logs backup</code> na VPS e o guia de operação, seção Backup.")
	return b.String()
}
