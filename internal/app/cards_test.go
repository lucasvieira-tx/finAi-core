package app_test

import (
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/pgtest"
)

func TestSplitInstallments(t *testing.T) {
	for _, tc := range []struct {
		total int64
		n     int
		want  []int64
	}{
		{10000, 3, []int64{3334, 3333, 3333}},
		{300000, 10, []int64{30000, 30000, 30000, 30000, 30000, 30000, 30000, 30000, 30000, 30000}},
		{5, 2, []int64{3, 2}},
	} {
		got := app.SplitInstallments(tc.total, tc.n)
		var sum int64
		for i, c := range got {
			sum += c
			if c != tc.want[i] {
				t.Errorf("Split(%d, %d) = %v, quer %v", tc.total, tc.n, got, tc.want)
				break
			}
		}
		if sum != tc.total {
			t.Errorf("soma %d ≠ %d", sum, tc.total)
		}
	}
}

func TestBillFor(t *testing.T) {
	card := app.Account{Type: app.AccountCard, ClosingDay: 5, DueDay: 12}
	late := app.Account{Type: app.AccountCard, ClosingDay: 28, DueDay: 5} // vence no mês seguinte
	end := app.Account{Type: app.AccountCard, ClosingDay: 31, DueDay: 10}
	d := func(y int, m time.Month, day, h int) time.Time { return time.Date(y, m, day, h, 0, 0, 0, sp) }
	for _, tc := range []struct {
		acc            app.Account
		at             time.Time
		closing, due   string
		start, endDate string
	}{
		{card, d(2026, 12, 21, 10), "2027-01-05", "2027-01-12", "2026-12-06", "2027-01-06"},
		{card, d(2026, 12, 5, 23), "2026-12-05", "2026-12-12", "2026-11-06", "2026-12-06"}, // dia do fechamento ainda entra
		{card, d(2026, 12, 6, 0), "2027-01-05", "2027-01-12", "2026-12-06", "2027-01-06"},
		{late, d(2026, 12, 21, 10), "2026-12-28", "2027-01-05", "2026-11-29", "2026-12-29"},
		{end, d(2027, 2, 10, 10), "2027-02-28", "2027-03-10", "2027-02-01", "2027-03-01"}, // 31 → fim de fevereiro
	} {
		b := tc.acc.BillFor(tc.at, sp)
		f := func(t time.Time) string { return t.Format("2006-01-02") }
		if f(b.Closing) != tc.closing || f(b.Due) != tc.due || f(b.Start) != tc.start || f(b.End) != tc.endDate {
			t.Errorf("BillFor(%v, F%d V%d) = fecha %s vence %s [%s, %s); quer %s %s [%s, %s)", tc.at, tc.acc.ClosingDay, tc.acc.DueDay,
				f(b.Closing), f(b.Due), f(b.Start), f(b.End), tc.closing, tc.due, tc.start, tc.endDate)
		}
	}
}

// ledgerAt abre um banco novo com o relógio parado em now (fuso de São Paulo).
func ledgerAt(t *testing.T, now *time.Time) *app.Ledger {
	t.Helper()
	s, err := postgres.Open(t.Context(), pgtest.New(t), 4)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(t.Context(), postgres.MigrateUp, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	l := app.NewLedger(s, func() time.Time { return *now })
	l.SetLocation(sp)
	return l
}

func TestInstallmentsAndBills(t *testing.T) {
	// "hoje" é 20/12/2026 10:00 em SP, mas no passado em relação ao relógio do banco (now()):
	// as parcelas a partir de janeiro de 2027 continuam "futuras" para o saldo só se forem
	// depois do now() real; por isso a data base fica bem no passado.
	now := time.Date(2025, 12, 20, 10, 0, 0, 0, sp)
	l := ledgerAt(t, &now)
	ctx := t.Context()
	nu := newAccount(t, l, app.NewAccount{Type: app.AccountCard, Name: "Nubank", ClosingDay: 5, DueDay: 12})
	inter := newAccount(t, l, app.NewAccount{Type: app.AccountChecking, Name: "Inter", InitialCents: 1_000_000})

	// compra antiga na fatura que fechou em 05/12
	if _, err := l.Add(ctx, app.AddInput{Kind: app.KindExpense, AmountCents: 20000, Description: "mercado",
		AccountRef: "nubank", Source: app.SourceCommand, OccurredAt: time.Date(2025, 11, 30, 12, 0, 0, 0, sp)}); err != nil {
		t.Fatal(err)
	}
	// TV em 3x, pendente
	v, err := l.Add(ctx, app.AddInput{Kind: app.KindExpense, AmountCents: 100000, Description: "tv", AccountRef: "nubank",
		Source: app.SourceText, Pending: true, Installments: 3})
	if err != nil {
		t.Fatal(err)
	}
	if !v.Installment() || v.InstallmentN != 1 || v.InstallmentTotal != 3 || v.AmountCents != 33334 || v.GroupTotalCents != 100000 || !v.Pending() {
		t.Fatalf("1ª parcela: %+v", v)
	}
	// confirmar vale para o grupo
	if _, err := l.Confirm(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	txs, _, _ := l.Statement(ctx, 0, 50)
	var seen []int
	for _, x := range txs {
		if x.Description == "tv" {
			seen = append(seen, x.InstallmentN)
			if x.Kind != app.KindExpense || x.Account != "Nubank" {
				t.Errorf("parcela: %+v", x)
			}
		}
	}
	if len(seen) != 3 { // todas no passado em relação ao relógio do banco
		t.Fatalf("parcelas confirmadas no extrato: %v", seen)
	}

	b, err := l.Bills(ctx, nu.ID)
	if err != nil {
		t.Fatal(err)
	}
	f := func(x time.Time) string { return x.Format("02/01/2006") }
	if f(b.Closed.Closing) != "05/12/2025" || b.Closed.TotalCents != 20000 {
		t.Errorf("fechada: %s %d", f(b.Closed.Closing), b.Closed.TotalCents)
	}
	if f(b.Open.Closing) != "05/01/2026" || f(b.Open.Due) != "12/01/2026" || b.Open.TotalCents != 33334 {
		t.Errorf("aberta: %s %s %d", f(b.Open.Closing), f(b.Open.Due), b.Open.TotalCents)
	}
	if f(b.Next.Closing) != "05/02/2026" || b.Next.TotalCents != 33333 {
		t.Errorf("próxima: %s %d", f(b.Next.Closing), b.Next.TotalCents)
	}
	// dívida = tudo que já ocorreu (o relógio do banco está no futuro: 200 + 1000); a pagar
	// = dívida − compras da aberta até "agora" (333,34)
	if b.PayableCents != 120000-33334 {
		t.Errorf("a pagar = %d", b.PayableCents)
	}

	pay, err := l.PayBill(ctx, nu.ID, inter.ID, 20000)
	if err != nil || pay.Kind != app.KindTransfer || pay.ToAccount != "Nubank" || pay.Description != "Pagamento da fatura" {
		t.Fatalf("PayBill: %+v %v", pay, err)
	}
	if b, _ = l.Bills(ctx, nu.ID); b.PayableCents != 120000-33334-20000 {
		t.Errorf("a pagar depois do pagamento = %d", b.PayableCents)
	}
	if _, err := l.PayBill(ctx, inter.ID, nu.ID, 100); !errors.Is(err, app.ErrNotCard) {
		t.Errorf("pagar conta corrente: %v", err)
	}
	if _, err := l.Bills(ctx, inter.ID); !errors.Is(err, app.ErrNotCard) {
		t.Errorf("fatura de conta corrente: %v", err)
	}

	// desfazer apaga o parcelamento todo
	if err := l.Delete(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	if b, _ = l.Bills(ctx, nu.ID); b.Open.TotalCents != 0 || b.Next.TotalCents != 0 {
		t.Errorf("parcelas sobraram: %+v", b)
	}
}

func TestInstallmentRules(t *testing.T) {
	l, _ := newLedger(t)
	ctx := t.Context()
	for _, in := range []app.AddInput{
		{Kind: app.KindIncome, AmountCents: 1000, Installments: 2, Source: app.SourceCommand},
		{Kind: app.KindExpense, AmountCents: 1000, Installments: 49, Source: app.SourceCommand},
		{Kind: app.KindExpense, AmountCents: 2, Installments: 3, Source: app.SourceCommand},
	} {
		if _, err := l.Add(ctx, in); !errors.Is(err, app.ErrInstallments) {
			t.Errorf("%+v: %v", in, err)
		}
	}
	// 31/01 + 1 mês = 28/02 (o dia é limitado ao fim do mês)
	at := time.Date(2025, 1, 31, 20, 0, 0, 0, sp)
	v, err := l.Add(ctx, app.AddInput{Kind: app.KindExpense, AmountCents: 300, Installments: 3, OccurredAt: at, Pending: true, Source: app.SourceCommand})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Cancel(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Get(ctx, v.ID+1); !errors.Is(err, app.ErrNotFound) {
		t.Errorf("cancelar deveria levar o grupo: %v", err)
	}
}

func TestFreeTextInstallments(t *testing.T) {
	ft, _, f, now := newFreeText(t)
	f.out = extraction("expense", "300", now.Format("2006-01-02"), "tv", "compras")
	f.out["installments"], f.out["amount_per_installment"] = 10, true
	v, err := ft.Interpret(t.Context(), "tv em 10x de 300")
	if err != nil || v.InstallmentTotal != 10 || v.GroupTotalCents != 300000 || v.AmountCents != 30000 {
		t.Fatalf("10x de 300: %+v %v", v, err)
	}
	f.out["amount"], f.out["amount_per_installment"] = "3000", false
	if v, err = ft.Interpret(t.Context(), "tv 3000 em 10x"); err != nil || v.GroupTotalCents != 300000 {
		t.Fatalf("3000 em 10x: %+v %v", v, err)
	}
	f.out["installments"] = 60
	if _, err := ft.Interpret(t.Context(), "x"); !errors.Is(err, app.ErrInstallments) {
		t.Errorf("60x: %v", err)
	}
	f.out = extraction("income", "300", now.Format("2006-01-02"), "freela", "freelance")
	f.out["installments"] = 3
	if v, err = ft.Interpret(t.Context(), "recebi 300 em 3x"); err != nil || v.Installment() || v.AmountCents != 30000 {
		t.Errorf("receita parcelada vira à vista: %+v %v", v, err)
	}
}
