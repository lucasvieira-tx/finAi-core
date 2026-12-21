package app_test

import (
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/pgtest"
)

// newLedger abre um banco novo e migrado. O relógio começa ontem e avança 1 min por chamada,
// garantindo ordem determinística e lançamentos sempre "já ocorridos".
func newLedger(t *testing.T) (*app.Ledger, *postgres.Store) {
	t.Helper()
	s, err := postgres.Open(t.Context(), pgtest.New(t), 4)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(t.Context(), postgres.MigrateUp, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	clock := time.Now().Add(-24 * time.Hour).Truncate(time.Second)
	return app.NewLedger(s, func() time.Time { clock = clock.Add(time.Minute); return clock }), s
}

func add(t *testing.T, l *app.Ledger, kind app.Kind, cents int64, desc, tag string) app.TxView {
	t.Helper()
	v, err := l.Add(t.Context(), app.AddInput{Kind: kind, AmountCents: cents, Description: desc, CategoryTag: tag, Source: app.SourceCommand})
	if err != nil {
		t.Fatalf("Add(%d %q #%s): %v", cents, desc, tag, err)
	}
	return v
}

func TestAddResolvesCategories(t *testing.T) {
	l, _ := newLedger(t)

	v := add(t, l, app.KindExpense, 4590, "  ifood   jantar ", "Delivery")
	if v.Category != "Delivery" || v.ParentCategory != "Alimentação" || v.CategoryLabel() != "Delivery (Alimentação)" {
		t.Errorf("categoria: %+v", v)
	}
	if v.Description != "ifood jantar" || v.Account != "Carteira" || v.AmountCents != 4590 || v.Kind != app.KindExpense {
		t.Errorf("lançamento: %+v", v)
	}

	for tag, want := range map[string]string{
		"":                  "Outros",
		"educacao":          "Educação", // sem acento
		"EDUCAÇÃO":          "Educação",
		"app_de_transporte": "App de transporte",
		"outros":            "Outros", // existe só como raiz de despesa
	} {
		if got := add(t, l, app.KindExpense, 100, "x", tag); got.Category != want {
			t.Errorf("#%s → %q, quer %q", tag, got.Category, want)
		}
	}

	if got := add(t, l, app.KindIncome, 500000, "salário", "salario"); got.Category != "Salário" || got.Kind != app.KindIncome {
		t.Errorf("receita: %+v", got)
	}
}

func TestAddErrors(t *testing.T) {
	l, _ := newLedger(t)
	ctx := t.Context()

	_, err := l.Add(ctx, app.AddInput{Kind: app.KindExpense, AmountCents: 100, CategoryTag: "naoexiste", Source: app.SourceCommand})
	var nf *app.CategoryNotFoundError
	if !errors.As(err, &nf) || nf.Tag != "naoexiste" {
		t.Errorf("tag inexistente: %v", err)
	}

	// categoria de receita usada numa despesa
	_, err = l.Add(ctx, app.AddInput{Kind: app.KindExpense, AmountCents: 100, CategoryTag: "salario", Source: app.SourceCommand})
	if !errors.As(err, &nf) {
		t.Errorf("tag de outro tipo: %v", err)
	}

	_, err = l.Add(ctx, app.AddInput{Kind: app.KindExpense, AmountCents: 100, Description: strings.Repeat("á", app.MaxDescriptionLen+1), Source: app.SourceCommand})
	if !errors.Is(err, app.ErrDescTooLong) {
		t.Errorf("descrição longa: %v", err)
	}
}

func TestBalancesAndDelete(t *testing.T) {
	l, _ := newLedger(t)
	ctx := t.Context()

	add(t, l, app.KindIncome, 500000, "salário", "salario")
	add(t, l, app.KindExpense, 4590, "ifood", "delivery")
	last := add(t, l, app.KindExpense, 1000, "café", "")

	bal, err := l.Balances(ctx)
	if err != nil || len(bal) != 1 || bal[0].Account != "Carteira" || bal[0].Cents != 500000-4590-1000 {
		t.Fatalf("saldos: %+v %v", bal, err)
	}

	got, err := l.LastCreated(ctx)
	if err != nil || got.ID != last.ID {
		t.Fatalf("LastCreated = %+v, %v; quer id %d", got, err, last.ID)
	}
	if err := l.Delete(ctx, last.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := l.Delete(ctx, last.ID); !errors.Is(err, app.ErrNotFound) {
		t.Errorf("Delete repetido = %v, quer ErrNotFound", err)
	}
	if _, err := l.Get(ctx, last.ID); !errors.Is(err, app.ErrNotFound) {
		t.Errorf("Get de excluído = %v, quer ErrNotFound", err)
	}

	bal, _ = l.Balances(ctx)
	if bal[0].Cents != 500000-4590 {
		t.Errorf("saldo após excluir = %d", bal[0].Cents)
	}
}

func TestLastCreatedEmpty(t *testing.T) {
	l, _ := newLedger(t)
	if _, err := l.LastCreated(t.Context()); !errors.Is(err, app.ErrNoTransactions) {
		t.Errorf("err = %v, quer ErrNoTransactions", err)
	}
}

func TestStatementPagination(t *testing.T) {
	l, _ := newLedger(t)
	ctx := t.Context()
	for i := range 12 {
		add(t, l, app.KindExpense, int64(100+i), "item", "")
	}

	p0, more, err := l.Statement(ctx, 0, 5)
	if err != nil || len(p0) != 5 || !more || p0[0].AmountCents != 111 {
		t.Fatalf("página 0: len=%d more=%v err=%v primeiro=%+v", len(p0), more, err, p0)
	}
	p2, more, _ := l.Statement(ctx, 2, 5)
	if len(p2) != 2 || more || p2[1].AmountCents != 100 {
		t.Errorf("página 2: len=%d more=%v %+v", len(p2), more, p2)
	}
	p9, more, _ := l.Statement(ctx, 9, 5)
	if len(p9) != 0 || more {
		t.Errorf("página além do fim: len=%d more=%v", len(p9), more)
	}
}

func TestCategoriesListing(t *testing.T) {
	l, _ := newLedger(t)
	cats, err := l.Categories(t.Context(), app.KindExpense)
	if err != nil {
		t.Fatal(err)
	}
	// cada subcategoria aparece logo depois da sua raiz
	for i, c := range cats {
		if c.Parent != "" && cats[i-1].Parent == "" && cats[i-1].Name != c.Parent {
			t.Errorf("subcategoria %q fora do lugar (depois de %q)", c.Name, cats[i-1].Name)
		}
	}
	found := false
	for _, c := range cats {
		if c.Name == "App de transporte" && c.Tag == "appdetransporte" && c.Parent == "Transporte" {
			found = true
		}
	}
	if !found {
		t.Errorf("App de transporte não listada corretamente: %+v", cats)
	}
}

func TestTag(t *testing.T) {
	for in, want := range map[string]string{
		"Alimentação": "alimentacao", "App de transporte": "appdetransporte", "Contas da casa": "contasdacasa",
		"#Saúde!": "saude", "Ônibus": "onibus", "Pão": "pao",
	} {
		if got := app.Tag(in); got != want {
			t.Errorf("Tag(%q) = %q, quer %q", in, got, want)
		}
	}
}
