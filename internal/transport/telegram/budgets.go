package telegram

import (
	"context"
	"errors"
	"fmt"
	"html"
	"strings"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
	"github.com/lucasvieira-tx/finAi-core/internal/domain/money"
)

const (
	usageBudget  = "/orcamento #alimentacao 1500"
	usageBudgets = "/orcamentos [mês]"
	budgetBar    = 10
)

func registerBudgets(d *Dispatcher, h *ledgerHandlers) {
	d.HandleCommand(Command{Name: "orcamento", Description: "Define o orçamento mensal de uma categoria", Usage: usageBudget, Handler: h.setBudget})
	d.HandleCommand(Command{Name: "orcamentos", Description: "Mostra os orçamentos do mês", Usage: usageBudgets, Handler: h.budgets})
}

// parseBudgetArgs lê "#categoria valor" em qualquer ordem; "0" ou "remover" tira o orçamento.
func parseBudgetArgs(args string) (tag string, cents int64, err error) {
	var rest []string
	for _, w := range strings.Fields(args) {
		if len(w) > 1 && w[0] == '#' && tag == "" {
			tag = w[1:]
			continue
		}
		rest = append(rest, w)
	}
	help := fmt.Sprintf("Use <code>%s</code> (valor mensal) ou <code>/orcamento #alimentacao 0</code> para remover.", usageBudget)
	if tag == "" || len(rest) == 0 {
		return "", 0, Userf("%s", help)
	}
	raw := strings.Join(rest, "")
	if strings.EqualFold(raw, "remover") || raw == "0" {
		return tag, 0, nil
	}
	cents, err = money.Parse(raw)
	if err != nil {
		return "", 0, Userf("Valor inválido: <code>%s</code>. %s", html.EscapeString(strings.Join(rest, " ")), help)
	}
	return tag, cents, nil
}

func (h *ledgerHandlers) setBudget(ctx context.Context, c *Ctx) error {
	tag, cents, err := parseBudgetArgs(c.Args)
	if err != nil {
		return err
	}
	s, err := h.l.SetBudget(ctx, tag, cents)
	switch {
	case errors.Is(err, app.ErrNoBudget):
		return Userf("<code>#%s</code> não tem orçamento. Veja /orcamentos.", html.EscapeString(tag))
	case err != nil:
		return ledgerError(err)
	case cents == 0:
		return c.Reply(ctx, Reply{Text: fmt.Sprintf("🗑️ Orçamento de <b>%s</b> removido.", html.EscapeString(s.Category))})
	}
	return c.Reply(ctx, Reply{Text: fmt.Sprintf("🎯 Orçamento de <b>%s</b>: %s por mês.\nNeste mês: %s (%d%%).",
		html.EscapeString(s.Category), money.Format(s.LimitCents), money.Format(s.Spent.Cents), s.Pct)})
}

func (h *ledgerHandlers) budgets(ctx context.Context, c *Ctx) error {
	now := h.now()
	p, err := app.ParseMonth(c.Args, now, h.loc)
	switch {
	case errors.Is(err, app.ErrNotAMonth), errors.Is(err, app.ErrPeriod):
		return Userf("Os orçamentos são por mês: <code>/orcamentos</code>, <code>/orcamentos mês passado</code> ou <code>/orcamentos novembro</code>.")
	case err != nil:
		return queryError(err)
	}
	all, err := h.l.Budgets(ctx, p)
	if err != nil {
		return err
	}
	return c.Reply(ctx, Reply{Text: budgetsText(all, p.Label(now, h.loc))})
}

// budgetsText é a lista do /orcamentos (também usada nos resumos).
func budgetsText(all []app.BudgetStatus, label string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "🎯 <b>Orçamentos · %s</b>", html.EscapeString(label))
	if len(all) == 0 {
		b.WriteString("\n\nNenhum orçamento ainda. Crie com <code>" + usageBudget + "</code>.")
		return b.String()
	}
	var pace []string
	for _, s := range all {
		fmt.Fprintf(&b, "\n\n%s <b>%s</b> — %d%%\n%s %s de %s", budgetIcon(s), html.EscapeString(s.Category), s.Pct,
			bar(s.Pct), money.Format(s.Spent.Cents), money.Format(s.LimitCents))
		if over := s.Over(); over > 0 {
			fmt.Fprintf(&b, " · %s acima", money.Format(over))
		} else {
			fmt.Fprintf(&b, " · restam %s", money.Format(s.Left()))
		}
		if s.PaceCents > s.LimitCents && s.Over() == 0 {
			pace = append(pace, fmt.Sprintf("%s fecha o mês em %s", html.EscapeString(s.Category), money.Format(s.PaceCents)))
		}
	}
	if len(pace) > 0 {
		b.WriteString("\n\n📈 No ritmo atual, " + strings.Join(pace, "; ") + ".")
	}
	return b.String()
}

func budgetIcon(s app.BudgetStatus) string {
	switch {
	case s.Spent.Cents >= s.LimitCents:
		return "🔴"
	case s.Spent.Cents*100 >= s.LimitCents*app.BudgetWarn:
		return "🟡"
	}
	return "🟢"
}

func bar(pct int64) string {
	n := int(min(budgetBar, max(0, pct/10)))
	return strings.Repeat("▓", n) + strings.Repeat("░", budgetBar-n)
}

// budgetAlertText: "⚠️ Alimentação chegou a 82% do orçamento…" ou "🚨 … estourou…".
func budgetAlertText(a app.BudgetAlert) string {
	name := html.EscapeString(a.Category)
	if a.Level == app.BudgetOver {
		return fmt.Sprintf("🚨 <b>%s</b> estourou o orçamento: %s de %s (%s acima).", name,
			money.Format(a.Spent.Cents), money.Format(a.LimitCents), money.Format(a.Over()))
	}
	return fmt.Sprintf("⚠️ <b>%s</b> chegou a %d%% do orçamento: %s de %s (restam %s).", name, a.Pct,
		money.Format(a.Spent.Cents), money.Format(a.LimitCents), money.Format(a.Left()))
}

// sendBudgetAlerts manda os alertas de orçamento depois de um lançamento confirmado ou
// editado. Uma falha aqui não desfaz nada: só vai para o log.
func (h *ledgerHandlers) sendBudgetAlerts(ctx context.Context, c *Ctx, id int64) {
	alerts, err := h.l.BudgetAlerts(ctx, id)
	if err != nil {
		c.d.log.Warn("alertas de orçamento falharam", "err", err)
		return
	}
	for _, a := range alerts {
		if err := c.Reply(ctx, Reply{Text: budgetAlertText(a)}); err != nil {
			c.d.log.Warn("alerta de orçamento não enviado", "err", err)
		}
	}
}
