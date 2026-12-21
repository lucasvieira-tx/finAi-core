package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

var errAccountMissing = errors.New("conta não encontrada")

// SetDefaultAccount troca a conta padrão numa transação: o índice único permite só uma padrão,
// e a troca não pode deixar o sistema sem nenhuma. n=0 se a conta não existe ou está arquivada.
func (s *Store) SetDefaultAccount(ctx context.Context, id int64) (int64, error) {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := s.WithTx(tx)
		if err := q.ClearDefaultAccount(ctx); err != nil {
			return err
		}
		n, err := q.MakeDefaultAccount(ctx, id)
		if err != nil {
			return err
		}
		if n == 0 {
			return errAccountMissing // desfaz a limpeza
		}
		return nil
	})
	if errors.Is(err, errAccountMissing) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("postgres: trocando conta padrão: %w", err)
	}
	return 1, nil
}

// CreateInstallments grava todas as parcelas de uma compra numa transação: ou todas, ou nenhuma.
func (s *Store) CreateInstallments(ctx context.Context, rows []sqlcgen.CreateInstallmentParams) ([]sqlcgen.Transaction, error) {
	out := make([]sqlcgen.Transaction, 0, len(rows))
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := s.WithTx(tx)
		for _, r := range rows {
			t, err := q.CreateInstallment(ctx, r)
			if err != nil {
				return err
			}
			out = append(out, t)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("postgres: gravando parcelas: %w", err)
	}
	return out, nil
}
