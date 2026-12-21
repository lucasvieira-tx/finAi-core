// Package app contém os casos de uso do finAi, independentes do Telegram e do banco.
package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// Kind é o tipo de lançamento.
type Kind string

// Tipos de lançamento registráveis por comando.
const (
	KindIncome  Kind = "income"
	KindExpense Kind = "expense"
)

// Source é a origem de um lançamento.
type Source string

// SourceCommand: digitado pelo usuário com /gasto ou /receita (entra confirmado).
const SourceCommand Source = "command"

// MaxDescriptionLen limita a descrição (em caracteres).
const MaxDescriptionLen = 200

// DefaultCategoryName é a categoria usada quando nenhuma é informada.
const DefaultCategoryName = "Outros"

// Erros de negócio. A camada de transporte os traduz em mensagens ao usuário.
var (
	ErrNotFound       = errors.New("não encontrado")
	ErrNoTransactions = errors.New("nenhum lançamento")
	ErrDescTooLong    = fmt.Errorf("descrição com mais de %d caracteres", MaxDescriptionLen)
)

// CategoryNotFoundError: a #tag informada não corresponde a nenhuma categoria ativa.
type CategoryNotFoundError struct {
	Tag  string
	Kind Kind
}

func (e *CategoryNotFoundError) Error() string { return "categoria não encontrada: #" + e.Tag }

// AmbiguousCategoryError: a #tag corresponde a mais de uma categoria.
type AmbiguousCategoryError struct {
	Tag     string
	Matches []string // nomes completos ("Alimentação › Outros")
}

func (e *AmbiguousCategoryError) Error() string { return "categoria ambígua: #" + e.Tag }

// LedgerStore são as operações de banco usadas pelo Ledger (implementado por postgres.Store).
type LedgerStore interface {
	GetDefaultAccount(ctx context.Context) (sqlcgen.Account, error)
	ListActiveCategories(ctx context.Context, kind string) ([]sqlcgen.Category, error)
	CreateTransaction(ctx context.Context, arg sqlcgen.CreateTransactionParams) (sqlcgen.Transaction, error)
	GetTransactionView(ctx context.Context, id int64) (sqlcgen.GetTransactionViewRow, error)
	ListTransactionViews(ctx context.Context, arg sqlcgen.ListTransactionViewsParams) ([]sqlcgen.ListTransactionViewsRow, error)
	AccountBalances(ctx context.Context) ([]sqlcgen.AccountBalancesRow, error)
	GetLastCreatedTransactionID(ctx context.Context) (int64, error)
	SoftDeleteTransaction(ctx context.Context, id int64) (int64, error)
}

// Ledger registra e consulta lançamentos.
type Ledger struct {
	store LedgerStore
	now   func() time.Time
}

// NewLedger cria o Ledger. now pode ser nil (usa time.Now).
func NewLedger(store LedgerStore, now func() time.Time) *Ledger {
	if now == nil {
		now = time.Now
	}
	return &Ledger{store: store, now: now}
}

// TxView é um lançamento pronto para exibição.
type TxView struct {
	ID             int64
	Kind           Kind
	AmountCents    int64
	Description    string
	OccurredAt     time.Time
	Account        string
	Category       string // "" se sem categoria
	ParentCategory string // "" se a categoria é raiz
}

// CategoryLabel devolve "Delivery (Alimentação)", "Lazer" ou "Sem categoria".
func (t TxView) CategoryLabel() string {
	switch {
	case t.Category == "":
		return "Sem categoria"
	case t.ParentCategory != "":
		return t.Category + " (" + t.ParentCategory + ")"
	default:
		return t.Category
	}
}

// AddInput são os dados de um novo lançamento.
type AddInput struct {
	Kind        Kind
	AmountCents int64
	Description string
	CategoryTag string // sem "#"; vazio = categoria padrão
	Source      Source
}

// Add registra um lançamento confirmado na conta padrão, agora.
func (l *Ledger) Add(ctx context.Context, in AddInput) (TxView, error) {
	desc := strings.Join(strings.Fields(in.Description), " ")
	if len([]rune(desc)) > MaxDescriptionLen {
		return TxView{}, ErrDescTooLong
	}
	if in.AmountCents <= 0 {
		return TxView{}, errors.New("app: valor deve ser positivo")
	}

	acc, err := l.store.GetDefaultAccount(ctx)
	if err != nil {
		return TxView{}, fmt.Errorf("app: conta padrão: %w", err)
	}
	catID, err := l.resolveCategory(ctx, in.Kind, in.CategoryTag)
	if err != nil {
		return TxView{}, err
	}

	tx, err := l.store.CreateTransaction(ctx, sqlcgen.CreateTransactionParams{
		Kind:        string(in.Kind),
		AmountCents: in.AmountCents,
		Description: desc,
		OccurredAt:  l.now().UTC(),
		AccountID:   acc.ID,
		CategoryID:  catID,
		Status:      "confirmed",
		Source:      string(in.Source),
	})
	if err != nil {
		return TxView{}, fmt.Errorf("app: criando lançamento: %w", err)
	}
	return l.Get(ctx, tx.ID)
}

// Get busca um lançamento não excluído.
func (l *Ledger) Get(ctx context.Context, id int64) (TxView, error) {
	r, err := l.store.GetTransactionView(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return TxView{}, ErrNotFound
	}
	if err != nil {
		return TxView{}, fmt.Errorf("app: lendo lançamento: %w", err)
	}
	return view(r.ID, r.Kind, r.AmountCents, r.Description, r.OccurredAt, r.AccountName, r.CategoryName, r.ParentCategoryName), nil
}

// Statement devolve uma página do extrato (page começa em 0) e se há páginas mais antigas.
func (l *Ledger) Statement(ctx context.Context, page, size int) ([]TxView, bool, error) {
	if page < 0 {
		page = 0
	}
	if size <= 0 || size > 50 {
		size = 10
	}
	rows, err := l.store.ListTransactionViews(ctx, sqlcgen.ListTransactionViewsParams{
		Limit:  int32(size + 1),    //nolint:gosec // size ≤ 50
		Offset: int32(page * size), //nolint:gosec // páginas pequenas
	})
	if err != nil {
		return nil, false, fmt.Errorf("app: extrato: %w", err)
	}
	more := len(rows) > size
	if more {
		rows = rows[:size]
	}
	out := make([]TxView, len(rows))
	for i, r := range rows {
		out[i] = view(r.ID, r.Kind, r.AmountCents, r.Description, r.OccurredAt, r.AccountName, r.CategoryName, r.ParentCategoryName)
	}
	return out, more, nil
}

// Balance é o saldo de uma conta.
type Balance struct {
	Account string
	Cents   int64
}

// Balances devolve o saldo de cada conta ativa.
func (l *Ledger) Balances(ctx context.Context) ([]Balance, error) {
	rows, err := l.store.AccountBalances(ctx)
	if err != nil {
		return nil, fmt.Errorf("app: saldos: %w", err)
	}
	out := make([]Balance, len(rows))
	for i, r := range rows {
		out[i] = Balance{Account: r.Name, Cents: r.BalanceCents}
	}
	return out, nil
}

// LastCreated devolve o último lançamento registrado (alvo do /desfazer).
func (l *Ledger) LastCreated(ctx context.Context) (TxView, error) {
	id, err := l.store.GetLastCreatedTransactionID(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return TxView{}, ErrNoTransactions
	}
	if err != nil {
		return TxView{}, fmt.Errorf("app: último lançamento: %w", err)
	}
	return l.Get(ctx, id)
}

// Delete exclui (logicamente) um lançamento. ErrNotFound se ele não existe ou já foi excluído.
func (l *Ledger) Delete(ctx context.Context, id int64) error {
	n, err := l.store.SoftDeleteTransaction(ctx, id)
	if err != nil {
		return fmt.Errorf("app: excluindo lançamento: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// CategoryInfo descreve uma categoria para listagem.
type CategoryInfo struct {
	Name   string
	Parent string // "" se raiz
	Tag    string // como usar no comando, sem "#"
}

// Categories lista as categorias ativas de um tipo: cada raiz seguida das suas subcategorias.
func (l *Ledger) Categories(ctx context.Context, kind Kind) ([]CategoryInfo, error) {
	cats, err := l.store.ListActiveCategories(ctx, string(kind))
	if err != nil {
		return nil, fmt.Errorf("app: categorias: %w", err)
	}
	names := map[int64]string{}
	children := map[int64][]sqlcgen.Category{}
	var roots []sqlcgen.Category
	for _, c := range cats {
		names[c.ID] = c.Name
		if c.ParentID == nil {
			roots = append(roots, c)
		} else {
			children[*c.ParentID] = append(children[*c.ParentID], c)
		}
	}
	var out []CategoryInfo
	for _, r := range roots {
		out = append(out, CategoryInfo{Name: r.Name, Tag: Tag(r.Name)})
		for _, ch := range children[r.ID] {
			out = append(out, CategoryInfo{Name: ch.Name, Parent: r.Name, Tag: Tag(ch.Name)})
		}
	}
	return out, nil
}

func (l *Ledger) resolveCategory(ctx context.Context, kind Kind, tag string) (*int64, error) {
	cats, err := l.store.ListActiveCategories(ctx, string(kind))
	if err != nil {
		return nil, fmt.Errorf("app: categorias: %w", err)
	}

	if tag == "" {
		for _, c := range cats {
			if c.ParentID == nil && c.Name == DefaultCategoryName {
				return &c.ID, nil
			}
		}
		return nil, nil // sem "Outros" (arquivada?): fica sem categoria
	}

	want := Tag(tag)
	names := map[int64]string{}
	for _, c := range cats {
		names[c.ID] = c.Name
	}
	var matches []sqlcgen.Category
	for _, c := range cats {
		if Tag(c.Name) == want {
			matches = append(matches, c)
		}
	}
	switch len(matches) {
	case 0:
		return nil, &CategoryNotFoundError{Tag: tag, Kind: kind}
	case 1:
		return &matches[0].ID, nil
	}
	// Prefere a raiz quando o nome também existe como subcategoria ("#outros").
	for _, c := range matches {
		if c.ParentID == nil {
			return &c.ID, nil
		}
	}
	amb := &AmbiguousCategoryError{Tag: tag}
	for _, c := range matches {
		amb.Matches = append(amb.Matches, names[*c.ParentID]+" › "+c.Name)
	}
	return nil, amb
}

// Tag normaliza um nome de categoria para uso como #tag: minúsculo, sem acentos, só letras e
// dígitos. "App de transporte" → "appdetransporte"; "Educação" → "educacao".
func Tag(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		r = unaccent(r)
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func unaccent(r rune) rune {
	switch r {
	case 'á', 'à', 'â', 'ã', 'ä':
		return 'a'
	case 'é', 'è', 'ê', 'ë':
		return 'e'
	case 'í', 'ì', 'î', 'ï':
		return 'i'
	case 'ó', 'ò', 'ô', 'õ', 'ö':
		return 'o'
	case 'ú', 'ù', 'û', 'ü':
		return 'u'
	case 'ç':
		return 'c'
	case 'ñ':
		return 'n'
	}
	return r
}

func view(id int64, kind string, amount int64, desc string, at time.Time, account string, cat, parent *string) TxView {
	v := TxView{ID: id, Kind: Kind(kind), AmountCents: amount, Description: desc, OccurredAt: at, Account: account}
	if cat != nil {
		v.Category = *cat
	}
	if parent != nil {
		v.ParentCategory = *parent
	}
	return v
}
