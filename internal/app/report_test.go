package app_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

func TestReport(t *testing.T) {
	l, _ := newLedger(t)
	l.SetLocation(sp)
	ctx := t.Context()
	now := l.Now().In(sp)
	cur := app.MonthPeriod(now, now, sp)
	month := func(back, day int) time.Time { return cur.From.AddDate(0, -back, day-1).Add(10 * time.Hour) }

	addAt(t, l, app.KindExpense, 10000, "Mercado A", "mercado", month(1, 5))
	addAt(t, l, app.KindExpense, 5000, "Uber", "appdetransporte", month(1, 6))
	addAt(t, l, app.KindIncome, 500000, "salário", "salario", month(1, 5))
	addAt(t, l, app.KindExpense, 30000, "Mercado B", "mercado", month(2, 5))
	addAt(t, l, app.KindExpense, 20000, "Mercado C", "mercado", month(3, 5))
	addAt(t, l, app.KindExpense, 10000, "Mercado D", "mercado", month(4, 5))
	addAt(t, l, app.KindExpense, 99999, "muito antigo", "mercado", month(7, 5)) // fora dos 6 meses
	if _, err := l.CreateAccount(ctx, app.NewAccount{Type: app.AccountCard, Name: "Nubank", ClosingDay: 10, DueDay: 17}); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Add(ctx, app.AddInput{Kind: app.KindExpense, AmountCents: 2500, Description: "Livro", AccountRef: "nubank", Source: app.SourceCommand, OccurredAt: month(1, 3)}); err != nil {
		t.Fatal(err)
	}

	p, err := app.ParseMonth("mes passado", now, sp)
	if err != nil {
		t.Fatal(err)
	}
	r, err := l.Report(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	if r.Partial || r.Income.Cents != 500000 || r.Expense.Cents != 17500 || r.Expense.Count != 3 || r.PrevExpense.Cents != 30000 {
		t.Errorf("totais: %+v", r)
	}
	if r.Balance() != 482500 || r.PrevBalance() != -30000 {
		t.Errorf("saldo: %d / %d", r.Balance(), r.PrevBalance())
	}
	if len(r.Categories) != 3 || r.Categories[0].Name != "Alimentação" || r.Categories[0].Cents != 10000 ||
		r.Categories[0].PrevCents != 30000 || r.Categories[0].AvgCents != 20000 {
		t.Errorf("categorias: %+v", r.Categories)
	}
	if len(r.Largest) != 3 || r.Largest[0].Description != "Mercado A" || r.Largest[0].Category != "Alimentação › Mercado" || r.Largest[2].Cents != 2500 {
		t.Errorf("maiores: %+v", r.Largest)
	}
	if len(r.Months) != app.ReportMonths || !r.Months[5].Month.Equal(p.From) || r.Months[5].Expense != 17500 ||
		r.Months[5].Income != 500000 || r.Months[4].Expense != 30000 || r.Months[0].Expense != 0 {
		t.Errorf("meses: %+v", r.Months)
	}
	if len(r.Bills) != 1 || r.Bills[0].Account != "Nubank" || r.Bills[0].TotalCents != 2500 || r.Bills[0].Closing.Day() != 10 {
		t.Errorf("faturas: %+v", r.Bills)
	}

	// mês atual: parcial; sem lançamentos
	r, err = l.Report(ctx, cur)
	if err != nil || !r.Partial || r.Expense.Count != 0 || len(r.Months) != 6 || r.Months[4].Expense != 17500 {
		t.Errorf("mês atual: %+v %v", r, err)
	}

	// só meses
	if _, err := app.ParseMonth("7d", now, sp); !errors.Is(err, app.ErrNotAMonth) {
		t.Errorf("7d: %v", err)
	}
	if _, err := app.ParseMonth("", now, sp); err != nil {
		t.Errorf("vazio: %v", err)
	}
}

func TestInsights(t *testing.T) {
	r := app.Report{
		Income: app.Totals{Cents: 500000, Count: 1}, Expense: app.Totals{Cents: 17500, Count: 3},
		Categories: []app.CategoryReport{{CategoryTotal: app.CategoryTotal{Name: "Alimentação", Cents: 10000}, AvgCents: 20000},
			{CategoryTotal: app.CategoryTotal{Name: "Lazer", Cents: 500}}},
		Largest: []app.LargeExpense{{Description: "SEGREDO da descrição", Cents: 10000}},
		Bills:   []app.ClosedBill{{Account: "ContaSecreta", TotalCents: 2500}},
	}
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, sp)
	r.Period = app.MonthPeriod(now.AddDate(0, -1, 0), now, sp)
	long := strings.Repeat("palavra ", 30)
	f := &fakeAI{out: map[string]any{"insights": []string{"  Alimentação caiu 50%\nvs. a média. ", "", long, "<b>3</b>", "4", "5", "6"}}}
	got, err := app.Insights(t.Context(), f, r, now, sp)
	if err != nil {
		t.Fatal(err)
	}
	if f.last.Purpose != ai.PurposeInsights {
		t.Errorf("purpose %q", f.last.Purpose)
	}
	for _, leak := range []string{"SEGREDO", "ContaSecreta"} {
		if strings.Contains(f.last.User, leak) {
			t.Errorf("a IA recebeu %q: %q", leak, f.last.User)
		}
	}
	for _, want := range []string{"Alimentação: R$ 100,00; média R$ 200,00; -50%", "Lazer: R$ 5,00; média R$ 0,00; sem histórico", "novembro"} {
		if !strings.Contains(f.last.User, want) {
			t.Errorf("entrada sem %q: %q", want, f.last.User)
		}
	}
	if len(got) != app.MaxInsights || got[0] != "Alimentação caiu 50% vs. a média." || got[2] != "<b>3</b>" {
		t.Errorf("insights: %q", got)
	}
	if n := len([]rune(got[1])); n > app.MaxInsightLen || !strings.HasSuffix(got[1], "…") {
		t.Errorf("longa: %d %q", n, got[1])
	}

	f.out = map[string]any{"insights": []string{" ", ""}}
	if _, err := app.Insights(t.Context(), f, r, now, sp); !errors.Is(err, app.ErrNoInsights) {
		t.Errorf("vazios: %v", err)
	}
	f.err = ai.ErrBudgetExceeded
	if _, err := app.Insights(t.Context(), f, r, now, sp); !errors.Is(err, ai.ErrBudgetExceeded) {
		t.Errorf("teto: %v", err)
	}
	if p, ok := app.PercentChange(150, 100); !ok || p != 50 {
		t.Error("PercentChange")
	}
	if p, _ := app.PercentChange(1, 3); p != -67 {
		t.Errorf("PercentChange(1,3) = %d", p)
	}
	if _, ok := app.PercentChange(1, 0); ok {
		t.Error("sem base")
	}
}

func TestExportRows(t *testing.T) {
	l, _ := newLedger(t)
	l.SetLocation(sp)
	ctx := t.Context()
	now := l.Now().In(sp)
	cur := app.MonthPeriod(now, now, sp)
	at := cur.From.AddDate(0, -1, 2).Add(9 * time.Hour)
	addAt(t, l, app.KindExpense, 300, "c", "", at.Add(2*time.Hour))
	addAt(t, l, app.KindExpense, 100, "a", "", at)
	addAt(t, l, app.KindIncome, 200, "b", "", at.Add(time.Hour))

	f, err := l.ParseFilter(ctx, "", "mes passado")
	if err != nil {
		t.Fatal(err)
	}
	rows, more, err := l.ExportRows(ctx, f, 2)
	if err != nil || !more || len(rows) != 2 || rows[0].Description != "a" || rows[1].Description != "b" || rows[0].Source != app.SourceCommand {
		t.Fatalf("%+v %v %v", rows, more, err)
	}
	rows, more, err = l.ExportRows(ctx, f, 3)
	if err != nil || more || len(rows) != 3 {
		t.Fatalf("%d %v %v", len(rows), more, err)
	}
	m, err := l.MonthlyTotals(ctx, f.Period)
	if err != nil || len(m) != app.ReportMonths || !m[5].Month.Equal(f.Period.From) || m[5].Expense != 400 || m[5].Income != 200 {
		t.Fatalf("%+v %v", m, err)
	}
}
