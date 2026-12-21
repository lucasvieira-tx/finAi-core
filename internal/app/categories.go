package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// MaxCategoryNameLen limita o nome de uma categoria (em caracteres).
const MaxCategoryNameLen = 40

// Erros da gestão de categorias.
var (
	ErrCategoryName      = fmt.Errorf("o nome da categoria precisa ter letras ou números e até %d caracteres", MaxCategoryNameLen)
	ErrProtectedCategory = errors.New("a categoria Outros não pode ser renomeada nem arquivada")
	ErrNestedCategory    = errors.New("subcategorias só podem ficar em uma categoria principal")
)

// CategoryExistsError: já existe uma categoria ativa do mesmo tipo com a mesma #tag.
type CategoryExistsError struct{ Name string }

func (e *CategoryExistsError) Error() string { return "já existe a categoria " + e.Name }

// CategoryStore são as operações de banco da gestão de categorias.
type CategoryStore interface {
	GetCategory(ctx context.Context, id int64) (sqlcgen.Category, error)
	CreateCategory(ctx context.Context, arg sqlcgen.CreateCategoryParams) (sqlcgen.Category, error)
	RenameCategory(ctx context.Context, arg sqlcgen.RenameCategoryParams) (int64, error)
	ArchiveCategory(ctx context.Context, id int64) (int64, error)
}

// Category devolve uma categoria ativa. ErrNotFound se não existe ou foi arquivada.
func (l *Ledger) Category(ctx context.Context, id int64) (CategoryInfo, error) {
	c, err := l.activeCategory(ctx, id)
	if err != nil {
		return CategoryInfo{}, err
	}
	info := CategoryInfo{ID: c.ID, Name: c.Name, Tag: Tag(c.Name), Kind: Kind(c.Kind)}
	if c.ParentID != nil {
		p, err := l.store.GetCategory(ctx, *c.ParentID)
		if err != nil {
			return CategoryInfo{}, fmt.Errorf("app: categoria pai: %w", err)
		}
		info.ParentID, info.Parent = p.ID, p.Name
	}
	return info, nil
}

// CreateCategory cria uma categoria (parentID 0) ou subcategoria. O nome não pode repetir a
// #tag de outra categoria ativa do mesmo tipo, para as tags continuarem sem ambiguidade.
func (l *Ledger) CreateCategory(ctx context.Context, kind Kind, name string, parentID int64) (CategoryInfo, error) {
	name, err := cleanCategoryName(name)
	if err != nil {
		return CategoryInfo{}, err
	}
	var parent *int64
	if parentID != 0 {
		p, err := l.activeCategory(ctx, parentID)
		if err != nil {
			return CategoryInfo{}, err
		}
		if p.ParentID != nil {
			return CategoryInfo{}, ErrNestedCategory
		}
		kind = Kind(p.Kind)
		parent = &p.ID
	}
	if err := l.checkUniqueTag(ctx, kind, name, 0); err != nil {
		return CategoryInfo{}, err
	}
	c, err := l.store.CreateCategory(ctx, sqlcgen.CreateCategoryParams{Name: name, Kind: string(kind), ParentID: parent})
	if err != nil {
		return CategoryInfo{}, fmt.Errorf("app: criando categoria: %w", err)
	}
	return l.Category(ctx, c.ID)
}

// RenameCategory troca o nome de uma categoria ativa.
func (l *Ledger) RenameCategory(ctx context.Context, id int64, name string) (CategoryInfo, error) {
	name, err := cleanCategoryName(name)
	if err != nil {
		return CategoryInfo{}, err
	}
	c, err := l.activeCategory(ctx, id)
	if err != nil {
		return CategoryInfo{}, err
	}
	if isProtected(c) {
		return CategoryInfo{}, ErrProtectedCategory
	}
	if err := l.checkUniqueTag(ctx, Kind(c.Kind), name, c.ID); err != nil {
		return CategoryInfo{}, err
	}
	n, err := l.store.RenameCategory(ctx, sqlcgen.RenameCategoryParams{ID: id, Name: name})
	if err != nil {
		return CategoryInfo{}, fmt.Errorf("app: renomeando categoria: %w", err)
	}
	if n == 0 {
		return CategoryInfo{}, ErrNotFound
	}
	return l.Category(ctx, id)
}

// ArchiveCategory arquiva a categoria e as subcategorias; devolve quantas foram arquivadas.
// Arquivadas somem das sugestões, do seletor e da IA; os lançamentos antigos ficam com elas.
func (l *Ledger) ArchiveCategory(ctx context.Context, id int64) (int64, error) {
	c, err := l.activeCategory(ctx, id)
	if err != nil {
		return 0, err
	}
	if isProtected(c) {
		return 0, ErrProtectedCategory
	}
	n, err := l.store.ArchiveCategory(ctx, id)
	if err != nil {
		return 0, fmt.Errorf("app: arquivando categoria: %w", err)
	}
	return n, nil
}

func (l *Ledger) activeCategory(ctx context.Context, id int64) (sqlcgen.Category, error) {
	c, err := l.store.GetCategory(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && c.ArchivedAt != nil) {
		return sqlcgen.Category{}, ErrNotFound
	}
	if err != nil {
		return sqlcgen.Category{}, fmt.Errorf("app: lendo categoria: %w", err)
	}
	return c, nil
}

func (l *Ledger) checkUniqueTag(ctx context.Context, kind Kind, name string, except int64) error {
	cats, err := l.store.ListActiveCategories(ctx, string(kind))
	if err != nil {
		return fmt.Errorf("app: categorias: %w", err)
	}
	for _, c := range cats {
		if c.ID != except && Tag(c.Name) == Tag(name) {
			return &CategoryExistsError{Name: c.Name}
		}
	}
	return nil
}

// isProtected: a raiz "Outros" é o destino padrão dos lançamentos sem categoria.
func isProtected(c sqlcgen.Category) bool {
	return c.ParentID == nil && c.Name == DefaultCategoryName
}

func cleanCategoryName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	name = strings.TrimPrefix(name, "#")
	if Tag(name) == "" || len([]rune(name)) > MaxCategoryNameLen {
		return "", ErrCategoryName
	}
	return name, nil
}
