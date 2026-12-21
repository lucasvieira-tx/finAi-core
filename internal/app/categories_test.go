package app_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

func catID(t *testing.T, l *app.Ledger, kind app.Kind, name string) int64 {
	t.Helper()
	cats, err := l.Categories(t.Context(), kind)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cats {
		if c.Name == name {
			return c.ID
		}
	}
	t.Fatalf("categoria %q não encontrada", name)
	return 0
}

func TestCreateCategory(t *testing.T) {
	l, _ := newLedger(t)
	ctx := t.Context()

	pets, err := l.CreateCategory(ctx, app.KindExpense, "  Pets  ", 0)
	if err != nil || pets.Name != "Pets" || pets.Tag != "pets" || pets.ParentID != 0 || pets.Kind != app.KindExpense {
		t.Fatalf("raiz: %+v %v", pets, err)
	}
	// subcategoria herda o tipo da raiz, mesmo pedindo outro
	vet, err := l.CreateCategory(ctx, app.KindIncome, "Veterinário", pets.ID)
	if err != nil || vet.Parent != "Pets" || vet.Kind != app.KindExpense {
		t.Fatalf("sub: %+v %v", vet, err)
	}
	if v := add(t, l, app.KindExpense, 100, "ração", "veterinario"); v.CategoryLabel() != "Veterinário (Pets)" {
		t.Errorf("tag da nova sub: %+v", v)
	}

	// mesmo nome em outro tipo pode
	if _, err := l.CreateCategory(ctx, app.KindIncome, "Pets", 0); err != nil {
		t.Errorf("mesmo nome em receita: %v", err)
	}

	var exists *app.CategoryExistsError
	for _, tc := range []struct {
		name   string
		parent int64
		want   error
	}{
		{"PETS!", 0, nil},               // mesma tag, maiúsculas e pontuação
		{"Delivery", 0, nil},            // tag de uma subcategoria existente
		{"", 0, app.ErrCategoryName},    //
		{"!!!", 0, app.ErrCategoryName}, //
		{strings.Repeat("a", 41), 0, app.ErrCategoryName},
		{"Filhote", vet.ID, app.ErrNestedCategory}, // 3 níveis
		{"X", 999999, app.ErrNotFound},
	} {
		_, err := l.CreateCategory(ctx, app.KindExpense, tc.name, tc.parent)
		if tc.want == nil {
			if !errors.As(err, &exists) {
				t.Errorf("%q: err = %v, quer CategoryExistsError", tc.name, err)
			}
			continue
		}
		if !errors.Is(err, tc.want) {
			t.Errorf("%q: err = %v, quer %v", tc.name, err, tc.want)
		}
	}
}

func TestRenameAndArchiveCategory(t *testing.T) {
	l, _ := newLedger(t)
	ctx := t.Context()
	alim := catID(t, l, app.KindExpense, "Alimentação")
	delivery := catID(t, l, app.KindExpense, "Delivery")
	outros := catID(t, l, app.KindExpense, "Outros")

	old := add(t, l, app.KindExpense, 4590, "ifood", "delivery")

	r, err := l.RenameCategory(ctx, delivery, "Apps de comida")
	if err != nil || r.Name != "Apps de comida" || r.Parent != "Alimentação" {
		t.Fatalf("renomear: %+v %v", r, err)
	}
	if _, err := l.RenameCategory(ctx, delivery, "Mercado"); err == nil {
		t.Error("renomear para uma tag existente deveria falhar")
	}
	if _, err := l.RenameCategory(ctx, delivery, "apps de COMIDA"); err != nil {
		t.Errorf("renomear para a própria tag: %v", err)
	}
	if _, err := l.RenameCategory(ctx, outros, "Diversos"); !errors.Is(err, app.ErrProtectedCategory) {
		t.Errorf("renomear Outros: %v", err)
	}
	if _, err := l.ArchiveCategory(ctx, outros); !errors.Is(err, app.ErrProtectedCategory) {
		t.Errorf("arquivar Outros: %v", err)
	}

	n, err := l.ArchiveCategory(ctx, alim)
	if err != nil || n != 4 { // Alimentação + Mercado, Restaurante, Apps de comida
		t.Fatalf("arquivar: n=%d err=%v", n, err)
	}
	cats, _ := l.Categories(ctx, app.KindExpense)
	for _, c := range cats {
		if c.Name == "Alimentação" || c.Parent == "Alimentação" {
			t.Errorf("arquivada ainda listada: %+v", c)
		}
	}
	if _, err := l.ArchiveCategory(ctx, alim); !errors.Is(err, app.ErrNotFound) {
		t.Errorf("arquivar de novo: %v", err)
	}
	if _, err := l.RenameCategory(ctx, delivery, "Y"); !errors.Is(err, app.ErrNotFound) {
		t.Errorf("renomear arquivada: %v", err)
	}
	if _, err := l.Category(ctx, delivery); !errors.Is(err, app.ErrNotFound) {
		t.Errorf("ler arquivada: %v", err)
	}
	// histórico mantido; a tag arquivada deixa de valer; o nome pode ser reusado
	if v, _ := l.Get(ctx, old.ID); v.Category != "apps de COMIDA" {
		t.Errorf("lançamento antigo perdeu a categoria: %+v", v)
	}
	if _, err := l.Add(ctx, app.AddInput{Kind: app.KindExpense, AmountCents: 1, CategoryTag: "mercado", Source: app.SourceCommand}); err == nil {
		t.Error("tag arquivada ainda aceita")
	}
	if _, err := l.CreateCategory(ctx, app.KindExpense, "Alimentação", 0); err != nil {
		t.Errorf("recriar nome arquivado: %v", err)
	}
}
