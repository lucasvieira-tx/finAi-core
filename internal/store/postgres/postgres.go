// Package postgres é a camada de acesso ao PostgreSQL: conexão (pgx), migrations (goose)
// e as queries tipadas geradas pelo sqlc (subpacote sqlcgen).
package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
	"github.com/lucasvieira-tx/finAi-core/migrations"
)

// Store agrupa o pool de conexões e as queries geradas.
type Store struct {
	Pool *pgxpool.Pool
	*sqlcgen.Queries
}

// Open conecta ao banco e verifica a conexão. maxConns <= 0 mantém o padrão do pgx.
func Open(ctx context.Context, databaseURL string, maxConns int32) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		// não inclui a URL no erro: ela contém a senha
		return nil, fmt.Errorf("postgres: DATABASE_URL inválida")
	}
	if maxConns > 0 {
		cfg.MaxConns = maxConns
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("postgres: criando pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres: conectando: %w", err)
	}

	return &Store{Pool: pool, Queries: sqlcgen.New(pool)}, nil
}

// Close fecha o pool.
func (s *Store) Close() { s.Pool.Close() }

// Name implementa httpserver.HealthChecker.
func (s *Store) Name() string { return "database" }

// Check implementa httpserver.HealthChecker.
func (s *Store) Check(ctx context.Context) error { return s.Pool.Ping(ctx) }

// MigrateCommand é uma ação de migration suportada.
type MigrateCommand string

// Comandos de migration.
const (
	MigrateUp     MigrateCommand = "up"
	MigrateDown   MigrateCommand = "down" // desfaz só a última migration
	MigrateStatus MigrateCommand = "status"
)

// Migrate executa um comando de migration com os arquivos embutidos em migrations.FS.
func (s *Store) Migrate(ctx context.Context, cmd MigrateCommand, log *slog.Logger) error {
	db := stdlib.OpenDBFromPool(s.Pool)
	defer func() { _ = db.Close() }()
	return migrate(ctx, db, cmd, log)
}

func migrate(ctx context.Context, db *sql.DB, cmd MigrateCommand, log *slog.Logger) error {
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		return fmt.Errorf("migrations: %w", err)
	}

	switch cmd {
	case MigrateUp:
		results, err := provider.Up(ctx)
		for _, r := range results {
			log.Info("migration aplicada", "migration", r.Source.Version, "file", r.Source.Path, "duration_ms", r.Duration.Milliseconds())
		}
		if err != nil {
			return fmt.Errorf("migrations up: %w", err)
		}
		if len(results) == 0 {
			log.Info("migrations em dia")
		}
	case MigrateDown:
		r, err := provider.Down(ctx)
		if err != nil {
			return fmt.Errorf("migrations down: %w", err)
		}
		log.Info("migration desfeita", "migration", r.Source.Version, "file", r.Source.Path)
	case MigrateStatus:
		statuses, err := provider.Status(ctx)
		if err != nil {
			return fmt.Errorf("migrations status: %w", err)
		}
		for _, st := range statuses {
			log.Info("migration", "migration", st.Source.Version, "file", st.Source.Path, "state", st.State, "applied_at", st.AppliedAt)
		}
	default:
		return fmt.Errorf("comando de migration desconhecido %q (use up, down ou status)", cmd)
	}
	return nil
}
