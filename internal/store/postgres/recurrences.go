package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// RunRecurrence avança a próxima data da recorrência (de from para next) e cria os lançamentos
// pendentes, tudo numa transação. ok = false se a recorrência já tinha avançado (outro processo
// ou outra verificação rodou antes) ou foi pausada/excluída: nada é criado.
func (s *Store) RunRecurrence(ctx context.Context, id int64, from, next pgtype.Date, rows []sqlcgen.CreateRecurringTransactionParams) (ids []int64, ok bool, err error) {
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := s.WithTx(tx)
		n, err := q.AdvanceRecurrence(ctx, sqlcgen.AdvanceRecurrenceParams{ID: id, FromOn: from, NextOn: next})
		if err != nil || n == 0 {
			return err
		}
		ok = true
		for _, r := range rows {
			txID, err := q.CreateRecurringTransaction(ctx, r)
			if err != nil {
				return err
			}
			ids = append(ids, txID)
		}
		return nil
	})
	if err != nil {
		return nil, false, fmt.Errorf("postgres: rodando recorrência: %w", err)
	}
	return ids, ok, nil
}
