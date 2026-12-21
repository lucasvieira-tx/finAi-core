package app_test

import (
	"errors"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

func addAt(t *testing.T, l *app.Ledger, kind app.Kind, cents int64, desc, tag string, at time.Time) app.TxView {
	t.Helper()
	v, err := l.Add(t.Context(), app.AddInput{Kind: kind, AmountCents: cents, Description: desc, CategoryTag: tag, Source: app.SourceCommand, OccurredAt: at})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	return v
}

func TestQueries(t *testing.T) {
	l, _ := newLedger(t)
	l.SetLocation(sp)
	ctx := t.Context()
	now := l.Now().In(sp)
	today := time.Date(now.Year(), now.Month(), now.Day(), 10, 0, 0, 0, sp)
	if today.After(time.Now()) {
		today = today.AddDate(0, 0, -1)
	}
	ago := func(d int) time.Time { return today.AddDate(0, 0, -d) }

	addAt(t, l, app.KindExpense, 4590, "iFood lanche", "delivery", ago(0))
	addAt(t, l, app.KindExpense, 3000, "Uber Centro", "appdetransporte", ago(1))
	addAt(t, l, app.KindExpense, 1500, "uber volta", "appdetransporte", ago(2))
	addAt(t, l, app.KindExpense, 10000, "Mercado Pão de Açúcar", "mercado", ago(3))
	addAt(t, l, app.KindExpense, 777, "50%_off", "", ago(3))
	addAt(t, l, app.KindIncome, 500000, "salário", "salario", ago(1))
	addAt(t, l, app.KindExpense, 2000, "uber antigo", "appdetransporte", ago(40)) // fora dos 30d
	pending, err := l.Add(ctx, app.AddInput{Kind: app.KindExpense, AmountCents: 999, Description: "uber pendente", Source: app.SourceText, Pending: true, OccurredAt: ago(1)})
	if err != nil || !pending.Pending() {
		t.Fatal(err)
	}
	if _, err := l.CreateAccount(ctx, app.NewAccount{Type: app.AccountChecking, Name: "Inter"}); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Transfer(ctx, 2500, "carteira", "inter", "guardar"); err != nil {
		t.Fatal(err)
	}

	f, err := l.ParseFilter(ctx, app.KindExpense, "30d")
	if err != nil {
		t.Fatal(err)
	}
	s, err := l.Summarize(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	// despesas confirmadas nos 30d: 4590+3000+1500+10000+777 (sem pendente, receita, transferência)
	if s.Total.Cents != 19867 || s.Total.Count != 5 {
		t.Errorf("total: %+v", s.Total)
	}
	if s.Previous.Cents != 2000 || s.Previous.Count != 1 {
		t.Errorf("anterior: %+v (%s)", s.Previous, s.PrevPeriod.Label(now, sp))
	}
	want := []struct {
		name  string
		cents int64
	}{{"Alimentação", 14590}, {"Transporte", 4500}, {"Outros", 777}}
	if len(s.Categories) != len(want) {
		t.Fatalf("categorias: %+v", s.Categories)
	}
	for i, w := range want {
		if s.Categories[i].Name != w.name || s.Categories[i].Cents != w.cents {
			t.Errorf("categoria %d: %+v, quer %+v", i, s.Categories[i], w)
		}
	}

	// texto sem acento e sem maiúsculas; período no fim
	f, err = l.ParseFilter(ctx, app.KindExpense, "UBER 30d")
	if err != nil || f.Text != "UBER" {
		t.Fatalf("%v %+v", err, f)
	}
	if tot, _ := l.Sum(ctx, f, f.Period); tot.Cents != 4500 || tot.Count != 2 {
		t.Errorf("uber: %+v", tot)
	}
	f.Text = "pao de acucar"
	if tot, _ := l.Sum(ctx, f, f.Period); tot.Count != 1 {
		t.Errorf("sem acento: %+v", tot)
	}
	f.Text = "50%_"
	if tot, _ := l.Sum(ctx, f, f.Period); tot.Count != 1 {
		t.Errorf("curingas literais: %+v", tot)
	}
	f.Text = "%"
	if tot, _ := l.Sum(ctx, f, f.Period); tot.Count != 1 {
		t.Errorf("%% é literal: %+v", tot)
	}

	// categoria raiz: inclui as subs e quebra por subcategoria
	f, err = l.ParseFilter(ctx, app.KindExpense, "#alimentacao 30d")
	if err != nil || f.Category != "Alimentação" {
		t.Fatalf("%v %+v", err, f)
	}
	s, _ = l.Summarize(ctx, f)
	if s.Total.Cents != 14590 || len(s.Categories) != 2 || s.Categories[0].Name != "Mercado" {
		t.Errorf("por subcategoria: %+v", s)
	}

	// extrato sem tipo: inclui receita e transferência; conta como origem ou destino
	f, err = l.ParseFilter(ctx, "", "@inter 7d")
	if err != nil || f.Account != "Inter" {
		t.Fatal(err)
	}
	txs, more, err := l.Find(ctx, f, 0, 10)
	if err != nil || more || len(txs) != 1 || txs[0].Kind != app.KindTransfer {
		t.Errorf("extrato @inter: %v %v %+v", err, more, txs)
	}
	f, _ = l.ParseFilter(ctx, "", "30d")
	txs, more, _ = l.Find(ctx, f, 0, 3)
	if len(txs) != 3 || !more {
		t.Errorf("paginação: %d %v", len(txs), more)
	}
	txs, more, _ = l.Find(ctx, f, 2, 3)
	if len(txs) != 1 || more {
		t.Errorf("última página: %d %v", len(txs), more)
	}

	// erros
	if _, err := l.ParseFilter(ctx, app.KindExpense, "#naoexiste"); !errors.As(err, new(*app.CategoryNotFoundError)) {
		t.Errorf("tag: %v", err)
	}
	if _, err := l.ParseFilter(ctx, app.KindExpense, "01/2099"); !errors.Is(err, app.ErrPeriodFuture) {
		t.Errorf("futuro: %v", err)
	}
	if _, err := l.ParseFilter(ctx, app.KindExpense, "uma busca com texto comprido demais para caber aqui"); !errors.Is(err, app.ErrQueryText) {
		t.Errorf("texto: %v", err)
	}
	// #salario só existe em receitas: sem tipo, acha
	if f, err := l.ParseFilter(ctx, "", "#salario"); err != nil || f.Category != "Salário" {
		t.Errorf("tag de receita: %v %+v", err, f)
	}
}
