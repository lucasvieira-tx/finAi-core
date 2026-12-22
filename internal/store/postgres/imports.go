package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// CreateImportWithTransactions grava a importação e todos os lançamentos pendentes dela numa
// transação: ou tudo, ou nada (ADR 0017 §6).
func (s *Store) CreateImportWithTransactions(ctx context.Context, imp sqlcgen.CreateImportParams, rows []sqlcgen.CreateImportedTransactionParams) (sqlcgen.Import, error) {
	var out sqlcgen.Import
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := s.WithTx(tx)
		var err error
		if out, err = q.CreateImport(ctx, imp); err != nil {
			return err
		}
		for _, r := range rows {
			r.ImportID = &out.ID
			if _, err := q.CreateImportedTransaction(ctx, r); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return sqlcgen.Import{}, fmt.Errorf("postgres: gravando importação: %w", err)
	}
	return out, nil
}

// ConfirmImport confirma a importação pendente e todos os lançamentos dela. ok = false se ela não
// estava pendente.
func (s *Store) ConfirmImport(ctx context.Context, id int64) (n int64, ok bool, err error) {
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := s.WithTx(tx)
		m, err := q.MarkImportConfirmed(ctx, id)
		if err != nil || m == 0 {
			return err
		}
		ok = true
		n, err = q.ConfirmImportTransactions(ctx, &id)
		return err
	})
	if err != nil {
		return 0, false, fmt.Errorf("postgres: confirmando importação: %w", err)
	}
	return n, ok, nil
}

// CancelImport descarta a importação pendente e os lançamentos dela.
func (s *Store) CancelImport(ctx context.Context, id int64) (ok bool, err error) {
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := s.WithTx(tx)
		m, err := q.MarkImportCancelled(ctx, id)
		if err != nil || m == 0 {
			return err
		}
		ok = true
		_, err = q.CancelImportTransactions(ctx, &id)
		return err
	})
	if err != nil {
		return false, fmt.Errorf("postgres: cancelando importação: %w", err)
	}
	return ok, nil
}

// DeleteImport desfaz uma importação confirmada: exclui (logicamente) o lote inteiro.
func (s *Store) DeleteImport(ctx context.Context, id int64) (n int64, ok bool, err error) {
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := s.WithTx(tx)
		m, err := q.MarkImportDeleted(ctx, id)
		if err != nil || m == 0 {
			return err
		}
		ok = true
		n, err = q.DeleteImportTransactions(ctx, &id)
		return err
	})
	if err != nil {
		return 0, false, fmt.Errorf("postgres: desfazendo importação: %w", err)
	}
	return n, ok, nil
}
