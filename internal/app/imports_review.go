package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/lucasvieira-tx/finAi-core/internal/statement"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// Revisão da importação pendente (ADR 0017 §6): por categoria, trocar uma linha ou mover a
// categoria inteira (cada troca ensina a regra), e pôr de volta uma linha que parecia repetida.

// ImportReviewPage é o tamanho da página de linhas na revisão.
const ImportReviewPage = 8

// ErrDuplicateGone: a lista de repetidos saiu da memória, ou a linha já voltou.
var ErrDuplicateGone = errors.New("a linha repetida não está mais disponível")

// importReviewStore são as operações de banco da revisão (parte de ImportStore).
type importReviewStore interface {
	ImportCategoryGroups(ctx context.Context, importID *int64) ([]sqlcgen.ImportCategoryGroupsRow, error)
	ListImportGroupTransactions(ctx context.Context, arg sqlcgen.ListImportGroupTransactionsParams) ([]sqlcgen.ListImportGroupTransactionsRow, error)
	GetImportTransaction(ctx context.Context, arg sqlcgen.GetImportTransactionParams) (sqlcgen.GetImportTransactionRow, error)
	MoveImportCategory(ctx context.Context, arg sqlcgen.MoveImportCategoryParams, rule func(desc string) *sqlcgen.UpsertCategoryRuleParams) (int64, error)
	IncludeImportLine(ctx context.Context, row sqlcgen.CreateImportedTransactionParams, day pgtype.Date) (int64, bool, error)
}

// ImportGroup é uma categoria exata (raiz ou subcategoria) dentro da importação.
type ImportGroup struct {
	Kind       Kind
	CategoryID int64 // 0 = sem categoria
	Name       string
	Parent     string // "" se raiz
	Count      int
	Cents      int64
}

// Label: "Alimentação › Delivery", "Outros" ou "Sem categoria".
func (g ImportGroup) Label() string {
	switch {
	case g.Name == "":
		return "Sem categoria"
	case g.Parent != "":
		return g.Parent + " › " + g.Name
	}
	return g.Name
}

// ImportLine é um lançamento da importação, na revisão.
type ImportLine struct {
	ID          int64
	Kind        Kind
	AmountCents int64
	Description string
	Day         time.Time // no fuso
}

// ImportDuplicate é uma linha que ficou de fora por já estar no bot.
type ImportDuplicate struct {
	Line        statement.Line
	Kind        Kind
	AmountCents int64
	Description string
	Day         time.Time
	Similar     bool // parecida com um lançamento (pode voltar); false = a mesma linha de uma importação anterior
	Included    bool // já voltou para a importação

	row importRow
}

func importDuplicate(r importRow, similar bool) ImportDuplicate {
	return ImportDuplicate{Line: r.line, Kind: r.kind, AmountCents: r.cents, Description: r.desc, Day: r.day, Similar: similar, row: r}
}

func catPtr(id int64) *int64 {
	if id == 0 {
		return nil
	}
	return &id
}

// pendingImport garante que a importação existe e está pendente.
func (im *Importer) pendingImport(ctx context.Context, id int64) error {
	imp, err := im.store.GetImport(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrImportNotFound
	}
	if err != nil {
		return fmt.Errorf("app: lendo importação: %w", err)
	}
	if imp.Status != "pending" {
		return ErrImportNotPending
	}
	return nil
}

// Groups lista as categorias exatas da importação pendente (despesas, depois receitas).
func (im *Importer) Groups(ctx context.Context, id int64) ([]ImportGroup, error) {
	if err := im.pendingImport(ctx, id); err != nil {
		return nil, err
	}
	rows, err := im.store.ImportCategoryGroups(ctx, &id)
	if err != nil {
		return nil, fmt.Errorf("app: categorias da importação: %w", err)
	}
	out := make([]ImportGroup, len(rows))
	for i, r := range rows {
		g := ImportGroup{Kind: Kind(r.Kind), Name: r.CategoryName, Parent: r.ParentName, Count: int(r.TxCount), Cents: r.TotalCents}
		if r.CategoryID != nil {
			g.CategoryID = *r.CategoryID
		}
		out[i] = g
	}
	return out, nil
}

// Group devolve a categoria da importação e uma página das linhas dela (page começa em 0).
func (im *Importer) Group(ctx context.Context, id int64, kind Kind, categoryID int64, page int) (ImportGroup, []ImportLine, error) {
	groups, err := im.Groups(ctx, id)
	if err != nil {
		return ImportGroup{}, nil, err
	}
	i := slices.IndexFunc(groups, func(g ImportGroup) bool { return g.Kind == kind && g.CategoryID == categoryID })
	if i < 0 {
		return ImportGroup{}, nil, nil // ficou vazia (tudo foi movido)
	}
	g := groups[i]
	pages := (g.Count + ImportReviewPage - 1) / ImportReviewPage
	page = max(0, min(page, pages-1))
	rows, err := im.store.ListImportGroupTransactions(ctx, sqlcgen.ListImportGroupTransactionsParams{
		ImportID: &id, Kind: string(kind), CategoryID: catPtr(categoryID),
		RowLimit: ImportReviewPage, RowOffset: int32(page * ImportReviewPage), //nolint:gosec // páginas pequenas
	})
	if err != nil {
		return ImportGroup{}, nil, fmt.Errorf("app: linhas da importação: %w", err)
	}
	lines := make([]ImportLine, len(rows))
	for i, r := range rows {
		lines[i] = ImportLine{ID: r.ID, Kind: Kind(r.Kind), AmountCents: r.AmountCents, Description: r.Description,
			Day: dayStart(r.OccurredAt, im.loc)}
	}
	return g, lines, nil
}

// LineKind devolve o tipo de um lançamento da importação (para escolher a categoria).
func (im *Importer) LineKind(ctx context.Context, id, txID int64) (Kind, string, error) {
	t, err := im.store.GetImportTransaction(ctx, sqlcgen.GetImportTransactionParams{ID: txID, ImportID: &id})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	if err != nil {
		return "", "", fmt.Errorf("app: lançamento da importação: %w", err)
	}
	if t.Status != StatusPending {
		return "", "", ErrImportNotPending
	}
	return Kind(t.Kind), t.Description, nil
}

// SetLineCategory troca a categoria de uma linha da importação pendente e aprende a regra.
func (im *Importer) SetLineCategory(ctx context.Context, id, txID, categoryID int64) (TxView, error) {
	if _, _, err := im.LineKind(ctx, id, txID); err != nil {
		return TxView{}, err
	}
	return im.ledger.SetCategory(ctx, txID, categoryID)
}

// MoveCategory move todas as linhas de uma categoria da importação pendente para outra e aprende
// a regra de cada descrição. Devolve quantas linhas mudaram.
func (im *Importer) MoveCategory(ctx context.Context, id int64, kind Kind, from, to int64) (int64, error) {
	if err := im.pendingImport(ctx, id); err != nil {
		return 0, err
	}
	cats, err := im.ledger.store.ListActiveCategories(ctx, string(kind))
	if err != nil {
		return 0, fmt.Errorf("app: categorias: %w", err)
	}
	if !slices.ContainsFunc(cats, func(c sqlcgen.Category) bool { return c.ID == to }) {
		return 0, ErrWrongCategory
	}
	if from == to {
		return 0, nil
	}
	return im.store.MoveImportCategory(ctx, sqlcgen.MoveImportCategoryParams{
		ImportID: &id, Kind: string(kind), FromCategoryID: catPtr(from), ToCategoryID: &to,
	}, func(desc string) *sqlcgen.UpsertCategoryRuleParams {
		p := RulePattern(desc)
		if p == "" {
			return nil
		}
		return &sqlcgen.UpsertCategoryRuleParams{Kind: string(kind), Pattern: p, CategoryID: to}
	})
}

// IncludeDuplicate põe de volta na importação pendente a linha n (começa em 0) da lista de
// repetidos. Só as parecidas com um lançamento podem voltar; a mesma linha de uma importação
// anterior, não.
func (im *Importer) IncludeDuplicate(ctx context.Context, id int64, n int) (ImportDuplicate, error) {
	im.mu.Lock()
	list := im.dups[id]
	if n < 0 || n >= len(list) || !list[n].Similar || list[n].Included {
		im.mu.Unlock()
		return ImportDuplicate{}, ErrDuplicateGone
	}
	d := list[n]
	list[n].Included = true // reserva: dois toques não incluem duas vezes
	im.mu.Unlock()

	r := d.row
	h := r.hash
	_, ok, err := im.store.IncludeImportLine(ctx, sqlcgen.CreateImportedTransactionParams{
		Kind: string(r.kind), AmountCents: r.cents, Description: r.desc, OccurredAt: r.day.Add(12 * time.Hour).UTC(),
		AccountID: r.accountID, CategoryID: r.categoryID, ImportID: &id, ImportLineHash: &h,
	}, pgtype.Date{Time: dateOnly(r.day), Valid: true})
	if err == nil && !ok {
		err = ErrImportNotPending
	}
	if err != nil {
		im.mu.Lock()
		if l := im.dups[id]; n < len(l) {
			l[n].Included = false
		}
		im.mu.Unlock()
		return ImportDuplicate{}, err
	}
	d.Included = true
	return d, nil
}
