package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// Níveis de alerta do orçamento (ADR 0015 §2).
const (
	BudgetWarn = 80
	BudgetOver = 100
	// MinPaceDay: a projeção do ritmo só aparece a partir deste dia do mês.
	MinPaceDay = 5
)

// ErrNoBudget: remover um orçamento que não existe.
var ErrNoBudget = errors.New("a categoria não tem orçamento")

// BudgetStore são as queries dos orçamentos.
type BudgetStore interface {
	UpsertBudget(ctx context.Context, arg sqlcgen.UpsertBudgetParams) (int64, error)
	DeleteBudget(ctx context.Context, categoryID int64) (int64, error)
	ListBudgets(ctx context.Context) ([]sqlcgen.ListBudgetsRow, error)
	ClaimBudgetAlert(ctx context.Context, arg sqlcgen.ClaimBudgetAlertParams) (int64, error)
}

// Budget é o limite mensal de uma categoria de despesa.
type Budget struct {
	ID         int64
	CategoryID int64
	ParentID   int64  // 0 se a categoria é raiz
	Category   string // "Alimentação" ou "Alimentação › Mercado"
	LimitCents int64
}

// BudgetStatus é um orçamento num mês.
type BudgetStatus struct {
	Budget
	Spent     Totals
	Pct       int64 // gasto/limite, arredondado
	PaceCents int64 // projeção do mês no ritmo atual (0 = não se aplica)
}

// Over é quanto passou do limite (0 se não passou).
func (s BudgetStatus) Over() int64 { return max(0, s.Spent.Cents-s.LimitCents) }

// Left é quanto falta para o limite (0 se passou).
func (s BudgetStatus) Left() int64 { return max(0, s.LimitCents-s.Spent.Cents) }

// BudgetAlert é um aviso de 80% ou 100% a enviar.
type BudgetAlert struct {
	BudgetStatus
	Level int
}

// SetBudget cria ou troca o limite mensal da categoria de despesa da #tag. cents = 0 remove
// (ErrNoBudget se não havia). Devolve o estado no mês atual.
func (l *Ledger) SetBudget(ctx context.Context, tag string, cents int64) (BudgetStatus, error) {
	id, _, err := l.resolveFilterTag(ctx, KindExpense, tag)
	if err != nil {
		return BudgetStatus{}, err
	}
	if cents == 0 {
		n, err := l.store.DeleteBudget(ctx, id)
		if err != nil {
			return BudgetStatus{}, fmt.Errorf("app: removendo orçamento: %w", err)
		}
		if n == 0 {
			return BudgetStatus{}, ErrNoBudget
		}
		info, err := l.Category(ctx, id)
		if err != nil {
			return BudgetStatus{}, err
		}
		return BudgetStatus{Budget: Budget{CategoryID: id, Category: categoryLabel(info.Name, info.Parent)}}, nil
	}
	if _, err := l.store.UpsertBudget(ctx, sqlcgen.UpsertBudgetParams{CategoryID: id, LimitCents: cents}); err != nil {
		return BudgetStatus{}, fmt.Errorf("app: gravando orçamento: %w", err)
	}
	all, err := l.Budgets(ctx, MonthPeriod(l.now(), l.now(), l.loc))
	if err != nil {
		return BudgetStatus{}, err
	}
	for _, s := range all {
		if s.CategoryID == id {
			return s, nil
		}
	}
	return BudgetStatus{}, ErrNotFound
}

func categoryLabel(name, parent string) string {
	if parent != "" {
		return parent + " › " + name
	}
	return name
}

func (l *Ledger) listBudgets(ctx context.Context) ([]Budget, error) {
	rows, err := l.store.ListBudgets(ctx)
	if err != nil {
		return nil, fmt.Errorf("app: orçamentos: %w", err)
	}
	out := make([]Budget, len(rows))
	for i, r := range rows {
		out[i] = Budget{ID: r.ID, CategoryID: r.CategoryID, Category: categoryLabel(r.CategoryName, deref(r.ParentName)), LimitCents: r.LimitCents}
		if r.ParentID != nil {
			out[i].ParentID = *r.ParentID
		}
	}
	return out, nil
}

// Budgets devolve os orçamentos no mês p (de ParseMonth), do mais apertado ao mais folgado.
// O gasto é o mesmo do /gastos: despesas confirmadas e já ocorridas, a raiz com as subcategorias.
func (l *Ledger) Budgets(ctx context.Context, p Period) ([]BudgetStatus, error) {
	bs, err := l.listBudgets(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]BudgetStatus, 0, len(bs))
	for _, b := range bs {
		s, err := l.budgetStatus(ctx, b, p)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Pct > out[j].Pct })
	return out, nil
}

func (l *Ledger) budgetStatus(ctx context.Context, b Budget, p Period) (BudgetStatus, error) {
	spent, err := l.Sum(ctx, Filter{Kind: KindExpense, CategoryID: b.CategoryID}, p)
	if err != nil {
		return BudgetStatus{}, err
	}
	s := BudgetStatus{Budget: b, Spent: spent, Pct: percentOf(spent.Cents, b.LimitCents)}
	now := l.now().In(l.loc)
	full := Period{From: p.From, To: p.From.AddDate(0, 1, 0)}
	if full.Contains(now) && now.Day() >= MinPaceDay {
		days := int64(daysBetween(full.From, full.To))
		s.PaceCents = spent.Cents * days / int64(now.Day())
	}
	return s, nil
}

func percentOf(part, total int64) int64 {
	if total <= 0 {
		return 0
	}
	return (part*200 + total) / (2 * total)
}

// BudgetAlerts verifica os orçamentos afetados por um lançamento que acabou de ser confirmado
// ou editado e devolve os alertas a enviar. Só despesas confirmadas do mês atual; cada nível
// sai uma vez por mês (budget_alerts). Passar de 80% e 100% de uma vez gera só o de 100%.
func (l *Ledger) BudgetAlerts(ctx context.Context, id int64) ([]BudgetAlert, error) {
	v, err := l.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	now := l.now()
	month := MonthPeriod(now, now, l.loc)
	if v.Kind != KindExpense || v.Pending() || v.CategoryID == 0 || !month.Contains(v.OccurredAt) {
		return nil, nil
	}
	cat, err := l.Category(ctx, v.CategoryID)
	if errors.Is(err, ErrNotFound) {
		return nil, nil // categoria arquivada
	}
	if err != nil {
		return nil, err
	}
	bs, err := l.listBudgets(ctx)
	if err != nil {
		return nil, err
	}
	var out []BudgetAlert
	for _, b := range bs {
		if b.CategoryID != cat.ID && (cat.ParentID == 0 || b.CategoryID != cat.ParentID) {
			continue
		}
		s, err := l.budgetStatus(ctx, b, month)
		if err != nil {
			return nil, err
		}
		level := 0
		switch {
		case s.Spent.Cents >= s.LimitCents:
			level = BudgetOver
		case s.Spent.Cents*100 >= s.LimitCents*BudgetWarn:
			level = BudgetWarn
		}
		if level == 0 {
			continue
		}
		claimed, err := l.claimAlert(ctx, b.ID, month.From, level)
		if err != nil {
			return nil, err
		}
		if level == BudgetOver {
			// o de 80% fica marcado como enviado: não chega atrasado depois do de 100%
			if _, err := l.claimAlert(ctx, b.ID, month.From, BudgetWarn); err != nil {
				return nil, err
			}
		}
		if claimed {
			out = append(out, BudgetAlert{BudgetStatus: s, Level: level})
		}
	}
	return out, nil
}

func (l *Ledger) claimAlert(ctx context.Context, budgetID int64, month time.Time, level int) (bool, error) {
	y, m, _ := month.In(l.loc).Date()
	n, err := l.store.ClaimBudgetAlert(ctx, sqlcgen.ClaimBudgetAlertParams{
		BudgetID: budgetID, Level: int16(level), //nolint:gosec // 80 ou 100
		Month: pgtype.Date{Time: time.Date(y, m, 1, 0, 0, 0, 0, time.UTC), Valid: true},
	})
	if err != nil {
		return false, fmt.Errorf("app: alerta de orçamento: %w", err)
	}
	return n > 0, nil
}
