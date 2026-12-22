package app_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

// answerTable: a IA devolve, para a linha que contém a chave, o movimento da tabela.
type mov struct {
	day         time.Time
	amount      string
	kind        string
	installment string
}

func answerTable(table map[string]mov) func(int, string) map[string]any {
	return func(_ int, text string) map[string]any {
		for key, m := range table {
			if strings.Contains(text, key) {
				it := item(m.day, m.amount, m.kind, key, "outros")
				it["installment"] = m.installment
				return it
			}
		}
		return nil
	}
}

// closingAt: o saldo final está na linha que contém "SALDO FINAL".
func closingAt(amount string, day time.Time) func(map[int]string) map[string]any {
	return func(lines map[int]string) map[string]any {
		for n, text := range lines {
			if strings.Contains(text, "SALDO FINAL") {
				return map[string]any{"closing_balance": amount, "closing_balance_line": n, "closing_balance_date": day.Format("2006-01-02")}
			}
		}
		return nil
	}
}

func balanceOf(t *testing.T, l *app.Ledger, name string) int64 {
	t.Helper()
	bals, err := l.Balances(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bals {
		if b.Account == name {
			return b.Cents
		}
	}
	t.Fatalf("conta %q sem saldo: %+v", name, bals)
	return 0
}

func TestImportTransfersAndBalance(t *testing.T) {
	now := time.Now().UTC().Add(-24 * time.Hour) // o relógio do newLedger está 1 dia atrás
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	d1, d2, d3 := today.AddDate(0, 0, -10), today.AddDate(0, 0, -5), today.AddDate(0, 0, -3)
	fake := &importAI{
		answer: answerTable(map[string]mov{
			"TED ENVIADA":      {d1, "500,00", "expense", ""},
			"PIX ENVIADO":      {d2, "150,00", "expense", ""},
			"PAGAMENTO FATURA": {d3, "300,00", "expense", ""},
			"IFOOD":            {d3, "89,90", "expense", ""},
			"TRANSF ":          {today, "200,00", "expense", ""}, // "NUBANK" vira [pessoa] depois de TRANSF
		}),
		extra: closingAt("1.000,00", d3),
	}
	l, store := newLedger(t)
	im := app.NewImporter(l, store, fake, time.UTC, app.ImporterOptions{OwnerNames: []string{"João Lucas Vieira"}})
	ctx := t.Context()
	if _, err := l.CreateAccount(ctx, app.NewAccount{Type: app.AccountChecking, Name: "Nubank"}); err != nil {
		t.Fatal(err)
	}
	if _, err := l.CreateAccount(ctx, app.NewAccount{Type: app.AccountCard, Name: "Cartão", ClosingDay: 10, DueDay: 20}); err != nil {
		t.Fatal(err)
	}
	// o outro lado da TED já está no bot, lançado à mão na Nubank
	if _, err := l.Add(ctx, app.AddInput{Kind: app.KindIncome, AmountCents: 50000, Description: "ted recebida", AccountRef: "nubank",
		Source: app.SourceCommand, OccurredAt: d1.Add(30 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	// e uma transferência feita com /transferir: a linha do extrato é o mesmo dinheiro
	if _, err := l.Transfer(ctx, 20000, "carteira", "nubank", ""); err != nil {
		t.Fatal(err)
	}

	pdf := statementPDF(t, [][]string{
		{ddmm(d1), "TED ENVIADA JOÃO LUCAS VIEIRA", "-500,00"},
		{ddmm(d2), "PIX ENVIADO JOÃO LUCAS VIEIRA", "-150,00"},
		{ddmm(d3), "PAGAMENTO FATURA CARTAO", "-300,00"},
		{ddmm(d3), "IFOOD *RESTAURANTE", "-89,90"},
		{ddmm(today), "TRANSF NUBANK", "-200,00"},
		{ddmm(d3), "SALDO FINAL", "1.000,00"},
	})
	d, err := im.Read(ctx, app.ImportFile{Data: pdf, Caption: "@carteira"})
	if err != nil {
		t.Fatal(err)
	}
	s, err := im.Categorize(ctx, d.Key)
	if err != nil {
		t.Fatal(err)
	}
	if s.Count != 4 || s.Skipped != 1 || s.FailedCount != 0 || s.Closing == nil || *s.Closing != 100000 || !s.ClosingOn.Equal(d3) {
		t.Fatalf("resumo = %+v (closing %v)", s, s.Closing)
	}

	sugs, accepted, err := im.Transfers(ctx, s.ID)
	if err != nil || len(accepted) != 0 || len(sugs) != 3 {
		t.Fatalf("Transfers = %+v %+v %v", sugs, accepted, err)
	}
	ted, pix, fatura := sugs[0], sugs[1], sugs[2]
	if ted.AccountName != "Nubank" || ted.Match == nil || ted.Reason != "mesmo valor em Nubank" ||
		pix.AccountID != 0 || pix.Reason != "seu nome" ||
		fatura.AccountName != "Cartão" || fatura.Reason != "pagamento de fatura" {
		t.Fatalf("sugestões = %+v / %+v / %+v", ted, pix, fatura)
	}

	if n, err := im.AcceptTransfers(ctx, s.ID); err != nil || n != 2 {
		t.Fatalf("AcceptTransfers = %d, %v", n, err)
	}
	sugs, accepted, _ = im.Transfers(ctx, s.ID)
	if len(sugs) != 1 || sugs[0].TxID != pix.TxID || len(accepted) != 2 || !accepted[0].Merged || accepted[0].From != "Carteira" ||
		accepted[0].To != "Nubank" || accepted[1].To != "Cartão" || accepted[1].Merged {
		t.Fatalf("depois de aceitar: %+v %+v", sugs, accepted)
	}
	// o Pix: você escolhe a conta; depois desiste
	nubank := accountID(t, l, "Nubank")
	carteira := accountID(t, l, "Carteira")
	if err := im.AcceptTransfer(ctx, s.ID, pix.TxID, carteira); !errors.Is(err, app.ErrSameAccount) {
		t.Errorf("transferência para a própria conta: %v", err)
	}
	if err := im.AcceptTransfer(ctx, s.ID, pix.TxID, nubank); err != nil {
		t.Fatal(err)
	}
	if err := im.RevertTransfer(ctx, s.ID, pix.TxID); err != nil {
		t.Fatal(err)
	}
	if err := im.RevertTransfer(ctx, s.ID, pix.TxID); !errors.Is(err, app.ErrTransferGone) {
		t.Errorf("desfazer de novo: %v", err)
	}
	s, _ = im.Summary(ctx, s.ID)
	if s.Count != 4 || s.Transfers != 2 || s.TransferCts != 80000 || s.ExpenseCts != 23990 {
		t.Fatalf("resumo com transferências = %+v", s)
	}
	if _, ok, _ := im.BalanceCheck(ctx, s.ID); ok {
		t.Error("BalanceCheck antes de confirmar")
	}

	if _, err := im.Confirm(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	// a TED lançada à mão saiu: a transferência da importação a substitui
	if got := balanceOf(t, l, "Nubank"); got != 70000 {
		t.Errorf("Nubank = %d, want 70000", got)
	}
	if got := balanceOf(t, l, "Carteira"); got != -123990 {
		t.Errorf("Carteira = %d, want -123990", got)
	}

	b, ok, err := im.BalanceCheck(ctx, s.ID)
	if err != nil || !ok || b.Statement != 100000 || b.Bot != -103990 || b.Diff() != 203990 || b.AccountName != "Carteira" {
		t.Fatalf("BalanceCheck = %+v %v %v", b, ok, err)
	}
	if b, err = im.AdjustBalance(ctx, s.ID); err != nil || b.Initial != 203990 {
		t.Fatalf("AdjustBalance = %+v, %v", b, err)
	}
	if b, ok, _ = im.BalanceCheck(ctx, s.ID); !ok || b.Diff() != 0 {
		t.Errorf("depois de ajustar: %+v", b)
	}
	if _, err := im.AdjustBalance(ctx, s.ID); !errors.Is(err, app.ErrBalanceMatches) {
		t.Errorf("ajustar de novo: %v", err)
	}

	// desfazer: a TED à mão volta
	if _, err := im.Undo(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	if got := balanceOf(t, l, "Nubank"); got != 70000 {
		t.Errorf("Nubank depois de desfazer = %d, want 70000 (TED à mão + /transferir)", got)
	}

	// a mesma conta de novo: o saldo final ausente não quebra nada
	fake.extra = nil
	d, _ = im.Read(ctx, app.ImportFile{Data: statementPDF(t, [][]string{{ddmm(d3), "IFOOD *RESTAURANTE", "-89,90"}}), Caption: "@carteira"})
	if s, err = im.Categorize(ctx, d.Key); err != nil || s.Closing != nil {
		t.Errorf("sem saldo final: %+v %v", s, err)
	}
}

func TestImportClosingBalanceValidation(t *testing.T) {
	now := time.Now().UTC()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -2)
	cases := []struct {
		name, amount string
		want         *int64
	}{
		{"igual", "1.000,00", i64p(100000)},
		{"negativo", "-1.000,00", i64p(-100000)},
		{"inventado", "2.000,00", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &importAI{answer: answerTable(map[string]mov{"IFOOD": {day, "89,90", "expense", ""}}), extra: closingAt(tc.amount, day)}
			im, _, _ := newImporter(t, fake)
			pdf := statementPDF(t, [][]string{{ddmm(day), "IFOOD *RESTAURANTE", "-89,90"}, {ddmm(day), "SALDO FINAL", "1.000,00"}})
			d, err := im.Read(t.Context(), app.ImportFile{Data: pdf, Caption: "@carteira"})
			if err != nil {
				t.Fatal(err)
			}
			s, err := im.Categorize(t.Context(), d.Key)
			if err != nil {
				t.Fatal(err)
			}
			if (s.Closing == nil) != (tc.want == nil) || (s.Closing != nil && *s.Closing != *tc.want) {
				t.Errorf("Closing = %v, want %v", s.Closing, tc.want)
			}
		})
	}
}

func i64p(n int64) *int64 { return &n }

func accountID(t *testing.T, l *app.Ledger, name string) int64 {
	t.Helper()
	accs, err := l.Accounts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range accs {
		if a.Name == name {
			return a.ID
		}
	}
	t.Fatalf("conta %q não encontrada", name)
	return 0
}

func TestImportCardParcels(t *testing.T) {
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	recent, old := today.AddDate(0, 0, -2), today.AddDate(0, 0, -95)
	l, store := newLedger(t)
	ctx := t.Context()
	card, err := l.CreateAccount(ctx, app.NewAccount{Type: app.AccountCard, Name: "Cartão", ClosingDay: 10, DueDay: 20})
	if err != nil {
		t.Fatal(err)
	}
	fake := &importAI{
		answer: answerTable(map[string]mov{
			"LOJA PARCELADA": {old, "100,00", "expense", "4/10"},
			"LOJA ERRADA":    {old, "70,00", "expense", "5/10"}, // a IA leu uma parcela que não está escrita
			"MERCADO":        {recent, "50,00", "expense", ""},
			"ESTORNO":        {recent, "20,00", "income", ""},
		}),
		extra: closingAt("1.000,00", recent), // fatura não tem saldo: ignorado
	}
	im := app.NewImporter(l, store, fake, time.UTC, app.ImporterOptions{})
	pdf := statementPDF(t, [][]string{
		{ddmm(old), "LOJA PARCELADA PARC 04/10", "100,00"},
		{ddmm(old), "LOJA ERRADA PARC 02/10", "70,00"},
		{ddmm(recent), "MERCADO", "50,00"},
		{ddmm(recent), "ESTORNO LOJA", "-20,00"},
		{ddmm(recent), "SALDO FINAL", "1.000,00"},
	})
	d, err := im.Read(ctx, app.ImportFile{Data: pdf, Caption: "@cartao"})
	if err != nil {
		t.Fatal(err)
	}
	s, err := im.Categorize(ctx, d.Key)
	if err != nil {
		t.Fatal(err)
	}
	if s.Count != 4 || s.Closing != nil || s.IncomeCts != 2000 {
		t.Fatalf("resumo = %+v", s)
	}
	start := card.BillFor(recent, time.UTC).Start
	groups, _ := im.Groups(ctx, s.ID)
	days := map[string]time.Time{}
	for _, g := range groups {
		_, lines, err := im.Group(ctx, s.ID, g.Kind, g.CategoryID, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, ln := range lines {
			days[ln.Description] = ln.Day
		}
	}
	if !days["LOJA PARCELADA PARC"].Equal(start) {
		t.Errorf("parcela 4/10 em %v, want começo da fatura %v", days["LOJA PARCELADA PARC"], start)
	}
	if !days["LOJA ERRADA PARC"].Equal(old) {
		t.Errorf("parcela não escrita foi movida: %v", days["LOJA ERRADA PARC"])
	}
	if !s.From.Equal(start) && !s.From.Equal(old) {
		t.Errorf("período começa em %v", s.From)
	}
}
