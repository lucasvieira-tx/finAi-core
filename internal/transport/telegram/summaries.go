package telegram

import (
	"context"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
	"github.com/lucasvieira-tx/finAi-core/internal/domain/money"
)

// WeeklySummaryJob é o job "weekly_summary" (ADR 0015 §4): o resumo da semana de segunda a
// domingo, sem IA, com o botão 📋 dos lançamentos da semana.
func WeeklySummaryJob(d *Dispatcher, l Ledger, loc *time.Location, now func() time.Time) func(context.Context, time.Time) error {
	if now == nil {
		now = time.Now
	}
	return func(ctx context.Context, _ time.Time) error {
		w, err := l.WeekSummary(ctx)
		if err != nil {
			return err
		}
		r := Reply{Text: weekText(w, now(), loc)}
		if !w.Empty() {
			f := app.Filter{Period: w.Period}
			r.Buttons = [][]Button{{{Text: "📋 Lançamentos da semana", Data: "extnovo:0:" + d.encodeFilter(f)}}}
		}
		return d.Notify(ctx, r)
	}
}

func weekText(w app.WeekSummary, now time.Time, loc *time.Location) string {
	from, to := w.Period.From.In(loc), w.Period.To.In(loc).AddDate(0, 0, -1)
	var b strings.Builder
	fmt.Fprintf(&b, "🗓️ <b>Sua semana · %s a %s</b>", from.Format("02/01"), to.Format("02/01"))
	if w.Empty() {
		b.WriteString("\n\nSemana tranquila: nenhuma receita ou despesa registrada.")
	} else {
		line := func(icon, name string, cur, prev app.Totals) {
			fmt.Fprintf(&b, "\n%s %s: <b>%s</b>", icon, name, money.Format(cur.Cents))
			if c := comparison(cur.Cents, prev.Cents); c != "" {
				fmt.Fprintf(&b, " (%s vs. semana anterior)", c)
			}
		}
		b.WriteString("\n")
		line("💸", "Despesas", w.Expense, w.PrevExpense)
		line("💰", "Receitas", w.Income, w.PrevIncome)
		if len(w.Categories) > 0 {
			b.WriteString("\n\n<b>Onde mais gastou</b>")
			for i, c := range w.Categories {
				fmt.Fprintf(&b, "\n%d. %s — %s", i+1, html.EscapeString(c.Name), money.Format(c.Cents))
			}
		}
	}
	if len(w.Budgets) > 0 {
		// o mês inteiro, para o rótulo ser "março" e não "hoje" no dia 1
		month := app.Period{From: w.BudgetMonth.From, To: w.BudgetMonth.From.AddDate(0, 1, 0)}
		fmt.Fprintf(&b, "\n\n🎯 <b>Orçamentos de %s</b>", html.EscapeString(month.Label(now, loc)))
		for _, s := range w.Budgets {
			fmt.Fprintf(&b, "\n%s %s — %d%% (%s de %s)", budgetIcon(s), html.EscapeString(s.Category), s.Pct,
				money.Format(s.Spent.Cents), money.Format(s.LimitCents))
		}
	}
	switch {
	case w.Pending == 1:
		b.WriteString("\n\n⏳ 1 lançamento esperando confirmação.")
	case w.Pending > 1:
		fmt.Fprintf(&b, "\n\n⏳ %d lançamentos esperando confirmação.", w.Pending)
	}
	if len(w.Upcoming) > 0 {
		b.WriteString("\n\n🔁 <b>Próximos 7 dias</b>")
		for _, r := range w.Upcoming {
			fmt.Fprintf(&b, "\n%s %s · %s %s", r.NextOn.Format("02/01"), kindIcon(r.Kind), html.EscapeString(r.Description), money.Format(r.AmountCents))
		}
	}
	return b.String()
}

// MonthlySummaryJob é o job "monthly_summary": no dia 1, o /relatorio do mês anterior (com os
// insights da IA, se ligada) e o fechamento dos orçamentos.
func MonthlySummaryJob(d *Dispatcher, l Ledger, r Reporter, client app.StructuredAI) func(context.Context, time.Time) error {
	h := &reportHandlers{d: d, r: r, ai: client}
	return func(ctx context.Context, _ time.Time) error {
		now, loc := r.Now(), r.Location()
		n := now.In(loc)
		lastMonth := time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, loc).AddDate(0, -1, 0)
		p := app.MonthPeriod(lastMonth, now, loc)
		c, err := l.CloseBudgets(ctx, p)
		if err != nil {
			return err
		}
		return h.send(ctx, notifyBox{d}, p, budgetCloseText(c))
	}
}

// budgetCloseText: "🎯 Orçamentos: 3 de 5 dentro do limite" e os que passaram.
func budgetCloseText(c app.BudgetClose) string {
	if len(c.All) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n\n🎯 <b>Orçamentos:</b> %d de %d dentro do limite", c.Within, len(c.All))
	if c.Within == len(c.All) {
		b.WriteString(" 👏")
	}
	for _, s := range c.Over() {
		fmt.Fprintf(&b, "\n🔴 %s: %s de %s (%s acima)", html.EscapeString(s.Category),
			money.Format(s.Spent.Cents), money.Format(s.LimitCents), money.Format(s.Over()))
	}
	return b.String()
}
