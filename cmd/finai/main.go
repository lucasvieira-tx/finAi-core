// Comando finai: o assistente financeiro pessoal no Telegram.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/lucasvieira-tx/finAi-core/internal/config"
	"github.com/lucasvieira-tx/finAi-core/internal/httpserver"
	"github.com/lucasvieira-tx/finAi-core/internal/logger"
	"github.com/lucasvieira-tx/finAi-core/internal/version"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	level, _ := cfg.SlogLevel() // já validado em config.Load
	log := logger.New(os.Stdout, level).With("app", "finai", "version", version.Version)
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Info("iniciando", "env", cfg.AppEnv, "timezone", cfg.Timezone)

	srv := httpserver.New(cfg.HTTPAddr, version.Version, log)
	if err := srv.Run(ctx, cfg.ShutdownTimeout); err != nil {
		return fmt.Errorf("servidor HTTP: %w", err)
	}

	log.Info("encerrado")
	return nil
}
