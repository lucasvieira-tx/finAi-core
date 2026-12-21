package telegram

import (
	"context"
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
	"github.com/lucasvieira-tx/finAi-core/internal/app"
	"github.com/lucasvieira-tx/finAi-core/internal/domain/money"
	"github.com/lucasvieira-tx/finAi-core/internal/report"
)

const (
	relatorioUsage = "/relatorio [mês]"
	reportMonthMsg = "O relatório é de um mês: <code>/relatorio</code>, <code>/relatorio mês passado</code>, " +
		"<code>/relatorio novembro</code> ou <code>/relatorio 11/2025</code>."
	reportCategories = 8
	monthAbbrev      = "janfevmarabrmaijunjulagosetoutnovdez"
)

// Reporter monta o relatório do mês (implementado por *app.Ledger).
type Reporter interface {
	Report(ctx context.Context, p app.Period) (app.Report, error)
	Now() time.Time
	Location() *time.Location
}

type reportHandlers struct {
	d  *Dispatcher
	r  Reporter
	ai app.StructuredAI // nil = sem insights
}

// RegisterReports registra o /relatorio e o botão 📊 Relatório (rel:aamm). client pode ser nil.
func RegisterReports(d *Dispatcher, r Reporter, client app.StructuredAI) {
	h := &reportHandlers{d: d, r: r, ai: client}
	d.HandleCommand(Command{
		Name: "relatorio", Description: "Relatório do mês com gráficos", Usage: relatorioUsage,
		Handler: h.command,
	})
	d.HandleCallback("rel", h.callback)
}

func (h *reportHandlers) command(ctx context.Context, c *Ctx) error {
	p, err := app.ParseMonth(c.Args, h.r.Now(), h.r.Location())
	switch {
	case errors.Is(err, app.ErrNotAMonth), errors.Is(err, app.ErrPeriod):
		return Userf("%s", reportMonthMsg)
	case err != nil:
		return queryError(err)
	}
	return h.send(ctx, c, p, "")
}

// reportData é o dado do botão: "aamm".
func reportData(p app.Period, loc *time.Location) string {
	f := p.From.In(loc)
	return fmt.Sprintf("rel:%02d%02d", f.Year()%100, int(f.Month()))
}

func (h *reportHandlers) callback(ctx context.Context, c *Ctx) error {
	data := strings.TrimPrefix(c.CallbackData, "rel:")
	n, err := strconv.Atoi(data)
	if len(data) != 4 || err != nil || n%100 < 1 || n%100 > 12 {
		return Userf("Botão inválido.")
	}
	now, loc := h.r.Now(), h.r.Location()
	first := time.Date(2000+n/100, time.Month(n%100), 1, 0, 0, 0, 0, loc)
	if first.After(now) {
		return Userf("Esse mês ainda não começou.")
	}
	_ = c.Answer(ctx, "Gerando o relatório…")
	return h.send(ctx, c, app.MonthPeriod(first, now, loc), "")
}

// outbox é para onde vai o relatório: a conversa (*Ctx) ou uma notificação (resumo mensal).
type outbox interface {
	Reply(ctx context.Context, r Reply) error
	SendPhoto(ctx context.Context, p Photo) (string, error)
}

// notifyBox manda para o dono, sem uma mensagem a que responder.
type notifyBox struct{ d *Dispatcher }

func (n notifyBox) Reply(ctx context.Context, r Reply) error { return n.d.Notify(ctx, r) }

func (n notifyBox) SendPhoto(ctx context.Context, p Photo) (string, error) {
	return "", n.d.NotifyPhoto(ctx, p)
}

// send envia o texto (com extra no fim) e, depois, os dois gráficos. Um gráfico que falha não
// impede o resto.
func (h *reportHandlers) send(ctx context.Context, c outbox, p app.Period, extra string) error {
	rep, err := h.r.Report(ctx, p)
	if err != nil {
		return ledgerError(err)
	}
	now, loc := h.r.Now(), h.r.Location()
	empty := rep.Income.Count == 0 && rep.Expense.Count == 0
	var insights []string
	var insightsErr error
	switch {
	case empty:
	case h.ai == nil:
		insightsErr = ai.ErrDisabled
	default:
		insights, insightsErr = app.Insights(ctx, h.ai, rep, now, loc)
	}
	if err := c.Reply(ctx, Reply{Text: reportText(rep, insights, insightsErr, now, loc) + extra}); err != nil {
		return err
	}

	label := rep.Period.Label(now, loc)
	slices := make([]report.Slice, len(rep.Categories))
	for i, ct := range rep.Categories {
		slices[i] = report.Slice{Label: ct.Name, Cents: ct.Cents}
	}
	months := make([]report.Month, len(rep.Months))
	for i, m := range rep.Months {
		mo := int(m.Month.In(loc).Month()) - 1
		months[i] = report.Month{Label: monthAbbrev[mo*3 : mo*3+3], Income: m.Income, Expense: m.Expense}
	}
	charts := []struct {
		name string
		draw func() ([]byte, error)
	}{
		{"categorias", func() ([]byte, error) { return report.CategoryChart("Despesas por categoria · "+label, slices) }},
		{"meses", func() ([]byte, error) {
			return report.MonthsChart(fmt.Sprintf("Receitas × despesas · %d meses", len(months)), months)
		}},
	}
	for _, ch := range charts {
		png, err := ch.draw()
		if errors.Is(err, report.ErrNoData) {
			continue
		}
		if err == nil {
			_, err = c.SendPhoto(ctx, Photo{Data: png, MIME: "image/png"})
		}
		if err != nil {
			h.d.log.Warn("gráfico do relatório falhou", "chart", ch.name, "err", err)
		}
	}
	return nil
}

func reportText(r app.Report, insights []string, insightsErr error, now time.Time, loc *time.Location) string {
	label := html.EscapeString(r.Period.Label(now, loc))
	prev := html.EscapeString(r.PrevPeriod.Label(now, loc))
	var b strings.Builder
	fmt.Fprintf(&b, "📊 <b>Relatório · %s</b>", label)
	if r.Partial {
		fmt.Fprintf(&b, "\n<i>Mês em andamento: até %s, comparado ao mesmo trecho de %s.</i>", now.In(loc).Format("02/01"), prev)
	}
	if r.Income.Count == 0 && r.Expense.Count == 0 {
		fmt.Fprintf(&b, "\n\nNenhuma receita ou despesa em %s.", label)
		return b.String()
	}
	line := func(icon, name string, cur, before int64) {
		fmt.Fprintf(&b, "\n%s %s: <b>%s</b>", icon, name, money.Format(cur))
		if c := comparison(cur, before); c != "" {
			fmt.Fprintf(&b, " · %s vs. %s", c, prev)
		}
	}
	b.WriteString("\n")
	line("💰", "Receitas", r.Income.Cents, r.PrevIncome.Cents)
	line("💸", "Despesas", r.Expense.Cents, r.PrevExpense.Cents)
	fmt.Fprintf(&b, "\n🟰 Saldo: <b>%s</b> (%s: %s)", money.Format(r.Balance()), prev, money.Format(r.PrevBalance()))

	if len(r.Categories) > 0 {
		b.WriteString("\n\n<b>Despesas por categoria</b>")
		for i, ct := range r.Categories {
			if i == reportCategories {
				var rest int64
				for _, o := range r.Categories[i:] {
					rest += o.Cents
				}
				fmt.Fprintf(&b, "\n… e mais %d: %s", len(r.Categories)-i, money.Format(rest))
				break
			}
			fmt.Fprintf(&b, "\n%d. %s — %s · %d%%", i+1, html.EscapeString(ct.Name), money.Format(ct.Cents), percent(ct.Cents, r.Expense.Cents))
			if c := comparison(ct.Cents, ct.PrevCents); c != "" {
				fmt.Fprintf(&b, " · %s", c)
			} else if ct.PrevCents == 0 {
				b.WriteString(" · nova")
			}
		}
	}
	if len(r.Largest) > 0 {
		b.WriteString("\n\n<b>Maiores gastos</b>")
		for i, e := range r.Largest {
			fmt.Fprintf(&b, "\n%d. %s — %s", i+1, money.Format(e.Cents), html.EscapeString(e.Description))
			if e.Category != "" {
				fmt.Fprintf(&b, " · %s", html.EscapeString(e.Category))
			}
			fmt.Fprintf(&b, " · %s", e.OccurredAt.In(loc).Format("02/01"))
		}
	}
	if len(r.Bills) > 0 {
		b.WriteString("\n\n<b>Faturas que fecharam</b>")
		for _, bill := range r.Bills {
			fmt.Fprintf(&b, "\n💳 %s: %s · fechou %s, vence %s", html.EscapeString(bill.Account), money.Format(bill.TotalCents),
				bill.Closing.In(loc).Format("02/01"), bill.Due.In(loc).Format("02/01"))
		}
	}
	b.WriteString("\n\n<b>💡 Insights</b>")
	if insightsErr != nil {
		fmt.Fprintf(&b, "\n<i>%s</i>", insightsNotice(insightsErr))
	}
	for _, s := range insights {
		b.WriteString("\n• " + html.EscapeString(s))
	}
	return b.String()
}

// insightsNotice é o aviso curto quando o relatório sai sem insights (ADR 0013 §5).
func insightsNotice(err error) string {
	switch {
	case errors.Is(err, ai.ErrDisabled):
		return "Sem insights: a IA está desligada."
	case errors.Is(err, ai.ErrBudgetExceeded):
		return "Sem insights: o teto mensal da IA foi atingido (veja /uso)."
	case errors.Is(err, ai.ErrRateLimited):
		return "Sem insights: muitas chamadas à IA neste minuto. Tente de novo daqui a pouco."
	}
	return "Sem insights: a IA não respondeu agora. Tente de novo mais tarde."
}
