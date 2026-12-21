// Package config carrega e valida a configuração do app a partir de variáveis de ambiente.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
)

// Ambientes suportados.
const (
	EnvDevelopment = "development"
	EnvProduction  = "production"
)

// Config é a configuração completa do app.
type Config struct {
	AppEnv   string `env:"APP_ENV" envDefault:"development"`
	LogLevel string `env:"LOG_LEVEL" envDefault:"info"`
	HTTPAddr string `env:"HTTP_ADDR" envDefault:":8080"`
	Timezone string `env:"APP_TIMEZONE" envDefault:"America/Sao_Paulo"`

	// DatabaseURL é a URL do PostgreSQL (postgres://usuario:senha@host:5432/banco?sslmode=disable).
	DatabaseURL string `env:"DATABASE_URL,required,notEmpty"`
	// DBMaxConns limita o pool de conexões; 0 usa o padrão do pgx.
	DBMaxConns int32 `env:"DB_MAX_CONNS" envDefault:"5"`
	// MigrateOnStart aplica as migrations pendentes ao subir o app.
	MigrateOnStart bool `env:"MIGRATE_ON_START" envDefault:"true"`

	// ShutdownTimeout é o tempo máximo para encerrar o app de forma limpa.
	ShutdownTimeout time.Duration `env:"SHUTDOWN_TIMEOUT" envDefault:"10s"`

	// Location é derivado de Timezone em Load.
	Location *time.Location `env:"-"`
}

// Load lê as variáveis de ambiente do processo.
func Load() (Config, error) {
	return LoadFrom(nil)
}

// LoadFrom lê a configuração de um mapa (usado em testes). nil = ambiente do processo.
func LoadFrom(environ map[string]string) (Config, error) {
	var cfg Config
	opts := env.Options{}
	if environ != nil {
		opts.Environment = environ
	}
	if err := env.ParseWithOptions(&cfg, opts); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c *Config) validate() error {
	var errs []error

	switch c.AppEnv {
	case EnvDevelopment, EnvProduction:
	default:
		errs = append(errs, fmt.Errorf("APP_ENV inválido %q (use %s ou %s)", c.AppEnv, EnvDevelopment, EnvProduction))
	}

	if _, err := c.SlogLevel(); err != nil {
		errs = append(errs, err)
	}

	loc, err := time.LoadLocation(c.Timezone)
	if err != nil {
		errs = append(errs, fmt.Errorf("APP_TIMEZONE inválido %q: %w", c.Timezone, err))
	}
	c.Location = loc

	if c.DBMaxConns < 0 {
		errs = append(errs, errors.New("DB_MAX_CONNS não pode ser negativo"))
	}

	if c.ShutdownTimeout <= 0 {
		errs = append(errs, errors.New("SHUTDOWN_TIMEOUT deve ser maior que zero"))
	}

	if len(errs) > 0 {
		return fmt.Errorf("config inválida: %w", errors.Join(errs...))
	}
	return nil
}

// SlogLevel converte LOG_LEVEL para slog.Level.
func (c Config) SlogLevel() (slog.Level, error) {
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(strings.ToUpper(c.LogLevel))); err != nil {
		return 0, fmt.Errorf("LOG_LEVEL inválido %q (use debug, info, warn ou error)", c.LogLevel)
	}
	return lvl, nil
}

// IsProduction indica se o app roda em produção.
func (c Config) IsProduction() bool { return c.AppEnv == EnvProduction }
