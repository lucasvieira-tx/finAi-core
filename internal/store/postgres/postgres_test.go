package postgres_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/pgtest"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// newStore abre um banco novo com todas as migrations aplicadas.
func newStore(t *testing.T) *postgres.Store {
	t.Helper()
	ctx := t.Context()
	s, err := postgres.Open(ctx, pgtest.New(t), 4)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx, postgres.MigrateUp, quiet); err != nil {
		t.Fatalf("Migrate up: %v", err)
	}
	return s
}

func ptr[T any](v T) *T { return &v }

func TestMigrationsAreIdempotentAndReversible(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()

	if err := s.Migrate(ctx, postgres.MigrateUp, quiet); err != nil {
		t.Fatalf("segundo up: %v", err)
	}
	if err := s.Migrate(ctx, postgres.MigrateStatus, quiet); err != nil {
		t.Fatalf("status: %v", err)
	}
	// desfaz tudo e reaplica
	for range 2 {
		if err := s.Migrate(ctx, postgres.MigrateDown, quiet); err != nil {
			t.Fatalf("down: %v", err)
		}
	}
	if err := s.Migrate(ctx, postgres.MigrateUp, quiet); err != nil {
		t.Fatalf("up após down: %v", err)
	}
	if err := s.Migrate(ctx, "sideways", quiet); err == nil {
		t.Error("comando inválido deveria falhar")
	}
}

func TestSeed(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()

	acc, err := s.GetDefaultAccount(ctx)
	if err != nil {
		t.Fatalf("GetDefaultAccount: %v", err)
	}
	if acc.Name != "Carteira" || acc.Type != "wallet" {
		t.Errorf("conta padrão inesperada: %+v", acc)
	}

	expense, err := s.ListActiveCategories(ctx, "expense")
	if err != nil {
		t.Fatalf("ListActiveCategories: %v", err)
	}
	byName := map[string]sqlcgen.Category{}
	for _, c := range expense {
		byName[c.Name] = c
	}
	alim, delivery := byName["Alimentação"], byName["Delivery"]
	if alim.ID == 0 || delivery.ParentID == nil || *delivery.ParentID != alim.ID {
		t.Errorf("Delivery deveria ser subcategoria de Alimentação: %+v / %+v", alim, delivery)
	}
	if expense[0].ParentID != nil {
		t.Error("raízes deveriam vir antes das subcategorias")
	}

	income, err := s.ListActiveCategories(ctx, "income")
	if err != nil || len(income) != 4 {
		t.Errorf("esperava 4 categorias de receita, veio %d (%v)", len(income), err)
	}
}

func TestCreateAndGetTransaction(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	acc, _ := s.GetDefaultAccount(ctx)
	cats, _ := s.ListActiveCategories(ctx, "expense")

	when := time.Date(2026, 12, 20, 12, 30, 0, 0, time.UTC)
	created, err := s.CreateTransaction(ctx, sqlcgen.CreateTransactionParams{
		Kind: "expense", AmountCents: 4590, Description: "ifood", OccurredAt: when,
		AccountID: acc.ID, CategoryID: &cats[0].ID, Status: "pending", Source: "command",
	})
	if err != nil {
		t.Fatalf("CreateTransaction: %v", err)
	}
	got, err := s.GetTransaction(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetTransaction: %v", err)
	}
	if got.AmountCents != 4590 || !got.OccurredAt.Equal(when) || got.Status != "pending" || *got.CategoryID != cats[0].ID {
		t.Errorf("transação lida difere da criada: %+v", got)
	}
}

func TestTransactionConstraints(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	acc, _ := s.GetDefaultAccount(ctx)
	base := sqlcgen.CreateTransactionParams{
		Kind: "expense", AmountCents: 100, OccurredAt: time.Now(),
		AccountID: acc.ID, Status: "confirmed", Source: "command",
	}

	cases := map[string]func(p *sqlcgen.CreateTransactionParams){
		"valor zero":                   func(p *sqlcgen.CreateTransactionParams) { p.AmountCents = 0 },
		"valor negativo":               func(p *sqlcgen.CreateTransactionParams) { p.AmountCents = -10 },
		"tipo inválido":                func(p *sqlcgen.CreateTransactionParams) { p.Kind = "loan" },
		"transferência sem destino":    func(p *sqlcgen.CreateTransactionParams) { p.Kind = "transfer" },
		"transferência p/ mesma conta": func(p *sqlcgen.CreateTransactionParams) { p.Kind = "transfer"; p.TransferAccountID = ptr(acc.ID) },
		"despesa com conta destino":    func(p *sqlcgen.CreateTransactionParams) { p.TransferAccountID = ptr(acc.ID) },
		"conta inexistente":            func(p *sqlcgen.CreateTransactionParams) { p.AccountID = 999999 },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			p := base
			mutate(&p)
			_, err := s.CreateTransaction(ctx, p)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) {
				t.Fatalf("esperava erro de constraint do Postgres, veio %v", err)
			}
		})
	}
}

func TestMarkUpdateProcessedIsIdempotent(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	for i, want := range []int64{1, 0, 0} {
		n, err := s.MarkUpdateProcessed(ctx, 42)
		if err != nil || n != want {
			t.Errorf("chamada %d: n=%d err=%v, quer n=%d", i+1, n, err, want)
		}
	}
}

func TestAICallsUsage(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	monthStart := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	errKind := "timeout"
	for _, p := range []sqlcgen.RecordAICallParams{
		{Purpose: "extract", Model: "m", InputTokens: 1000, OutputTokens: 200, CostMicroUsd: 270, LatencyMs: 900, Success: true},
		{Purpose: "extract", Model: "m", CostMicroUsd: 0, LatencyMs: 15000, Success: false, ErrorKind: &errKind},
	} {
		if err := s.RecordAICall(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	u, err := s.AIUsageSince(ctx, monthStart)
	if err != nil || u.Calls != 2 || u.CostMicroUsd != 270 {
		t.Fatalf("uso = %+v, err=%v", u, err)
	}
	u, err = s.AIUsageSince(ctx, time.Now().Add(time.Hour))
	if err != nil || u.Calls != 0 || u.CostMicroUsd != 0 {
		t.Fatalf("uso futuro = %+v, err=%v", u, err)
	}
}

func TestHealthCheck(t *testing.T) {
	s := newStore(t)
	if s.Name() != "database" {
		t.Errorf("Name = %q", s.Name())
	}
	if err := s.Check(t.Context()); err != nil {
		t.Errorf("Check: %v", err)
	}
	s.Close()
	if err := s.Check(context.Background()); err == nil {
		t.Error("Check com pool fechado deveria falhar")
	}
}

func TestOpenInvalidURLDoesNotLeakSecret(t *testing.T) {
	_, err := postgres.Open(t.Context(), "postgres://u:supersecret@%zz", 0)
	if err == nil {
		t.Fatal("esperava erro")
	}
	if got := err.Error(); strings.Contains(got, "supersecret") {
		t.Errorf("erro vazou a senha: %s", got)
	}
}

func TestClaimJobRunOncePerPeriod(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	for i, tc := range []struct {
		job, period string
		want        int64
	}{{"weekly", "2026-W51", 1}, {"weekly", "2026-W51", 0}, {"weekly", "2026-W52", 1}, {"monthly", "2026-W51", 1}} {
		n, err := s.ClaimJobRun(ctx, sqlcgen.ClaimJobRunParams{Job: tc.job, Period: tc.period})
		if err != nil || n != tc.want {
			t.Errorf("chamada %d: n=%d err=%v, quer %d", i+1, n, err, tc.want)
		}
	}
	if _, err := s.ClaimJobRun(ctx, sqlcgen.ClaimJobRunParams{Job: "", Period: "x"}); err == nil {
		t.Error("job vazio deveria falhar")
	}

	runs, err := s.LastJobRuns(ctx)
	if err != nil || len(runs) != 2 || runs[0].Job != "monthly" || runs[1].Job != "weekly" || runs[1].RanAt.IsZero() {
		t.Errorf("LastJobRuns = %+v, %v", runs, err)
	}
	if size, err := s.DatabaseSize(ctx); err != nil || size <= 0 {
		t.Errorf("DatabaseSize = %d, %v", size, err)
	}
}

func TestRunRecurrenceOnce(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	acc, err := s.GetDefaultAccount(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cats, err := s.ListActiveCategories(ctx, "expense")
	if err != nil || len(cats) == 0 {
		t.Fatal(err)
	}
	date := func(y int, m time.Month, d int) pgtype.Date {
		return pgtype.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Valid: true}
	}
	id, err := s.CreateRecurrence(ctx, sqlcgen.CreateRecurrenceParams{Kind: "expense", AmountCents: 100, Description: "x",
		CategoryID: cats[0].ID, AccountID: acc.ID, Frequency: "monthly", Day: 5, NextOn: date(2026, 12, 5)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateRecurrence(ctx, sqlcgen.CreateRecurrenceParams{Kind: "expense", AmountCents: 100, Description: "x",
		CategoryID: cats[0].ID, AccountID: acc.ID, Frequency: "monthly", Day: 5, Month: new(int16), NextOn: date(2026, 12, 5)}); err == nil {
		t.Error("mensal com mês deveria falhar na CHECK")
	}
	row := sqlcgen.CreateRecurringTransactionParams{Kind: "expense", AmountCents: 100, Description: "x",
		OccurredAt: time.Date(2026, 12, 5, 15, 0, 0, 0, time.UTC), AccountID: acc.ID, CategoryID: &cats[0].ID, RecurrenceID: &id}
	ids, ok, err := s.RunRecurrence(ctx, id, date(2026, 12, 5), date(2027, 1, 5), []sqlcgen.CreateRecurringTransactionParams{row})
	if err != nil || !ok || len(ids) != 1 {
		t.Fatalf("primeira: %v %v %v", ids, ok, err)
	}
	// a mesma data de partida de novo (outra verificação): nada
	ids, ok, err = s.RunRecurrence(ctx, id, date(2026, 12, 5), date(2027, 1, 5), []sqlcgen.CreateRecurringTransactionParams{row})
	if err != nil || ok || len(ids) != 0 {
		t.Errorf("segunda: %v %v %v", ids, ok, err)
	}
	// falha ao criar o lançamento desfaz o avanço
	bad := row
	bad.AmountCents = -1
	if _, _, err := s.RunRecurrence(ctx, id, date(2027, 1, 5), date(2027, 2, 5), []sqlcgen.CreateRecurringTransactionParams{bad}); err == nil {
		t.Fatal("valor negativo deveria falhar")
	}
	rows, err := s.ListRecurrences(ctx, sqlcgen.ListRecurrencesParams{ID: &id})
	if err != nil || len(rows) != 1 || !rows[0].NextOn.Time.Equal(date(2027, 1, 5).Time) {
		t.Errorf("next_on depois da falha: %+v %v", rows, err)
	}
}
