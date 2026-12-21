package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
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
