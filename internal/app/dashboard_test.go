package app_test

import (
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

func TestDashboard(t *testing.T) {
	l, _ := newLedger(t)
	l.SetLocation(sp)
	ctx := t.Context()
	now := l.Now().In(sp)
	cur := app.MonthPeriod(now, now, sp)
	month := func(back, day int) time.Time { return cur.From.AddDate(0, -back, day-1).Add(10 * time.Hour) }

	if _, err := l.CreateAccount(ctx, app.NewAccount{Type: app.AccountChecking, Name: "Inter", InitialCents: 100000}); err != nil {
		t.Fatal(err)
	}
	addAt(t, l, app.KindIncome, 500000, "salário", "salario", month(1, 5))
	addAt(t, l, app.KindExpense, 10000, "Mercado A", "mercado", month(1, 5))
	addAt(t, l, app.KindExpense, 5000, "UBER *TRIP 1234", "appdetransporte", month(1, 6))
	addAt(t, l, app.KindExpense, 3000, "Uber trip", "appdetransporte", month(1, 7))
	addAt(t, l, app.KindExpense, 30000, "Mercado B", "mercado", month(2, 5))
	addAt(t, l, app.KindIncome, 400000, "salário", "salario", month(2, 5))
	addAt(t, l, app.KindExpense, 20000, "Mercado C", "mercado", month(3, 5))
	addAt(t, l, app.KindExpense, 10000, "Mercado D", "mercado", month(4, 5))
	addAt(t, l, app.KindExpense, 7777, "muito antigo", "mercado", month(13, 5)) // fora dos 12 meses
	if _, err := l.Add(ctx, app.AddInput{Kind: app.KindExpense, AmountCents: 2000, Description: "Café", AccountRef: "inter", Source: app.SourceCommand, OccurredAt: month(1, 8)}); err != nil {
		t.Fatal(err)
	}

	p, err := app.ParseMonth("mes passado", now, sp)
	if err != nil {
		t.Fatal(err)
	}
	d, err := l.Dashboard(ctx, app.DashboardQuery{Month: p})
	if err != nil {
		t.Fatal(err)
	}

	// os totais batem com os do /relatorio
	r, err := l.Report(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	if d.Income != r.Income.Cents || d.Expense != r.Expense.Cents || d.PrevExpense != r.PrevExpense.Cents {
		t.Errorf("painel %d/%d/%d ≠ relatório %d/%d/%d", d.Income, d.Expense, d.PrevExpense, r.Income.Cents, r.Expense.Cents, r.PrevExpense.Cents)
	}
	if d.Income != 500000 || d.Expense != 20000 || d.Savings() != 480000 {
		t.Errorf("totais: %d %d", d.Income, d.Expense)
	}
	if pct, ok := d.SavingsRate(); !ok || pct != 96 {
		t.Errorf("poupança: %d %v", pct, ok)
	}
	// média dos 3 meses inteiros antes do mês passado: (30000 + 20000 + 10000) / 3
	if d.AvgExpense != 20000 || d.AvgIncome != 133333 || !d.HasHistory {
		t.Errorf("médias: %d %d", d.AvgExpense, d.AvgIncome)
	}

	// patrimônio: os saldos no fim do mês passado (o "muito antigo" conta no saldo)
	var inter, total int64
	for _, a := range d.Accounts {
		total += a.Cents
		if a.Name == "Inter" {
			inter = a.Cents
		}
	}
	if inter != 98000 || d.NetWorth != total || d.Liquid != total {
		t.Errorf("contas: %+v (patrimônio %d)", d.Accounts, d.NetWorth)
	}
	last := d.Months[len(d.Months)-1]
	if len(d.Months) != app.DashboardMonths || !last.Month.Equal(p.From) || last.NetWorth != d.NetWorth ||
		last.Expense != 20000 || d.Months[len(d.Months)-2].NetWorth != last.NetWorth-480000 {
		t.Errorf("meses: %+v", d.Months)
	}
	if tenths, ok := d.ReserveTenths(); !ok || tenths != d.Liquid*10/20000 {
		t.Errorf("reserva: %d", tenths)
	}

	if len(d.Categories) < 2 || d.Categories[0].Name != "Alimentação" || d.Categories[0].Cents != 10000 ||
		d.Categories[0].PrevCents != 30000 || d.Categories[0].AvgCents != 20000 || d.Categories[0].Trend[app.DashboardMonths-2] != 30000 {
		t.Errorf("categorias: %+v", d.Categories)
	}
	if len(d.Largest) != 4 || d.Largest[0].Description != "Mercado A" {
		t.Errorf("maiores: %+v", d.Largest)
	}
	// "UBER *TRIP 1234" e "Uber trip" são o mesmo lugar
	if len(d.Places) != 3 || d.Places[0].Cents != 10000 || d.Places[1].Cents != 8000 || d.Places[1].Count != 2 {
		t.Errorf("lugares: %+v", d.Places)
	}
	var days, spent int64
	for _, w := range d.Calendar {
		for _, h := range w {
			if h.InMonth {
				days++
				spent += h.Cents
			}
		}
	}
	if days != int64(p.Days()) || spent != 20000 || d.Calendar[0][0].Day.Weekday() != time.Monday {
		t.Errorf("calendário: %d dias, %d", days, spent)
	}

	// filtro de conta e de categoria
	f, err := l.Dashboard(ctx, app.DashboardQuery{Month: p, AccountID: d.Accounts[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Accounts) != 1 || f.Account.ID != d.Accounts[0].ID {
		t.Errorf("filtro de conta: %+v", f.Accounts)
	}
	cats, err := l.Categories(ctx, app.KindExpense)
	if err != nil {
		t.Fatal(err)
	}
	var food int64
	for _, c := range cats {
		if c.Name == "Alimentação" {
			food = c.ID
		}
	}
	f, err = l.Dashboard(ctx, app.DashboardQuery{Month: p, CategoryID: food})
	if err != nil {
		t.Fatal(err)
	}
	if f.Expense != 10000 || f.Income != 0 || f.Category != "Alimentação" || len(f.Categories) != 1 || f.Categories[0].Name != "Mercado" {
		t.Errorf("filtro de categoria: %d %+v", f.Expense, f.Categories)
	}
	if _, err := l.Dashboard(ctx, app.DashboardQuery{Month: p, AccountID: 999999}); err == nil {
		t.Error("conta inexistente aceita")
	}
}

func TestDashboardCommitments(t *testing.T) {
	l, _ := newLedger(t)
	l.SetLocation(sp)
	ctx := t.Context()
	now := l.Now().In(sp)

	if _, err := l.CreateAccount(ctx, app.NewAccount{Type: app.AccountCard, Name: "Nubank", ClosingDay: 10, DueDay: 17}); err != nil {
		t.Fatal(err)
	}
	// compra parcelada hoje: a 1ª entra na fatura aberta, as outras são parcelas futuras
	if _, err := l.Add(ctx, app.AddInput{Kind: app.KindExpense, AmountCents: 30000, Description: "TV", AccountRef: "nubank", Source: app.SourceCommand, OccurredAt: now.Add(-time.Hour), Installments: 3}); err != nil {
		t.Fatal(err)
	}
	if _, err := l.CreateRecurrence(ctx, app.NewRecurrence{Kind: app.KindExpense, AmountCents: 5000, Description: "Academia", CategoryTag: "mercado", Schedule: app.Schedule{Freq: app.FreqWeekly, Day: 1}}); err != nil {
		t.Fatal(err)
	}

	d, err := l.Dashboard(ctx, app.DashboardQuery{Month: app.MonthPeriod(now, now, sp)})
	if err != nil {
		t.Fatal(err)
	}
	c := d.Commitments
	if c.BillsCents != 10000 || c.ParcelCents != 20000 {
		t.Errorf("faturas/parcelas: %d %d", c.BillsCents, c.ParcelCents)
	}
	var parcels int64
	for _, m := range c.Parcels {
		parcels += m.Count
	}
	if len(c.Parcels) != 12 || parcels != 2 {
		t.Errorf("parcelas: %+v", c.Parcels)
	}
	if n := len(c.Recurring); n < 4 || n > 5 || c.RecurringCents != int64(n)*5000 {
		t.Errorf("recorrências: %d %d", n, c.RecurringCents)
	}
	if c.Total() != c.BillsCents+c.ParcelCents+c.RecurringCents {
		t.Error("total")
	}
	p := c.Projection
	if len(p) != app.ProjectionDays+1 || p[len(p)-1].Cents >= p[0].Cents {
		t.Errorf("projeção: %+v", p)
	}
}
