package config

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	cfg, err := LoadFrom(map[string]string{})
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.AppEnv != EnvDevelopment || cfg.HTTPAddr != ":8080" || cfg.ShutdownTimeout != 10*time.Second {
		t.Errorf("defaults inesperados: %+v", cfg)
	}
	if cfg.Location == nil || cfg.Location.String() != "America/Sao_Paulo" {
		t.Errorf("Location = %v, quer America/Sao_Paulo", cfg.Location)
	}
	if lvl, _ := cfg.SlogLevel(); lvl != slog.LevelInfo {
		t.Errorf("SlogLevel = %v, quer info", lvl)
	}
}

func TestLoadOverrides(t *testing.T) {
	cfg, err := LoadFrom(map[string]string{
		"APP_ENV":          "production",
		"LOG_LEVEL":        "debug",
		"HTTP_ADDR":        ":9000",
		"APP_TIMEZONE":     "UTC",
		"SHUTDOWN_TIMEOUT": "3s",
	})
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if !cfg.IsProduction() || cfg.HTTPAddr != ":9000" || cfg.ShutdownTimeout != 3*time.Second || cfg.Location != time.UTC {
		t.Errorf("overrides não aplicados: %+v", cfg)
	}
}

func TestLoadInvalid(t *testing.T) {
	_, err := LoadFrom(map[string]string{
		"APP_ENV":          "staging",
		"LOG_LEVEL":        "verbose",
		"APP_TIMEZONE":     "Marte/Base",
		"SHUTDOWN_TIMEOUT": "0s",
	})
	if err == nil {
		t.Fatal("esperava erro")
	}
	for _, want := range []string{"APP_ENV", "LOG_LEVEL", "APP_TIMEZONE", "SHUTDOWN_TIMEOUT"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("erro não menciona %s: %v", want, err)
		}
	}
}
