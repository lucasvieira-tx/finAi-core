package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/domain/money"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// Erros da edição.
var (
	ErrEditPending  = errors.New("lançamento pendente: use o cartão de confirmação")
	ErrFutureDate   = errors.New("data no futuro")
	ErrDateRange    = errors.New("data fora do intervalo aceito")
	ErrEditTransfer = errors.New("transferência não tem categoria e não troca de conta aqui")
	ErrAmount       = errors.New("valor inválido")
	ErrAccountGone  = errors.New("conta arquivada ou inexistente")
)

// MinDate é a data mais antiga aceita na edição.
var MinDate = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

// Change é uma alteração de um lançamento confirmado. Só os campos preenchidos mudam.
type Change struct {
	AmountCents int64     // > 0
	Description *string   // "" apaga a descrição
	Date        time.Time // o dia (no fuso do Ledger); a hora do lançamento é mantida
	CategoryID  int64
	AccountID   int64
}

// Edit altera um lançamento confirmado. Com following, a alteração vale também para as parcelas
// seguintes do mesmo parcelamento (a data é deslocada pela mesma diferença); fora de um
// parcelamento, following não faz diferença. Devolve o lançamento atualizado.
func (l *Ledger) Edit(ctx context.Context, id int64, following bool, ch Change) (TxView, error) {
	v, err := l.Get(ctx, id)
	if err != nil {
		return TxView{}, err
	}
	if v.Pending() {
		return TxView{}, ErrEditPending
	}
	p := sqlcgen.EditConfirmedTransactionsParams{ID: id, Following: following && v.Installment()}

	if ch.AmountCents != 0 {
		if ch.AmountCents < 0 || ch.AmountCents > money.MaxCents {
			return TxView{}, ErrAmount
		}
		p.AmountCents = &ch.AmountCents
	}
	if ch.Description != nil {
		desc := strings.Join(strings.Fields(*ch.Description), " ")
		if len([]rune(desc)) > MaxDescriptionLen {
			return TxView{}, ErrDescTooLong
		}
		p.Description = &desc
	}
	if !ch.Date.IsZero() {
		shift, err := l.dateShift(v, ch.Date)
		if err != nil {
			return TxView{}, err
		}
		p.ShiftSeconds = &shift
	}
	if ch.CategoryID != 0 {
		if v.Kind == KindTransfer {
			return TxView{}, ErrEditTransfer
		}
		cats, err := l.store.ListActiveCategories(ctx, string(v.Kind))
		if err != nil {
			return TxView{}, fmt.Errorf("app: categorias: %w", err)
		}
		if !slices.ContainsFunc(cats, func(c sqlcgen.Category) bool { return c.ID == ch.CategoryID }) {
			return TxView{}, ErrWrongCategory
		}
		p.CategoryID = &ch.CategoryID
	}
	if ch.AccountID != 0 {
		if v.Kind == KindTransfer {
			return TxView{}, ErrEditTransfer
		}
		if _, err := l.Account(ctx, ch.AccountID); errors.Is(err, ErrNotFound) {
			return TxView{}, ErrAccountGone
		} else if err != nil {
			return TxView{}, err
		}
		p.AccountID = &ch.AccountID
	}

	n, err := l.store.EditConfirmedTransactions(ctx, p)
	if err != nil {
		return TxView{}, fmt.Errorf("app: editando lançamento: %w", err)
	}
	if n == 0 {
		return TxView{}, ErrNotFound // excluído enquanto isso
	}
	if p.CategoryID != nil {
		desc := v.Description
		if p.Description != nil {
			desc = *p.Description
		}
		// correção de categoria ensina, como no lançamento pendente
		if pattern := RulePattern(desc); pattern != "" {
			err := l.store.UpsertCategoryRule(ctx, sqlcgen.UpsertCategoryRuleParams{Kind: string(v.Kind), Pattern: pattern, CategoryID: ch.CategoryID})
			if err != nil {
				return TxView{}, fmt.Errorf("app: gravando regra: %w", err)
			}
		}
	}
	return l.Get(ctx, id)
}

// dateShift calcula quantos segundos mover o lançamento para o dia day, mantendo a hora.
// Lançamento avulso não vai para o futuro (sairia do extrato e do saldo até lá); parcela pode.
func (l *Ledger) dateShift(v TxView, day time.Time) (int64, error) {
	y, m, d := day.In(l.loc).Date()
	old := v.OccurredAt.In(l.loc)
	at := time.Date(y, m, d, old.Hour(), old.Minute(), old.Second(), old.Nanosecond(), l.loc)
	if at.Before(MinDate) || at.After(l.now().AddDate(5, 0, 0)) {
		return 0, ErrDateRange
	}
	if !v.Installment() {
		ty, tm, td := l.now().In(l.loc).Date()
		if time.Date(y, m, d, 0, 0, 0, 0, l.loc).After(time.Date(ty, tm, td, 0, 0, 0, 0, l.loc)) {
			return 0, ErrFutureDate
		}
		// hoje: sem passar da hora atual, para não sumir do extrato até lá
		if now := l.now(); at.After(now) {
			at = now
		}
	}
	return int64(at.Sub(v.OccurredAt).Truncate(time.Second) / time.Second), nil
}

// DeleteConfirmed exclui um lançamento confirmado; com following, também as parcelas seguintes.
func (l *Ledger) DeleteConfirmed(ctx context.Context, id int64, following bool) error {
	v, err := l.Get(ctx, id)
	if err != nil {
		return err
	}
	if v.Pending() {
		return ErrEditPending
	}
	n, err := l.store.SoftDeleteConfirmedTransactions(ctx, sqlcgen.SoftDeleteConfirmedTransactionsParams{ID: id, Following: following && v.Installment()})
	if err != nil {
		return fmt.Errorf("app: excluindo lançamento: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
