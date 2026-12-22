// Package app contém os casos de uso do finAi, independentes do Telegram e do banco.
package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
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
	KindIncome   Kind = "income"
	KindExpense  Kind = "expense"
	KindTransfer Kind = "transfer"
)

// Source é a origem de um lançamento.
type Source string

// Origens de lançamento.
const (
	SourceCommand   Source = "command"   // /gasto ou /receita (entra confirmado)
	SourceText      Source = "text"      // texto livre interpretado pela IA (entra pendente)
	SourceAudio     Source = "audio"     // mensagem de voz transcrita (entra pendente)
	SourcePhoto     Source = "photo"     // foto de comprovante (entra pendente)
	SourceRecurring Source = "recurring" // gerado por uma recorrência (entra pendente)
)

// Status de um lançamento.
const (
	StatusPending   = "pending"
	StatusConfirmed = "confirmed"
)

// MaxDescriptionLen limita a descrição (em caracteres).
const MaxDescriptionLen = 200

// DefaultCategoryName é a categoria usada quando nenhuma é informada.
const DefaultCategoryName = "Outros"

// Erros de negócio. A camada de transporte os traduz em mensagens ao usuário.
var (
	ErrNotFound       = errors.New("não encontrado")
	ErrNoTransactions = errors.New("nenhum lançamento")
	ErrDescTooLong    = fmt.Errorf("descrição com mais de %d caracteres", MaxDescriptionLen)
	ErrNotPending     = errors.New("lançamento não está pendente")
	ErrWrongCategory  = errors.New("categoria inválida para o lançamento")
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
	ConfirmTransaction(ctx context.Context, id int64) (int64, error)
	CancelPendingTransaction(ctx context.Context, id int64) (int64, error)
	SetPendingTransactionCategory(ctx context.Context, arg sqlcgen.SetPendingTransactionCategoryParams) (int64, error)
	GetCategoryRule(ctx context.Context, arg sqlcgen.GetCategoryRuleParams) (sqlcgen.GetCategoryRuleRow, error)
	UpsertCategoryRule(ctx context.Context, arg sqlcgen.UpsertCategoryRuleParams) error
	TouchCategoryRule(ctx context.Context, id int64) error
	CategoryStore
	AccountStore
	CreateInstallments(ctx context.Context, rows []sqlcgen.CreateInstallmentParams) ([]sqlcgen.Transaction, error)
	CardPeriodTotal(ctx context.Context, arg sqlcgen.CardPeriodTotalParams) (int64, error)
	EditConfirmedTransactions(ctx context.Context, arg sqlcgen.EditConfirmedTransactionsParams) (int64, error)
	SoftDeleteConfirmedTransactions(ctx context.Context, arg sqlcgen.SoftDeleteConfirmedTransactionsParams) (int64, error)
	AttachmentStore
	QueryStore
	BudgetStore
	RecurrenceStore
	DashboardStore
}

// Ledger registra e consulta lançamentos.
type Ledger struct {
	store LedgerStore
	now   func() time.Time
	loc   *time.Location // fuso de "dia" e "mês" (faturas, parcelas); padrão UTC
}

// SetLocation define o fuso usado para dias e meses (APP_TIMEZONE).
func (l *Ledger) SetLocation(loc *time.Location) {
	if loc != nil {
		l.loc = loc
	}
}

// NewLedger cria o Ledger. now pode ser nil (usa time.Now).
func NewLedger(store LedgerStore, now func() time.Time) *Ledger {
	if now == nil {
		now = time.Now
	}
	return &Ledger{store: store, now: now, loc: time.UTC}
}

// TxView é um lançamento pronto para exibição.
type TxView struct {
	ID             int64
	Source         Source // só em Get
	Kind           Kind
	AmountCents    int64
	Description    string
	OccurredAt     time.Time
	Account        string
	Category       string // "" se sem categoria
	ParentCategory string // "" se a categoria é raiz
	CategoryID     int64  // 0 se sem categoria
	Status         string // StatusPending ou StatusConfirmed (vazio nas listas do extrato)
	AccountID      int64  // só no Get
	ToAccount      string // destino, nas transferências

	InstallmentN     int   // 0 se não é parcela
	InstallmentTotal int   // 0 se não é parcela
	GroupTotalCents  int64 // soma das parcelas (só no Get)
	HasAttachment    bool  // tem comprovante (Get e extrato)
}

// Installment indica se é parcela de um parcelamento.
func (t TxView) Installment() bool { return t.InstallmentTotal > 1 }

// Pending indica se o lançamento aguarda confirmação.
func (t TxView) Pending() bool { return t.Status == StatusPending }

// CategoryLabel devolve "Delivery (Alimentação)", "Lazer" ou "Sem categoria".
func (t TxView) CategoryLabel() string {
	switch {
	case t.Kind == KindTransfer:
		return "Transferência"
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
	CategoryTag string // sem "#", digitada pelo usuário; inexistente = erro
	AccountRef  string // sem "@", digitada pelo usuário; vazio = conta padrão; inexistente = erro
	Source      Source

	// Usados no texto livre:
	SuggestedTag     string    // sugestão da IA; inexistente = ignorada
	SuggestedAccount string    // conta citada no texto livre; não reconhecida = conta padrão
	OccurredAt       time.Time // zero = agora
	Pending          bool      // grava como pendente (aguarda ✅)

	Installments int // 0 ou 1 = à vista; 2..MaxInstallments = parcelado (só despesa)
}

// MaxInstallments limita o número de parcelas.
const MaxInstallments = 48

// ErrInstallments: parcelamento inválido (receita ou fora de 2..MaxInstallments).
var ErrInstallments = fmt.Errorf("parcelamento só para despesas, de 2 a %d vezes", MaxInstallments)

// Add registra um lançamento na conta padrão. Categoria, nesta ordem: #tag digitada → regra
// aprendida para a descrição → sugestão da IA → "Outros".
func (l *Ledger) Add(ctx context.Context, in AddInput) (TxView, error) {
	desc := strings.Join(strings.Fields(in.Description), " ")
	if len([]rune(desc)) > MaxDescriptionLen {
		return TxView{}, ErrDescTooLong
	}
	if in.AmountCents <= 0 {
		return TxView{}, errors.New("app: valor deve ser positivo")
	}
	if in.Installments > 1 && (in.Kind != KindExpense || in.Installments > MaxInstallments || in.AmountCents < int64(in.Installments)) {
		return TxView{}, ErrInstallments
	}

	acc, err := l.accountFor(ctx, in.AccountRef, in.SuggestedAccount)
	if err != nil {
		return TxView{}, err
	}
	catID, err := l.categoryFor(ctx, in.Kind, desc, in.CategoryTag, in.SuggestedTag)
	if err != nil {
		return TxView{}, err
	}
	at := in.OccurredAt
	if at.IsZero() {
		at = l.now()
	}
	status := StatusConfirmed
	if in.Pending {
		status = StatusPending
	}

	if in.Installments > 1 {
		return l.addInstallments(ctx, in, desc, at, acc.ID, catID, status)
	}
	tx, err := l.store.CreateTransaction(ctx, sqlcgen.CreateTransactionParams{
		Kind:        string(in.Kind),
		AmountCents: in.AmountCents,
		Description: desc,
		OccurredAt:  at.UTC(),
		AccountID:   acc.ID,
		CategoryID:  catID,
		Status:      status,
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
	v := view(r.ID, r.Kind, r.AmountCents, r.Description, r.OccurredAt, r.AccountName, r.TransferAccountName, r.CategoryName, r.ParentCategoryName)
	v.Status, v.AccountID, v.GroupTotalCents, v.Source = r.Status, r.AccountID, r.GroupTotalCents, Source(r.Source)
	v.HasAttachment = r.HasAttachment
	if r.InstallmentN != nil && r.InstallmentTotal != nil {
		v.InstallmentN, v.InstallmentTotal = int(*r.InstallmentN), int(*r.InstallmentTotal)
	}
	if r.CategoryID != nil {
		v.CategoryID = *r.CategoryID
	}
	return v, nil
}

// Confirm confirma um lançamento pendente. ErrNotFound se foi cancelado; ErrNotPending se já
// estava confirmado.
func (l *Ledger) Confirm(ctx context.Context, id int64) (TxView, error) {
	n, err := l.store.ConfirmTransaction(ctx, id)
	if err != nil {
		return TxView{}, fmt.Errorf("app: confirmando lançamento: %w", err)
	}
	if n == 0 {
		return TxView{}, l.whyNotPending(ctx, id)
	}
	return l.Get(ctx, id)
}

// Cancel descarta um lançamento pendente (exclusão lógica).
func (l *Ledger) Cancel(ctx context.Context, id int64) error {
	n, err := l.store.CancelPendingTransaction(ctx, id)
	if err != nil {
		return fmt.Errorf("app: cancelando lançamento: %w", err)
	}
	if n == 0 {
		return l.whyNotPending(ctx, id)
	}
	return nil
}

// SetCategory troca a categoria de um lançamento pendente e aprende a regra
// "descrição → categoria" para os próximos.
func (l *Ledger) SetCategory(ctx context.Context, id, categoryID int64) (TxView, error) {
	v, err := l.Get(ctx, id)
	if err != nil {
		return TxView{}, err
	}
	if !v.Pending() {
		return TxView{}, ErrNotPending
	}
	cats, err := l.store.ListActiveCategories(ctx, string(v.Kind))
	if err != nil {
		return TxView{}, fmt.Errorf("app: categorias: %w", err)
	}
	if !slices.ContainsFunc(cats, func(c sqlcgen.Category) bool { return c.ID == categoryID }) {
		return TxView{}, ErrWrongCategory
	}
	n, err := l.store.SetPendingTransactionCategory(ctx, sqlcgen.SetPendingTransactionCategoryParams{ID: id, CategoryID: &categoryID})
	if err != nil {
		return TxView{}, fmt.Errorf("app: trocando categoria: %w", err)
	}
	if n == 0 {
		return TxView{}, l.whyNotPending(ctx, id)
	}
	if pattern := RulePattern(v.Description); pattern != "" {
		err := l.store.UpsertCategoryRule(ctx, sqlcgen.UpsertCategoryRuleParams{Kind: string(v.Kind), Pattern: pattern, CategoryID: categoryID})
		if err != nil {
			return TxView{}, fmt.Errorf("app: gravando regra: %w", err)
		}
	}
	return l.Get(ctx, id)
}

func (l *Ledger) whyNotPending(ctx context.Context, id int64) error {
	v, err := l.Get(ctx, id)
	if err != nil {
		return err // ErrNotFound: cancelado ou desfeito
	}
	if !v.Pending() {
		return ErrNotPending
	}
	return fmt.Errorf("app: lançamento %d mudou durante a operação", id)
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
		out[i] = view(r.ID, r.Kind, r.AmountCents, r.Description, r.OccurredAt, r.AccountName, r.TransferAccountName, r.CategoryName, r.ParentCategoryName)
		out[i].HasAttachment = r.HasAttachment
		if r.InstallmentN != nil && r.InstallmentTotal != nil {
			out[i].InstallmentN, out[i].InstallmentTotal = int(*r.InstallmentN), int(*r.InstallmentTotal)
		}
	}
	return out, more, nil
}

// Balance é o saldo de uma conta.
type Balance struct {
	Account string
	Cents   int64
	Card    bool // cartão de crédito: saldo negativo = valor a pagar
}

// Balances devolve o saldo de cada conta ativa.
func (l *Ledger) Balances(ctx context.Context) ([]Balance, error) {
	rows, err := l.store.AccountBalances(ctx)
	if err != nil {
		return nil, fmt.Errorf("app: saldos: %w", err)
	}
	out := make([]Balance, len(rows))
	for i, r := range rows {
		out[i] = Balance{Account: r.Name, Cents: r.BalanceCents, Card: r.Type == string(AccountCard)}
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
	ID       int64
	ParentID int64 // 0 se raiz
	Kind     Kind
	Name     string
	Parent   string // "" se raiz
	Tag      string // como usar no comando, sem "#"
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
		out = append(out, CategoryInfo{ID: r.ID, Kind: kind, Name: r.Name, Tag: Tag(r.Name)})
		for _, ch := range children[r.ID] {
			out = append(out, CategoryInfo{ID: ch.ID, ParentID: r.ID, Kind: kind, Name: ch.Name, Parent: r.Name, Tag: Tag(ch.Name)})
		}
	}
	return out, nil
}

func (l *Ledger) categoryFor(ctx context.Context, kind Kind, desc, tag, suggested string) (*int64, error) {
	cats, err := l.store.ListActiveCategories(ctx, string(kind))
	if err != nil {
		return nil, fmt.Errorf("app: categorias: %w", err)
	}
	if tag != "" {
		return matchTag(cats, kind, tag)
	}

	if pattern := RulePattern(desc); pattern != "" {
		rule, err := l.store.GetCategoryRule(ctx, sqlcgen.GetCategoryRuleParams{Kind: string(kind), Pattern: pattern})
		switch {
		case err == nil:
			if err := l.store.TouchCategoryRule(ctx, rule.ID); err != nil {
				return nil, fmt.Errorf("app: regra: %w", err)
			}
			return &rule.CategoryID, nil
		case !errors.Is(err, pgx.ErrNoRows):
			return nil, fmt.Errorf("app: regra: %w", err)
		}
	}

	if suggested != "" {
		if id, err := matchTag(cats, kind, suggested); err == nil {
			return id, nil
		}
	}
	for _, c := range cats {
		if c.ParentID == nil && c.Name == DefaultCategoryName {
			return &c.ID, nil
		}
	}
	return nil, nil // sem "Outros" (arquivada?): fica sem categoria
}

func matchTag(cats []sqlcgen.Category, kind Kind, tag string) (*int64, error) {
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

// RulePattern normaliza uma descrição para as regras aprendidas: minúsculas, sem acento, só
// letras, dígitos e um espaço entre as palavras. "  iFood  Lanche!" → "ifood lanche".
func RulePattern(desc string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(desc) {
		r = unaccent(r)
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(r)
		default:
			space = true
		}
	}
	return b.String()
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

func view(id int64, kind string, amount int64, desc string, at time.Time, account string, to, cat, parent *string) TxView {
	v := TxView{ID: id, Kind: Kind(kind), AmountCents: amount, Description: desc, OccurredAt: at, Account: account}
	if to != nil {
		v.ToAccount = *to
	}
	if cat != nil {
		v.Category = *cat
	}
	if parent != nil {
		v.ParentCategory = *parent
	}
	return v
}
