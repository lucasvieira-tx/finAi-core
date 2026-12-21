// Package pgtest fornece bancos PostgreSQL reais e isolados para testes de integração.
//
// Origem do servidor, em ordem:
//  1. TEST_DATABASE_URL: um servidor existente (precisa permitir CREATE DATABASE);
//  2. testcontainers: sobe um postgres:17-alpine em Docker (um por pacote de teste).
//
// Cada chamada de New cria um banco novo e vazio, removido ao fim do teste.
// Sem Docker e sem TEST_DATABASE_URL o teste é pulado (t.Skip). Com -short, também.
package pgtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

// Image é a imagem usada pelo testcontainers (mesma major do docker-compose).
const Image = "postgres:17-alpine"

var (
	serverOnce sync.Once
	serverURL  string
	serverErr  error
	skipReason string
)

// New retorna a URL de um banco novo e vazio.
func New(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("teste de integração pulado com -short")
	}

	serverOnce.Do(startServer)
	if skipReason != "" {
		t.Skip(skipReason)
	}
	if serverErr != nil {
		t.Fatalf("pgtest: subindo servidor: %v", serverErr)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	admin, err := pgx.Connect(ctx, serverURL)
	if err != nil {
		t.Fatalf("pgtest: conectando: %v", err)
	}
	defer func() { _ = admin.Close(ctx) }()

	name := "finai_test_" + randomSuffix()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("pgtest: criando banco: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		conn, err := pgx.Connect(ctx, serverURL)
		if err != nil {
			t.Logf("pgtest: limpeza: %v", err)
			return
		}
		defer func() { _ = conn.Close(ctx) }()
		if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Logf("pgtest: removendo banco %s: %v", name, err)
		}
	})

	u, err := url.Parse(serverURL)
	if err != nil {
		t.Fatalf("pgtest: URL inválida: %v", err)
	}
	u.Path = "/" + name
	return u.String()
}

func startServer() {
	if u := os.Getenv("TEST_DATABASE_URL"); u != "" {
		serverURL = u
		return
	}

	if !dockerAvailable() {
		skipReason = "sem Docker e sem TEST_DATABASE_URL: teste de integração pulado"
		return
	}

	ctx := context.Background()
	// O container vive até o processo de teste acabar; o Ryuk do testcontainers o remove.
	c, err := tcpostgres.Run(ctx, Image,
		tcpostgres.WithDatabase("postgres"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).WithStartupTimeout(60*time.Second),
		),
	)
	if err != nil {
		serverErr = err
		return
	}
	serverURL, serverErr = c.ConnectionString(ctx, "sslmode=disable")
}

func dockerAvailable() (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	p, err := testcontainers.NewDockerProvider()
	if err != nil {
		return false
	}
	defer func() { _ = p.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return p.Health(ctx) == nil
}

func randomSuffix() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
