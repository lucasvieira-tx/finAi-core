package app_test

import (
	"errors"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

func ptr[T any](v T) *T { return &v }

func TestEditConfirmed(t *testing.T) {
	now := time.Date(2025, 12, 20, 10, 0, 0, 0, sp)
	l := ledgerAt(t, &now)
	ctx := t.Context()
	inter := newAccount(t, l, app.NewAccount{Type: app.AccountChecking, Name: "Inter"})

	v, err := l.Add(ctx, app.AddInput{Kind: app.KindExpense, AmountCents: 4590, Description: "ifood", Source: app.SourceCommand})
	if err != nil {
		t.Fatal(err)
	}
	e, err := l.Edit(ctx, v.ID, false, app.Change{AmountCents: 5000, Description: ptr("  ifood   jantar "), AccountID: inter.ID})
	if err != nil {
		t.Fatal(err)
	}
	if e.AmountCents != 5000 || e.Description != "ifood jantar" || e.Account != "Inter" {
		t.Fatalf("editado: %+v", e)
	}
	// data: ontem, mesma hora
	e, err = l.Edit(ctx, v.ID, false, app.Change{Date: time.Date(2025, 12, 19, 0, 0, 0, 0, sp)})
	if err != nil {
		t.Fatal(err)
	}
	if got := e.OccurredAt.In(sp); !got.Equal(time.Date(2025, 12, 19, 10, 0, 0, 0, sp)) {
		t.Fatalf("data: %v", got)
	}
	if _, err := l.Edit(ctx, v.ID, false, app.Change{Date: time.Date(2025, 12, 21, 0, 0, 0, 0, sp)}); !errors.Is(err, app.ErrFutureDate) {
		t.Fatalf("futuro: %v", err)
	}
	if _, err := l.Edit(ctx, v.ID, false, app.Change{Date: time.Date(1999, 12, 21, 0, 0, 0, 0, sp)}); !errors.Is(err, app.ErrDateRange) {
		t.Fatalf("antigo: %v", err)
	}

	// categoria: valida o tipo e ensina a regra
	cats, _ := l.Categories(ctx, app.KindIncome)
	if _, err := l.Edit(ctx, v.ID, false, app.Change{CategoryID: cats[0].ID}); !errors.Is(err, app.ErrWrongCategory) {
		t.Fatalf("categoria de receita: %v", err)
	}
	exp, _ := l.Categories(ctx, app.KindExpense)
	var lazer app.CategoryInfo
	for _, c := range exp {
		if c.Tag == "lazer" {
			lazer = c
		}
	}
	if _, err := l.Edit(ctx, v.ID, false, app.Change{CategoryID: lazer.ID}); err != nil {
		t.Fatal(err)
	}
	n, err := l.Add(ctx, app.AddInput{Kind: app.KindExpense, AmountCents: 100, Description: "ifood jantar", Source: app.SourceCommand})
	if err != nil || n.CategoryID != lazer.ID {
		t.Fatalf("regra aprendida: %+v %v", n, err)
	}

	// pendente não se edita por aqui; arquivada não serve de conta
	p, _ := l.Add(ctx, app.AddInput{Kind: app.KindExpense, AmountCents: 100, Source: app.SourceText, Pending: true})
	if _, err := l.Edit(ctx, p.ID, false, app.Change{AmountCents: 1}); !errors.Is(err, app.ErrEditPending) {
		t.Fatalf("pendente: %v", err)
	}
	if err := l.ArchiveAccount(ctx, inter.ID); err == nil {
		if _, err := l.Edit(ctx, n.ID, false, app.Change{AccountID: inter.ID}); !errors.Is(err, app.ErrAccountGone) {
			t.Fatalf("conta arquivada: %v", err)
		}
	}

	// transferência: sem categoria nem conta
	tr, err := l.Transfer(ctx, 1000, "carteira", "inter", "")
	if err == nil {
		if _, err := l.Edit(ctx, tr.ID, false, app.Change{CategoryID: lazer.ID}); !errors.Is(err, app.ErrEditTransfer) {
			t.Fatalf("transferência: %v", err)
		}
	}

	if err := l.DeleteConfirmed(ctx, v.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := l.DeleteConfirmed(ctx, v.ID, false); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("excluir de novo: %v", err)
	}
}

func TestEditInstallments(t *testing.T) {
	now := time.Date(2025, 12, 20, 10, 0, 0, 0, sp)
	l := ledgerAt(t, &now)
	ctx := t.Context()
	newAccount(t, l, app.NewAccount{Type: app.AccountCard, Name: "Nubank", ClosingDay: 5, DueDay: 12})
	first, err := l.Add(ctx, app.AddInput{Kind: app.KindExpense, AmountCents: 40000, Description: "tv", AccountRef: "nubank", Source: app.SourceCommand, Installments: 4})
	if err != nil {
		t.Fatal(err)
	}
	parcels := func() map[int]app.TxView {
		txs, _, err := l.Statement(ctx, 0, 50)
		if err != nil {
			t.Fatal(err)
		}
		out := map[int]app.TxView{}
		for _, x := range txs {
			out[x.InstallmentN] = x
		}
		return out
	}
	ps := parcels()
	if len(ps) != 4 {
		t.Fatalf("parcelas: %+v", ps)
	}

	// só a 2ª
	if _, err := l.Edit(ctx, ps[2].ID, false, app.Change{AmountCents: 15000}); err != nil {
		t.Fatal(err)
	}
	// a 3ª e as próximas: valor e data (+2 dias)
	day := ps[3].OccurredAt.In(sp).AddDate(0, 0, 2)
	if _, err := l.Edit(ctx, ps[3].ID, true, app.Change{AmountCents: 5000, Date: day, Description: ptr("tv sala")}); err != nil {
		t.Fatal(err)
	}
	got := parcels()
	want := map[int]int64{1: 10000, 2: 15000, 3: 5000, 4: 5000}
	for n, c := range want {
		if got[n].AmountCents != c {
			t.Errorf("parcela %d: %d, quer %d", n, got[n].AmountCents, c)
		}
	}
	if got[1].Description != "tv" || got[2].Description != "tv" || got[4].Description != "tv sala" {
		t.Errorf("descrições: %q %q %q", got[1].Description, got[2].Description, got[4].Description)
	}
	if d := got[4].OccurredAt.Sub(ps[4].OccurredAt); d != 48*time.Hour {
		t.Errorf("4ª deslocada %v", d)
	}
	if !got[2].OccurredAt.Equal(ps[2].OccurredAt) {
		t.Error("2ª mudou de data")
	}
	// parcela pode ir para o futuro
	if _, err := l.Edit(ctx, ps[4].ID, false, app.Change{Date: now.AddDate(1, 0, 0)}); err != nil {
		t.Fatalf("parcela no futuro: %v", err)
	}

	// excluir a 3ª e as próximas; depois a 1ª sozinha
	if err := l.DeleteConfirmed(ctx, ps[3].ID, true); err != nil {
		t.Fatal(err)
	}
	if err := l.DeleteConfirmed(ctx, first.ID, false); err != nil {
		t.Fatal(err)
	}
	got = parcels()
	if len(got) != 1 || got[2].AmountCents != 15000 {
		t.Fatalf("depois de excluir: %+v", got)
	}
}
