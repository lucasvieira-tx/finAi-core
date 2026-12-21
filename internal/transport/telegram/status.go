package telegram

import (
	"context"
	"errors"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
	"github.com/lucasvieira-tx/finAi-core/internal/backup"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// StatusDB é o que o /status lê do banco (implementado por postgres.Store).
type StatusDB interface {
	Check(ctx context.Context) error
	DatabaseSize(ctx context.Context) (int64, error)
	LastJobRuns(ctx context.Context) ([]sqlcgen.LastJobRunsRow, error)
}

// Status reúne as fontes do /status (ADR 0016 §2). Scheduler nil = agendador desligado.
type Status struct {
	Version      string
	Started      time.Time
	DB           StatusDB
	BackupFile   string
	BackupMaxAge time.Duration
	Usage        UsageSource
	Errors24h    func() int
	Scheduler    interface{ LastTick() time.Time }
	Location     *time.Location
	Now          func() time.Time // nil = time.Now
}

// RegisterStatus registra o /status.
func RegisterStatus(d *Dispatcher, s Status) {
	if s.Now == nil {
		s.Now = time.Now
	}
	d.HandleCommand(Command{
		Name:        "status",
		Description: "Saúde do bot: banco, backup, jobs e erros",
		Handler: func(ctx context.Context, c *Ctx) error {
			return c.Reply(ctx, Reply{Text: s.text(ctx)})
		},
	})
}

// text monta a resposta. Cada parte que falhar vira "indisponível" sem derrubar as outras; os
// erros brutos não aparecem (podem ter detalhes internos).
func (s Status) text(ctx context.Context) string {
	now := s.Now()
	when := func(t time.Time) string { return t.In(s.Location).Format("02/01 15:04") }
	var b strings.Builder

	fmt.Fprintf(&b, "🩺 <b>Status</b>\nfinAi v%s · no ar há %s\n", html.EscapeString(s.Version), since(now.Sub(s.Started)))

	b.WriteString("\n🗄 <b>Banco:</b> ")
	if err := s.DB.Check(ctx); err != nil {
		b.WriteString("⚠️ fora do ar")
	} else if size, err := s.DB.DatabaseSize(ctx); err != nil {
		b.WriteString("ok")
	} else {
		b.WriteString("ok · " + formatBytes(size))
	}

	b.WriteString("\n💾 <b>Backup:</b> ")
	st, err := backup.Read(s.BackupFile)
	switch {
	case errors.Is(err, backup.ErrNotConfigured):
		b.WriteString("não configurado (sem o container de backup)")
	case err != nil:
		b.WriteString("⚠️ não consegui ler o status")
	default:
		if st.LastOK.IsZero() {
			b.WriteString("nenhum ainda")
		} else {
			b.WriteString(when(st.LastOK) + " · " + formatBytes(st.LastSize) + " · cópia externa " + remoteLabel(st.Remote))
		}
		if st.Restore != nil {
			r := "ok"
			if !st.Restore.OK {
				r = "falhou"
			}
			b.WriteString("\n   ensaio de restauração: " + when(st.Restore.At) + " " + r)
		}
		for _, p := range backup.Problems(st, now, s.BackupMaxAge, s.Location) {
			b.WriteString("\n   ⚠️ " + html.EscapeString(p.Text))
		}
	}

	b.WriteString("\n\n⏱ <b>Agendador:</b> ")
	if s.Scheduler == nil {
		b.WriteString("desligado")
	} else if t := s.Scheduler.LastTick(); t.IsZero() {
		b.WriteString("⚠️ ainda não rodou")
	} else {
		age := now.Sub(t)
		mark := ""
		if age > 3*time.Minute {
			mark = "⚠️ "
		}
		b.WriteString(mark + "última volta há " + since(age))
	}
	if runs, err := s.DB.LastJobRuns(ctx); err == nil {
		for _, r := range runs {
			b.WriteString("\n• " + html.EscapeString(r.Job) + ": " + when(r.RanAt))
		}
	}

	b.WriteString("\n\n🤖 <b>IA no mês:</b> ")
	if u, err := s.Usage.MonthUsage(ctx); err != nil {
		b.WriteString("indisponível")
	} else if !u.Enabled {
		b.WriteString("desligada")
	} else {
		b.WriteString(ai.FormatUSD(u.CostMicro) + " de " + ai.FormatUSD(u.BudgetMicro))
		if u.BudgetMicro > 0 {
			fmt.Fprintf(&b, " (%d%%)", u.CostMicro*100/u.BudgetMicro)
		}
	}

	n := s.Errors24h()
	fmt.Fprintf(&b, "\n🚨 <b>Erros nas últimas 24h:</b> %d", n)
	if n > 0 {
		b.WriteString("\n   detalhes: <code>docker compose logs app</code> na VPS")
	}
	return b.String()
}

func remoteLabel(r string) string {
	switch r {
	case backup.RemoteOK:
		return "ok"
	case backup.RemoteFailed:
		return "⚠️ falhou"
	default:
		return "desligada"
	}
}

// since: "3d 4h", "5h 12min", "8min", "20s".
func since(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	switch {
	case d >= 24*time.Hour:
		return fmt.Sprintf("%dd %dh", int(d.Hours())/24, int(d.Hours())%24)
	case d >= time.Hour:
		return fmt.Sprintf("%dh %dmin", int(d.Hours()), int(d.Minutes())%60)
	case d >= time.Minute:
		return fmt.Sprintf("%dmin", int(d.Minutes()))
	default:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
}

// formatBytes: "512 B", "1,5 KB", "12,3 MB", "1,2 GB" (base 1024, vírgula decimal).
func formatBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	v := float64(n)
	unit := "B"
	for _, u := range []string{"KB", "MB", "GB", "TB"} {
		if v < 1024 {
			break
		}
		v /= 1024
		unit = u
	}
	return strings.Replace(fmt.Sprintf("%.1f %s", v, unit), ".", ",", 1)
}
