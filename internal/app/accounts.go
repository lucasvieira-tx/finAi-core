package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// AccountType é o tipo de conta.
type AccountType string

// Tipos de conta (iguais ao CHECK da tabela accounts).
const (
	AccountChecking AccountType = "checking"
	AccountWallet   AccountType = "wallet"
	AccountSavings  AccountType = "savings"
	AccountCard     AccountType = "credit_card"
)

// AccountTypes lista os tipos na ordem de exibição.
var AccountTypes = []AccountType{AccountChecking, AccountCard, AccountWallet, AccountSavings}

// Label devolve o nome do tipo em português, com emoji.
func (t AccountType) Label() string {
	switch t {
	case AccountChecking:
		return "🏦 Conta corrente"
	case AccountWallet:
		return "👛 Carteira"
	case AccountSavings:
		return "🐷 Poupança"
	case AccountCard:
		return "💳 Cartão de crédito"
	}
	return string(t)
}

// Valid indica se o tipo existe.
func (t AccountType) Valid() bool {
	for _, k := range AccountTypes {
		if t == k {
			return true
		}
	}
	return false
}

// MaxAccountNameLen limita o nome de uma conta (em caracteres).
const MaxAccountNameLen = 30

// Erros da gestão de contas.
var (
	ErrAccountName    = fmt.Errorf("o nome da conta precisa ter letras ou números e até %d caracteres", MaxAccountNameLen)
	ErrDefaultAccount = errors.New("a conta padrão não pode ser arquivada")
	ErrCardDays       = errors.New("dias de fechamento e vencimento entre 1 e 31")
	ErrNotCard        = errors.New("a conta não é um cartão de crédito")
	ErrSameAccount    = errors.New("origem e destino são a mesma conta")
)

// AccountExistsError: já existe uma conta ativa com o mesmo @nome.
type AccountExistsError struct{ Name string }

func (e *AccountExistsError) Error() string { return "já existe a conta " + e.Name }

// AccountNotFoundError: o @nome não corresponde a uma (e só uma) conta ativa.
type AccountNotFoundError struct {
	Ref     string
	Options []string // nomes das contas ativas, para a mensagem
}

func (e *AccountNotFoundError) Error() string { return "conta não encontrada: @" + e.Ref }

// AccountStore são as operações de banco da gestão de contas.
type AccountStore interface {
	GetAccount(ctx context.Context, id int64) (sqlcgen.Account, error)
	ListActiveAccounts(ctx context.Context) ([]sqlcgen.Account, error)
	CreateAccount(ctx context.Context, arg sqlcgen.CreateAccountParams) (sqlcgen.Account, error)
	RenameAccount(ctx context.Context, arg sqlcgen.RenameAccountParams) (int64, error)
	SetAccountInitialBalance(ctx context.Context, arg sqlcgen.SetAccountInitialBalanceParams) (int64, error)
	SetCardDays(ctx context.Context, arg sqlcgen.SetCardDaysParams) (int64, error)
	SetDefaultAccount(ctx context.Context, id int64) (int64, error)
	ArchiveAccount(ctx context.Context, id int64) (int64, error)
	SetPendingTransactionAccount(ctx context.Context, arg sqlcgen.SetPendingTransactionAccountParams) (int64, error)
}

// Account é uma conta para exibição.
type Account struct {
	ID           int64
	Name         string
	Tag          string // como usar no comando, sem "@"
	Type         AccountType
	InitialCents int64
	ClosingDay   int // só cartão
	DueDay       int // só cartão
	IsDefault    bool
}

// IsCard indica cartão de crédito.
func (a Account) IsCard() bool { return a.Type == AccountCard }

func toAccount(a sqlcgen.Account) Account {
	out := Account{ID: a.ID, Name: a.Name, Tag: Tag(a.Name), Type: AccountType(a.Type), InitialCents: a.InitialBalanceCents, IsDefault: a.IsDefault}
	if a.ClosingDay != nil {
		out.ClosingDay = int(*a.ClosingDay)
	}
	if a.DueDay != nil {
		out.DueDay = int(*a.DueDay)
	}
	return out
}

// Accounts lista as contas ativas (a padrão primeiro).
func (l *Ledger) Accounts(ctx context.Context) ([]Account, error) {
	rows, err := l.store.ListActiveAccounts(ctx)
	if err != nil {
		return nil, fmt.Errorf("app: contas: %w", err)
	}
	out := make([]Account, len(rows))
	for i, r := range rows {
		out[i] = toAccount(r)
	}
	return out, nil
}

// Account devolve uma conta ativa. ErrNotFound se não existe ou foi arquivada.
func (l *Ledger) Account(ctx context.Context, id int64) (Account, error) {
	a, err := l.store.GetAccount(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && a.ArchivedAt != nil) {
		return Account{}, ErrNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("app: lendo conta: %w", err)
	}
	return toAccount(a), nil
}

// ResolveAccount acha a conta ativa pelo @nome: igual à tag do nome, ou começo único dela
// ("@nu" acha "Nubank" se nenhuma outra começar com "nu").
func (l *Ledger) ResolveAccount(ctx context.Context, ref string) (Account, error) {
	accs, err := l.Accounts(ctx)
	if err != nil {
		return Account{}, err
	}
	want := Tag(strings.TrimPrefix(ref, "@"))
	var prefix []Account
	for _, a := range accs {
		if want != "" && a.Tag == want {
			return a, nil
		}
		if want != "" && strings.HasPrefix(a.Tag, want) {
			prefix = append(prefix, a)
		}
	}
	if len(prefix) == 1 {
		return prefix[0], nil
	}
	nf := &AccountNotFoundError{Ref: strings.TrimPrefix(ref, "@")}
	for _, a := range accs {
		nf.Options = append(nf.Options, a.Name)
	}
	return Account{}, nf
}

func (l *Ledger) accountFor(ctx context.Context, ref, suggested string) (Account, error) {
	if ref != "" {
		return l.ResolveAccount(ctx, ref)
	}
	if suggested != "" {
		if a, err := l.ResolveAccount(ctx, suggested); err == nil {
			return a, nil
		}
	}
	a, err := l.store.GetDefaultAccount(ctx)
	if err != nil {
		return Account{}, fmt.Errorf("app: conta padrão: %w", err)
	}
	return toAccount(a), nil
}

// NewAccount são os dados de uma conta nova.
type NewAccount struct {
	Type         AccountType
	Name         string
	InitialCents int64 // ignorado em cartão (começa em zero)
	ClosingDay   int   // obrigatório em cartão
	DueDay       int   // obrigatório em cartão
}

// CreateAccount cria uma conta. O @nome não pode repetir o de outra conta ativa.
func (l *Ledger) CreateAccount(ctx context.Context, in NewAccount) (Account, error) {
	if !in.Type.Valid() {
		return Account{}, fmt.Errorf("app: tipo de conta inválido %q", in.Type)
	}
	name, err := cleanAccountName(in.Name)
	if err != nil {
		return Account{}, err
	}
	if err := l.checkUniqueAccount(ctx, name, 0); err != nil {
		return Account{}, err
	}
	p := sqlcgen.CreateAccountParams{Name: name, Type: string(in.Type), InitialBalanceCents: in.InitialCents}
	if in.Type == AccountCard {
		if !validDay(in.ClosingDay) || !validDay(in.DueDay) {
			return Account{}, ErrCardDays
		}
		cd, dd := int16(in.ClosingDay), int16(in.DueDay) //nolint:gosec // 1..31
		p.ClosingDay, p.DueDay, p.InitialBalanceCents = &cd, &dd, 0
	}
	a, err := l.store.CreateAccount(ctx, p)
	if err != nil {
		return Account{}, fmt.Errorf("app: criando conta: %w", err)
	}
	return toAccount(a), nil
}

// RenameAccount troca o nome de uma conta ativa.
func (l *Ledger) RenameAccount(ctx context.Context, id int64, name string) (Account, error) {
	name, err := cleanAccountName(name)
	if err != nil {
		return Account{}, err
	}
	if err := l.checkUniqueAccount(ctx, name, id); err != nil {
		return Account{}, err
	}
	return l.updated(ctx, id)(l.store.RenameAccount(ctx, sqlcgen.RenameAccountParams{ID: id, Name: name}))
}

// SetInitialBalance troca o saldo inicial (o saldo de quando você começou a usar o finAi).
func (l *Ledger) SetInitialBalance(ctx context.Context, id, cents int64) (Account, error) {
	return l.updated(ctx, id)(l.store.SetAccountInitialBalance(ctx, sqlcgen.SetAccountInitialBalanceParams{ID: id, InitialBalanceCents: cents}))
}

// SetCardDays troca os dias de fechamento e vencimento de um cartão.
func (l *Ledger) SetCardDays(ctx context.Context, id int64, closing, due int) (Account, error) {
	if !validDay(closing) || !validDay(due) {
		return Account{}, ErrCardDays
	}
	a, err := l.Account(ctx, id)
	if err != nil {
		return Account{}, err
	}
	if !a.IsCard() {
		return Account{}, ErrNotCard
	}
	cd, dd := int16(closing), int16(due) //nolint:gosec // 1..31
	return l.updated(ctx, id)(l.store.SetCardDays(ctx, sqlcgen.SetCardDaysParams{ID: id, ClosingDay: &cd, DueDay: &dd}))
}

// SetDefault torna a conta a padrão (usada quando o lançamento não diz a conta).
func (l *Ledger) SetDefault(ctx context.Context, id int64) (Account, error) {
	return l.updated(ctx, id)(l.store.SetDefaultAccount(ctx, id))
}

// ArchiveAccount arquiva uma conta. Ela some do /saldo e das escolhas; os lançamentos ficam.
func (l *Ledger) ArchiveAccount(ctx context.Context, id int64) error {
	a, err := l.Account(ctx, id)
	if err != nil {
		return err
	}
	if a.IsDefault {
		return ErrDefaultAccount
	}
	n, err := l.store.ArchiveAccount(ctx, id)
	if err != nil {
		return fmt.Errorf("app: arquivando conta: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// updated converte o resultado de um UPDATE (linhas afetadas) na conta atualizada.
func (l *Ledger) updated(ctx context.Context, id int64) func(int64, error) (Account, error) {
	return func(n int64, err error) (Account, error) {
		if err != nil {
			return Account{}, fmt.Errorf("app: atualizando conta: %w", err)
		}
		if n == 0 {
			return Account{}, ErrNotFound
		}
		return l.Account(ctx, id)
	}
}

// Transfer registra uma transferência confirmada entre duas contas (não é receita nem despesa).
func (l *Ledger) Transfer(ctx context.Context, cents int64, fromRef, toRef, desc string) (TxView, error) {
	if cents <= 0 {
		return TxView{}, errors.New("app: valor deve ser positivo")
	}
	desc = strings.Join(strings.Fields(desc), " ")
	if len([]rune(desc)) > MaxDescriptionLen {
		return TxView{}, ErrDescTooLong
	}
	from, err := l.ResolveAccount(ctx, fromRef)
	if err != nil {
		return TxView{}, err
	}
	to, err := l.ResolveAccount(ctx, toRef)
	if err != nil {
		return TxView{}, err
	}
	return l.transfer(ctx, cents, from, to, desc)
}

func (l *Ledger) transfer(ctx context.Context, cents int64, from, to Account, desc string) (TxView, error) {
	if cents <= 0 {
		return TxView{}, errors.New("app: valor deve ser positivo")
	}
	if from.ID == to.ID {
		return TxView{}, ErrSameAccount
	}
	tx, err := l.store.CreateTransaction(ctx, sqlcgen.CreateTransactionParams{
		Kind: string(KindTransfer), AmountCents: cents, Description: desc, OccurredAt: l.now().UTC(),
		AccountID: from.ID, TransferAccountID: &to.ID, Status: StatusConfirmed, Source: string(SourceCommand),
	})
	if err != nil {
		return TxView{}, fmt.Errorf("app: criando transferência: %w", err)
	}
	return l.Get(ctx, tx.ID)
}

// SetPendingAccount troca a conta de um lançamento pendente.
func (l *Ledger) SetPendingAccount(ctx context.Context, id, accountID int64) (TxView, error) {
	if _, err := l.Account(ctx, accountID); err != nil {
		return TxView{}, err
	}
	n, err := l.store.SetPendingTransactionAccount(ctx, sqlcgen.SetPendingTransactionAccountParams{ID: id, AccountID: accountID})
	if err != nil {
		return TxView{}, fmt.Errorf("app: trocando conta: %w", err)
	}
	if n == 0 {
		return TxView{}, l.whyNotPending(ctx, id)
	}
	return l.Get(ctx, id)
}

func (l *Ledger) checkUniqueAccount(ctx context.Context, name string, except int64) error {
	accs, err := l.Accounts(ctx)
	if err != nil {
		return err
	}
	for _, a := range accs {
		if a.ID != except && a.Tag == Tag(name) {
			return &AccountExistsError{Name: a.Name}
		}
	}
	return nil
}

func cleanAccountName(name string) (string, error) {
	name = strings.TrimPrefix(strings.Join(strings.Fields(name), " "), "@")
	if Tag(name) == "" || len([]rune(name)) > MaxAccountNameLen {
		return "", ErrAccountName
	}
	return name, nil
}

func validDay(d int) bool { return d >= 1 && d <= 31 }
