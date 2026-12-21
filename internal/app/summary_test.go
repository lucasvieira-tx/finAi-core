package app_test

import (
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

func TestWeekSummary(t *testing.T) {
	now := time.Date(2026, 3, 1, 10, 0, 0, 0, sp) // domingo
	l := ledgerAt(t, &now)
	ctx := t.Context()

	w, err := l.WeekSummary(ctx)
	if err != nil || !w.Empty() || !w.Period.From.Equal(day(2026, 2, 23)) || !w.Period.To.Equal(day(2026, 3, 2)) ||
		!w.PrevPeriod.From.Equal(day(2026, 2, 16)) || !w.PrevPeriod.To.Equal(day(2026, 2, 23)) {
		t.Fatalf("vazia: %+v %v", w, err)
	}
	at := func(d time.Time) time.Time { return d.Add(12 * time.Hour) }
	addAt(t, l, app.KindExpense, 10000, "mercado", "mercado", at(day(2026, 2, 24)))
	addAt(t, l, app.KindExpense, 3000, "uber", "appdetransporte", at(day(2026, 3, 1)))
	addAt(t, l, app.KindExpense, 2000, "cinema", "lazer", at(day(2026, 2, 25)))
	addAt(t, l, app.KindExpense, 1000, "remédio", "saude", at(day(2026, 2, 26)))
	addAt(t, l, app.KindIncome, 50000, "freela", "", at(day(2026, 2, 27)))
	addAt(t, l, app.KindExpense, 4000, "semana passada", "mercado", at(day(2026, 2, 20)))
	addAt(t, l, app.KindExpense, 999, "segunda que vem", "mercado", at(day(2026, 3, 2))) // fora
	if _, err := l.SetBudget(ctx, "transporte", 3500); err != nil {
		t.Fatal(err)
	}
	if _, err := l.SetBudget(ctx, "lazer", 10000); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Add(ctx, app.AddInput{Kind: app.KindExpense, AmountCents: 500, Description: "pendente", Source: app.SourceText, Pending: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := l.CreateRecurrence(ctx, app.NewRecurrence{Kind: app.KindExpense, AmountCents: 150000, Description: "aluguel",
		Schedule: app.Schedule{Freq: app.FreqMonthly, Day: 5}}); err != nil {
		t.Fatal(err)
	}
	if _, err := l.CreateRecurrence(ctx, app.NewRecurrence{Kind: app.KindExpense, AmountCents: 100, Description: "longe",
		Schedule: app.Schedule{Freq: app.FreqMonthly, Day: 20}}); err != nil {
		t.Fatal(err)
	}

	// segunda de manhã ainda é a mesma semana
	now = time.Date(2026, 3, 2, 9, 0, 0, 0, sp)
	w, err = l.WeekSummary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if w.Empty() || w.Expense.Cents != 16000 || w.Income.Cents != 50000 || w.PrevExpense.Cents != 4000 || !w.Period.To.Equal(day(2026, 3, 2)) {
		t.Errorf("totais: %+v", w)
	}
	if len(w.Categories) != 3 || w.Categories[0].Name != "Alimentação" || w.Categories[1].Name != "Transporte" {
		t.Errorf("categorias: %+v", w.Categories)
	}
	if len(w.Budgets) != 1 || w.Budgets[0].Category != "Transporte" || !w.BudgetMonth.From.Equal(day(2026, 3, 1)) {
		t.Errorf("orçamentos: %+v", w.Budgets)
	}
	if w.Pending != 1 {
		t.Errorf("pendentes: %d", w.Pending)
	}
	if len(w.Upcoming) != 1 || w.Upcoming[0].Description != "aluguel" {
		t.Errorf("próximas: %+v", w.Upcoming)
	}

	c, err := l.CloseBudgets(ctx, app.MonthPeriod(day(2026, 3, 1), now, sp))
	if err != nil || len(c.All) != 2 || c.Within != 2 || len(c.Over()) != 0 {
		t.Errorf("fechamento: %+v %v", c, err)
	}
	addAt(t, l, app.KindExpense, 1000, "uber", "appdetransporte", at(day(2026, 3, 2)))
	c, _ = l.CloseBudgets(ctx, app.MonthPeriod(day(2026, 3, 1), now, sp))
	if c.Within != 1 || len(c.Over()) != 1 || c.Over()[0].Over() != 500 {
		t.Errorf("estourado: %+v", c)
	}
}
