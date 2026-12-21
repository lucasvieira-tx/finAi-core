package app_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

func newAccount(t *testing.T, l *app.Ledger, in app.NewAccount) app.Account {
	t.Helper()
	a, err := l.CreateAccount(t.Context(), in)
	if err != nil {
		t.Fatalf("CreateAccount(%+v): %v", in, err)
	}
	return a
}

func TestCreateAccounts(t *testing.T) {
	l, _ := newLedger(t)
	ctx := t.Context()

	nu := newAccount(t, l, app.NewAccount{Type: app.AccountCard, Name: " Nubank ", InitialCents: 999, ClosingDay: 5, DueDay: 12})
	if nu.Name != "Nubank" || nu.Tag != "nubank" || !nu.IsCard() || nu.ClosingDay != 5 || nu.DueDay != 12 || nu.InitialCents != 0 || nu.IsDefault {
		t.Errorf("cartão: %+v", nu)
	}
	inter := newAccount(t, l, app.NewAccount{Type: app.AccountChecking, Name: "Banco Inter", InitialCents: 150000})
	if inter.Tag != "bancointer" || inter.InitialCents != 150000 || inter.ClosingDay != 0 {
		t.Errorf("corrente: %+v", inter)
	}

	var exists *app.AccountExistsError
	if _, err := l.CreateAccount(ctx, app.NewAccount{Type: app.AccountWallet, Name: "NUBANK!"}); !errors.As(err, &exists) {
		t.Errorf("nome repetido: %v", err)
	}
	for _, tc := range []struct {
		in   app.NewAccount
		want error
	}{
		{app.NewAccount{Type: app.AccountWallet, Name: "!!"}, app.ErrAccountName},
		{app.NewAccount{Type: app.AccountWallet, Name: strings.Repeat("a", 31)}, app.ErrAccountName},
		{app.NewAccount{Type: app.AccountCard, Name: "C6", ClosingDay: 0, DueDay: 10}, app.ErrCardDays},
		{app.NewAccount{Type: app.AccountCard, Name: "C6", ClosingDay: 5, DueDay: 32}, app.ErrCardDays},
	} {
		if _, err := l.CreateAccount(ctx, tc.in); !errors.Is(err, tc.want) {
			t.Errorf("%+v: err = %v, quer %v", tc.in, err, tc.want)
		}
	}
	if _, err := l.CreateAccount(ctx, app.NewAccount{Type: "bitcoin", Name: "X"}); err == nil {
		t.Error("tipo inválido aceito")
	}

	// resolução por @nome
	for ref, want := range map[string]string{"nubank": "Nubank", "@NuBank": "Nubank", "nu": "Nubank", "bancointer": "Banco Inter", "banco": "Banco Inter", "carteira": "Carteira"} {
		if a, err := l.ResolveAccount(ctx, ref); err != nil || a.Name != want {
			t.Errorf("ResolveAccount(%q) = %+v, %v; quer %s", ref, a, err, want)
		}
	}
	newAccount(t, l, app.NewAccount{Type: app.AccountSavings, Name: "Nuconta reserva"})
	var nf *app.AccountNotFoundError
	if _, err := l.ResolveAccount(ctx, "nu"); !errors.As(err, &nf) || len(nf.Options) != 4 {
		t.Errorf("prefixo ambíguo: %v %+v", err, nf)
	}
	if _, err := l.ResolveAccount(ctx, "xp"); !errors.As(err, &nf) {
		t.Errorf("inexistente: %v", err)
	}
}

func TestAccountChangesAndBalances(t *testing.T) {
	l, _ := newLedger(t)
	ctx := t.Context()
	nu := newAccount(t, l, app.NewAccount{Type: app.AccountCard, Name: "Nubank", ClosingDay: 5, DueDay: 12})
	inter := newAccount(t, l, app.NewAccount{Type: app.AccountChecking, Name: "Inter", InitialCents: 100000})

	// @conta no lançamento
	v, err := l.Add(ctx, app.AddInput{Kind: app.KindExpense, AmountCents: 4590, Description: "ifood", AccountRef: "nubank", Source: app.SourceCommand})
	if err != nil || v.Account != "Nubank" {
		t.Fatalf("Add @nubank: %+v %v", v, err)
	}
	var nf *app.AccountNotFoundError
	if _, err := l.Add(ctx, app.AddInput{Kind: app.KindExpense, AmountCents: 1, AccountRef: "xp", Source: app.SourceCommand}); !errors.As(err, &nf) {
		t.Errorf("@xp: %v", err)
	}
	// sugestão da IA não reconhecida cai na padrão
	if v, err := l.Add(ctx, app.AddInput{Kind: app.KindExpense, AmountCents: 1, SuggestedAccount: "xp", Source: app.SourceCommand}); err != nil || v.Account != "Carteira" {
		t.Errorf("sugestão inválida: %+v %v", v, err)
	}

	// transferência: pagar parte da fatura com o Inter
	tr, err := l.Transfer(ctx, 2000, "inter", "@nu", " pagamento  fatura ")
	if err != nil || tr.Kind != app.KindTransfer || tr.Account != "Inter" || tr.ToAccount != "Nubank" || tr.CategoryLabel() != "Transferência" || tr.Description != "pagamento fatura" {
		t.Fatalf("Transfer: %+v %v", tr, err)
	}
	if _, err := l.Transfer(ctx, 100, "inter", "inter", ""); !errors.Is(err, app.ErrSameAccount) {
		t.Errorf("mesma conta: %v", err)
	}
	bals, _ := l.Balances(ctx)
	got := map[string]app.Balance{}
	for _, b := range bals {
		got[b.Account] = b
	}
	if got["Inter"].Cents != 98000 || got["Nubank"].Cents != -2590 || !got["Nubank"].Card || got["Inter"].Card || got["Carteira"].Cents != -1 {
		t.Errorf("saldos: %+v", got)
	}

	// alterações
	if a, err := l.RenameAccount(ctx, inter.ID, "Banco Inter"); err != nil || a.Name != "Banco Inter" {
		t.Errorf("renomear: %+v %v", a, err)
	}
	if _, err := l.RenameAccount(ctx, inter.ID, "nubank"); err == nil {
		t.Error("renomear para nome existente")
	}
	if a, err := l.SetInitialBalance(ctx, inter.ID, -5000); err != nil || a.InitialCents != -5000 {
		t.Errorf("saldo inicial: %+v %v", a, err)
	}
	if a, err := l.SetCardDays(ctx, nu.ID, 28, 5); err != nil || a.ClosingDay != 28 || a.DueDay != 5 {
		t.Errorf("dias: %+v %v", a, err)
	}
	if _, err := l.SetCardDays(ctx, inter.ID, 1, 2); !errors.Is(err, app.ErrNotCard) {
		t.Errorf("dias em conta corrente: %v", err)
	}

	// conta padrão e arquivar
	carteira, _ := l.ResolveAccount(ctx, "carteira")
	if err := l.ArchiveAccount(ctx, carteira.ID); !errors.Is(err, app.ErrDefaultAccount) {
		t.Errorf("arquivar padrão: %v", err)
	}
	if a, err := l.SetDefault(ctx, inter.ID); err != nil || !a.IsDefault {
		t.Fatalf("SetDefault: %+v %v", a, err)
	}
	if accs, _ := l.Accounts(ctx); accs[0].Name != "Banco Inter" {
		t.Errorf("padrão não é a primeira: %+v", accs)
	}
	if v := add(t, l, app.KindExpense, 100, "x", ""); v.Account != "Banco Inter" {
		t.Errorf("lançamento sem @ deveria ir para a nova padrão: %+v", v)
	}
	if err := l.ArchiveAccount(ctx, carteira.ID); err != nil {
		t.Fatalf("arquivar: %v", err)
	}
	if _, err := l.SetDefault(ctx, carteira.ID); !errors.Is(err, app.ErrNotFound) {
		t.Errorf("padrão arquivada: %v", err)
	}
	if a, _ := l.ResolveAccount(ctx, "banco"); !a.IsDefault {
		t.Error("falha em SetDefault não pode deixar o sistema sem padrão")
	}
	if _, err := l.ResolveAccount(ctx, "carteira"); err == nil {
		t.Error("conta arquivada ainda resolvida")
	}
	if old, _ := l.Get(ctx, v.ID); old.ID == 0 {
		t.Error("lançamento sumiu")
	}
}

func TestSetPendingAccountAndFreeTextAccount(t *testing.T) {
	ft, l, f, now := newFreeText(t)
	ctx := t.Context()
	nu := newAccount(t, l, app.NewAccount{Type: app.AccountCard, Name: "Nubank", ClosingDay: 5, DueDay: 12})

	f.out = extraction("expense", "45,90", now.Format("2006-01-02"), "ifood", "delivery")
	f.out["account"] = "nubank"
	v, err := ft.Interpret(ctx, "gastei 45,90 no ifood no nubank")
	if err != nil || v.Account != "Nubank" {
		t.Fatalf("conta pela IA: %+v %v", v, err)
	}
	if !strings.Contains(f.last.System, "- nubank: Nubank (cartão de crédito)") || !strings.Contains(f.last.System, "- carteira: Carteira (carteira)") {
		t.Errorf("prompt sem contas:\n%s", f.last.System)
	}

	carteira, _ := l.ResolveAccount(ctx, "carteira")
	if v2, err := l.SetPendingAccount(ctx, v.ID, carteira.ID); err != nil || v2.Account != "Carteira" {
		t.Errorf("SetPendingAccount: %+v %v", v2, err)
	}
	if _, err := l.SetPendingAccount(ctx, v.ID, 999999); !errors.Is(err, app.ErrNotFound) {
		t.Errorf("conta inexistente: %v", err)
	}
	if _, err := l.Confirm(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := l.SetPendingAccount(ctx, v.ID, nu.ID); !errors.Is(err, app.ErrNotPending) {
		t.Errorf("confirmado: %v", err)
	}
}
