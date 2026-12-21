package config

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

const testDB = "postgres://u:p@localhost:5432/finai"

// base devolve o mínimo obrigatório, mais os extras.
func base(extra map[string]string) map[string]string {
	m := map[string]string{
		"DATABASE_URL":             testDB,
		"TELEGRAM_BOT_TOKEN":       "123:abc",
		"TELEGRAM_ALLOWED_USER_ID": "42",
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := LoadFrom(base(nil))
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.AppEnv != EnvDevelopment || cfg.HTTPAddr != ":8080" || cfg.ShutdownTimeout != 10*time.Second {
		t.Errorf("defaults inesperados: %+v", cfg)
	}
	if cfg.DatabaseURL != testDB || cfg.DBMaxConns != 5 || !cfg.MigrateOnStart {
		t.Errorf("defaults de banco inesperados: %+v", cfg)
	}
	if cfg.TelegramBotToken != "123:abc" || cfg.TelegramAllowedUserID != 42 || cfg.TelegramMode != "polling" || cfg.TelegramPollTimeout != 50*time.Second {
		t.Errorf("defaults do Telegram inesperados: %+v", cfg)
	}
	if cfg.Location == nil || cfg.Location.String() != "America/Sao_Paulo" {
		t.Errorf("Location = %v, quer America/Sao_Paulo", cfg.Location)
	}
	if lvl, _ := cfg.SlogLevel(); lvl != slog.LevelInfo {
		t.Errorf("SlogLevel = %v, quer info", lvl)
	}
}

func TestLoadOverrides(t *testing.T) {
	cfg, err := LoadFrom(base(map[string]string{
		"APP_ENV":          "production",
		"LOG_LEVEL":        "debug",
		"HTTP_ADDR":        ":9000",
		"APP_TIMEZONE":     "UTC",
		"SHUTDOWN_TIMEOUT": "3s",
		"DATABASE_URL":     testDB,
		"DB_MAX_CONNS":     "10",
		"MIGRATE_ON_START": "false",
	}))
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.DBMaxConns != 10 || cfg.MigrateOnStart {
		t.Errorf("overrides de banco não aplicados: %+v", cfg)
	}
	if !cfg.IsProduction() || cfg.HTTPAddr != ":9000" || cfg.ShutdownTimeout != 3*time.Second || cfg.Location != time.UTC {
		t.Errorf("overrides não aplicados: %+v", cfg)
	}
}

func TestLoadInvalid(t *testing.T) {
	_, err := LoadFrom(base(map[string]string{
		"APP_ENV":                  "staging",
		"LOG_LEVEL":                "verbose",
		"APP_TIMEZONE":             "Marte/Base",
		"SHUTDOWN_TIMEOUT":         "0s",
		"DATABASE_URL":             testDB,
		"DB_MAX_CONNS":             "-1",
		"TELEGRAM_ALLOWED_USER_ID": "0",
		"TELEGRAM_MODE":            "webhook",
		"TELEGRAM_POLL_TIMEOUT":    "2s",
	}))
	if err == nil {
		t.Fatal("esperava erro")
	}
	for _, want := range []string{"APP_ENV", "LOG_LEVEL", "APP_TIMEZONE", "SHUTDOWN_TIMEOUT", "DB_MAX_CONNS", "TELEGRAM_ALLOWED_USER_ID", "TELEGRAM_MODE", "TELEGRAM_POLL_TIMEOUT"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("erro não menciona %s: %v", want, err)
		}
	}
}

func TestRequiredVars(t *testing.T) {
	for _, key := range []string{"DATABASE_URL", "TELEGRAM_BOT_TOKEN", "TELEGRAM_ALLOWED_USER_ID"} {
		for _, val := range []string{"<ausente>", ""} {
			env := base(nil)
			if val == "<ausente>" {
				delete(env, key)
			} else {
				env[key] = val
			}
			_, err := LoadFrom(env)
			if err == nil || !strings.Contains(err.Error(), key) {
				t.Errorf("%s=%s: esperava erro sobre %s, veio %v", key, val, key, err)
			}
		}
	}
}
