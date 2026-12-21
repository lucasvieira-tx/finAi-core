package app

import (
	"context"
	"fmt"
)

// TopCategories é quantas categorias de despesa entram no resumo semanal.
const TopCategories = 3

// WeekSummary é o resumo da semana de segunda a domingo (ADR 0015 §4). Sem IA.
type WeekSummary struct {
	Period      Period // segunda 00:00 até a segunda seguinte (ou amanhã)
	PrevPeriod  Period
	Expense     Totals
	Income      Totals
	PrevExpense Totals
	PrevIncome  Totals
	Categories  []CategoryTotal // as TopCategories maiores despesas, por raiz
	BudgetMonth Period
	Budgets     []BudgetStatus // do mês do domingo, só os de BudgetWarn% em diante
	Pending     int64          // lançamentos esperando confirmação (parcelamento conta 1)
	Upcoming    []Recurrence   // recorrências ativas dos 7 dias depois do domingo
}

// Empty indica uma semana sem nenhuma receita nem despesa.
func (w WeekSummary) Empty() bool { return w.Expense.Count == 0 && w.Income.Count == 0 }

// WeekSummary monta o resumo da última semana encerrada no domingo: o de hoje, se hoje for
// domingo, ou o de ontem (o job pode atrasar até segunda).
func (l *Ledger) WeekSummary(ctx context.Context) (WeekSummary, error) {
	now := l.now()
	today := midnight(now, l.loc)
	sunday := today.AddDate(0, 0, -int(today.Weekday()))
	w := WeekSummary{
		Period:     cut(Period{From: sunday.AddDate(0, 0, -6), To: sunday.AddDate(0, 0, 1)}, now, l.loc),
		PrevPeriod: Period{From: sunday.AddDate(0, 0, -13), To: sunday.AddDate(0, 0, -6)},
	}
	var err error
	sums := []struct {
		dst  *Totals
		kind Kind
		p    Period
	}{
		{&w.Expense, KindExpense, w.Period}, {&w.Income, KindIncome, w.Period},
		{&w.PrevExpense, KindExpense, w.PrevPeriod}, {&w.PrevIncome, KindIncome, w.PrevPeriod},
	}
	for _, s := range sums {
		if *s.dst, err = l.Sum(ctx, Filter{Kind: s.kind}, s.p); err != nil {
			return WeekSummary{}, err
		}
	}
	cats, err := l.ByCategory(ctx, Filter{Kind: KindExpense}, w.Period)
	if err != nil {
		return WeekSummary{}, err
	}
	w.Categories = cats[:min(len(cats), TopCategories)]

	w.BudgetMonth = MonthPeriod(sunday, now, l.loc)
	all, err := l.Budgets(ctx, w.BudgetMonth)
	if err != nil {
		return WeekSummary{}, err
	}
	for _, b := range all {
		if b.Pct >= BudgetWarn {
			w.Budgets = append(w.Budgets, b)
		}
	}
	if w.Pending, err = l.store.CountPending(ctx); err != nil {
		return WeekSummary{}, fmt.Errorf("app: pendentes: %w", err)
	}
	if w.Upcoming, err = l.Upcoming(ctx, sunday.AddDate(0, 0, 8)); err != nil {
		return WeekSummary{}, err
	}
	return w, nil
}

// BudgetClose é o fechamento dos orçamentos de um mês: quantos ficaram dentro do limite.
type BudgetClose struct {
	Within int
	All    []BudgetStatus // do mais apertado ao mais folgado
}

// Over são os orçamentos que passaram do limite.
func (b BudgetClose) Over() []BudgetStatus {
	var out []BudgetStatus
	for _, s := range b.All {
		if s.Over() > 0 {
			out = append(out, s)
		}
	}
	return out
}

// CloseBudgets fecha os orçamentos do mês p (para o resumo mensal).
func (l *Ledger) CloseBudgets(ctx context.Context, p Period) (BudgetClose, error) {
	all, err := l.Budgets(ctx, p)
	if err != nil {
		return BudgetClose{}, err
	}
	c := BudgetClose{All: all}
	for _, s := range all {
		if s.Over() == 0 {
			c.Within++
		}
	}
	return c, nil
}
