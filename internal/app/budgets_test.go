package app_test

import (
	"errors"
	"testing"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

func TestBudgets(t *testing.T) {
	l, _ := newLedger(t)
	l.SetLocation(sp)
	ctx := t.Context()
	now := l.Now().In(sp)
	month := app.MonthPeriod(now, now, sp)

	if _, err := l.SetBudget(ctx, "naoexiste", 1000); err == nil {
		t.Error("categoria inexistente")
	}
	if _, err := l.SetBudget(ctx, "alimentacao", 0); !errors.Is(err, app.ErrNoBudget) {
		t.Errorf("remover sem orçamento: %v", err)
	}
	s, err := l.SetBudget(ctx, "alimentacao", 10000)
	if err != nil || s.Category != "Alimentação" || s.LimitCents != 10000 || s.Spent.Cents != 0 {
		t.Fatalf("%+v %v", s, err)
	}
	if _, err := l.SetBudget(ctx, "mercado", 5000); err != nil { // subcategoria com limite próprio
		t.Fatal(err)
	}

	alerts := func(v app.TxView) []app.BudgetAlert {
		t.Helper()
		a, err := l.BudgetAlerts(ctx, v.ID)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	v := addAt(t, l, app.KindExpense, 7000, "ifood", "delivery", now)
	if a := alerts(v); len(a) != 0 {
		t.Errorf("70%%: %+v", a)
	}
	v = addAt(t, l, app.KindExpense, 1500, "padaria", "restaurante", now)
	if a := alerts(v); len(a) != 1 || a[0].Level != app.BudgetWarn || a[0].Category != "Alimentação" || a[0].Pct != 85 || a[0].Left() != 1500 {
		t.Errorf("85%%: %+v", a)
	}
	v = addAt(t, l, app.KindExpense, 100, "bala", "restaurante", now)
	if a := alerts(v); len(a) != 0 {
		t.Errorf("80%% já enviado: %+v", a)
	}
	// mercado: 0 → 120% do próprio limite (só o de 100%) e Alimentação passa de 100%
	v = addAt(t, l, app.KindExpense, 6000, "mercado", "mercado", now)
	a := alerts(v)
	if len(a) != 2 {
		t.Fatalf("dois orçamentos: %+v", a)
	}
	for _, x := range a {
		if x.Level != app.BudgetOver {
			t.Errorf("nível: %+v", x)
		}
	}
	if v2 := addAt(t, l, app.KindExpense, 100, "mais", "mercado", now); len(alerts(v2)) != 0 {
		t.Error("100% uma vez por mês")
	}
	// receita, mês passado e sem orçamento não alertam
	if len(alerts(addAt(t, l, app.KindIncome, 99999, "sal", "salario", now))) != 0 ||
		len(alerts(addAt(t, l, app.KindExpense, 99999, "antigo", "mercado", month.From.AddDate(0, 0, -2)))) != 0 ||
		len(alerts(addAt(t, l, app.KindExpense, 99999, "uber", "appdetransporte", now))) != 0 {
		t.Error("alerta indevido")
	}

	all, err := l.Budgets(ctx, month)
	if err != nil || len(all) != 2 || all[1].Category != "Alimentação › Mercado" || all[1].Spent.Cents != 6100 || all[1].Over() != 1100 ||
		all[0].Spent.Cents != 14700 || all[0].Pct != 147 {
		t.Fatalf("%+v %v", all, err)
	}
	if now.Day() >= app.MinPaceDay && all[0].PaceCents == 0 {
		t.Error("ritmo deveria aparecer")
	}
	prev, err := l.Budgets(ctx, month.Previous(sp))
	if err != nil || prev[0].PaceCents != 0 {
		t.Errorf("mês passado sem ritmo: %+v", prev)
	}
	if _, err := l.SetBudget(ctx, "mercado", 0); err != nil {
		t.Fatal(err)
	}
	if all, _ := l.Budgets(ctx, month); len(all) != 1 {
		t.Errorf("removido: %+v", all)
	}
}
