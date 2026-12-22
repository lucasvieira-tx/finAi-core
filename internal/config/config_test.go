package config

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/scheduler"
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
	if !cfg.SchedulerEnabled {
		t.Error("agendador deveria vir ligado")
	}
	if cfg.RecurringAt.String() != "08:00" {
		t.Errorf("RecurringAt = %s, quer 08:00", cfg.RecurringAt)
	}
	if !cfg.WeeklySummaryEnabled || cfg.WeeklySummaryAt.String() != "20:00" || !cfg.MonthlySummaryEnabled || cfg.MonthlySummaryAt.String() != "09:00" {
		t.Errorf("resumos: %+v", cfg)
	}
	if cfg.RateLimitMessages != 30 || cfg.RateLimitAI != 20 {
		t.Errorf("limites: %d %d", cfg.RateLimitMessages, cfg.RateLimitAI)
	}
	if !cfg.ErrorAlertsEnabled || cfg.HeartbeatURL != "" {
		t.Errorf("observabilidade: alerts=%v heartbeat=%q", cfg.ErrorAlertsEnabled, cfg.HeartbeatURL)
	}
	if cfg.BackupStatusFile != "/backups/status.json" || cfg.BackupMaxAge != 26*time.Hour {
		t.Errorf("backup: %q %s", cfg.BackupStatusFile, cfg.BackupMaxAge)
	}
	if cfg.DashboardEnabled || cfg.DashboardToken != "" || cfg.DashboardURL != "http://127.0.0.1:8080" {
		t.Errorf("painel: %v %q %q", cfg.DashboardEnabled, cfg.DashboardToken, cfg.DashboardURL)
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
		"RECURRING_AT":     "7:30",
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
	if cfg.RecurringAt != (scheduler.Clock{Hour: 7, Minute: 30}) {
		t.Errorf("RecurringAt = %s", cfg.RecurringAt)
	}
	if _, err := LoadFrom(base(map[string]string{"DATABASE_URL": testDB, "BACKUP_MAX_AGE": "10m"})); err == nil {
		t.Error("BACKUP_MAX_AGE curto deveria falhar")
	}
	if _, err := LoadFrom(base(map[string]string{"DATABASE_URL": testDB, "RATE_LIMIT_AI": "-1"})); err == nil {
		t.Error("RATE_LIMIT_AI negativo deveria falhar")
	}
	for _, u := range []string{"hc-ping.com/abc", "ftp://x/abc", "https://"} {
		_, err := LoadFrom(base(map[string]string{"DATABASE_URL": testDB, "HEARTBEAT_URL": u}))
		if err == nil {
			t.Errorf("HEARTBEAT_URL %q deveria falhar", u)
		} else if strings.Contains(err.Error(), "abc") {
			t.Errorf("o erro não pode repetir a URL: %v", err)
		}
	}
	if cfg, err := LoadFrom(base(map[string]string{"DATABASE_URL": testDB, "HEARTBEAT_URL": "https://hc-ping.com/abc"})); err != nil || cfg.HeartbeatURL == "" {
		t.Errorf("HEARTBEAT_URL válida: %v", err)
	}
	for k, v := range map[string]string{"DASHBOARD_TOKEN": "curto", "DASHBOARD_URL": "127.0.0.1:8080/painel"} {
		if _, err := LoadFrom(base(map[string]string{"DATABASE_URL": testDB, k: v})); err == nil || !strings.Contains(err.Error(), k) {
			t.Errorf("%s=%q deveria falhar: %v", k, v, err)
		}
	}
	if cfg, err := LoadFrom(base(map[string]string{"DATABASE_URL": testDB, "DASHBOARD_ENABLED": "true",
		"DASHBOARD_TOKEN": strings.Repeat("a", 32), "DASHBOARD_URL": "http://localhost:9000/"})); err != nil || !cfg.DashboardEnabled {
		t.Errorf("painel válido: %v", err)
	}
	if _, err := LoadFrom(base(map[string]string{"DATABASE_URL": testDB, "RECURRING_AT": "25:00"})); err == nil {
		t.Error("RECURRING_AT inválido deveria falhar")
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

func TestAIDisabledWithoutKey(t *testing.T) {
	cfg, err := LoadFrom(base(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AIEnabled() || cfg.AIBudgetMicro != 5_000_000 || cfg.AITimeout != 15*time.Second {
		t.Errorf("sem chave a IA deve ficar desligada, com padrões: %+v", cfg)
	}
}

func TestAIEnabledRequiresModelAndPrices(t *testing.T) {
	_, err := LoadFrom(base(map[string]string{"OPENAI_API_KEY": "sk-x"}))
	if err == nil {
		t.Fatal("chave sem modelo/preços deveria falhar")
	}
	for _, want := range []string{"OPENAI_MODEL", "OPENAI_PRICE_INPUT_PER_1M", "OPENAI_PRICE_OUTPUT_PER_1M"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("erro não menciona %s: %v", want, err)
		}
	}
	if strings.Contains(err.Error(), "sk-x") {
		t.Errorf("erro vazou a chave: %v", err)
	}

	cfg, err := LoadFrom(base(map[string]string{
		"OPENAI_API_KEY": "sk-x", "OPENAI_MODEL": "modelo-mini",
		"OPENAI_PRICE_INPUT_PER_1M": "0.15", "OPENAI_PRICE_OUTPUT_PER_1M": "0,60",
		"AI_MONTHLY_BUDGET_USD": "2.50",
	}))
	if err != nil {
		t.Fatalf("config válida: %v", err)
	}
	if !cfg.AIEnabled() || cfg.AIPriceInputMicro != 150_000 || cfg.AIPriceOutputMicro != 600_000 || cfg.AIBudgetMicro != 2_500_000 {
		t.Errorf("valores derivados: %+v", cfg)
	}

	off, _ := LoadFrom(base(map[string]string{"OPENAI_API_KEY": "sk-x", "AI_ENABLED": "false"}))
	if off.AIEnabled() {
		t.Error("AI_ENABLED=false deveria desligar mesmo com chave (e sem exigir modelo)")
	}
}

func TestAIInvalidBudgetAndTimeout(t *testing.T) {
	_, err := LoadFrom(base(map[string]string{"AI_MONTHLY_BUDGET_USD": "0", "AI_TIMEOUT": "500ms"}))
	if err == nil || !strings.Contains(err.Error(), "AI_MONTHLY_BUDGET_USD") || !strings.Contains(err.Error(), "AI_TIMEOUT") {
		t.Errorf("err = %v", err)
	}
}

func TestAITranscribe(t *testing.T) {
	ai := map[string]string{
		"OPENAI_API_KEY": "sk-x", "OPENAI_MODEL": "m", "OPENAI_PRICE_INPUT_PER_1M": "0.15", "OPENAI_PRICE_OUTPUT_PER_1M": "0.60",
	}
	with := func(extra map[string]string) map[string]string {
		m := base(ai)
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	cfg, err := LoadFrom(with(nil))
	if err != nil || cfg.OpenAITranscribeModel != "" {
		t.Fatalf("sem áudio: %v %+v", err, cfg)
	}
	if _, err := LoadFrom(with(map[string]string{"OPENAI_TRANSCRIBE_MODEL": "t"})); err == nil || !strings.Contains(err.Error(), "OPENAI_PRICE_TRANSCRIBE_PER_MIN") {
		t.Errorf("modelo sem preço: %v", err)
	}
	cfg, err = LoadFrom(with(map[string]string{"OPENAI_TRANSCRIBE_MODEL": " t ", "OPENAI_PRICE_TRANSCRIBE_PER_MIN": "0,006"}))
	if err != nil || cfg.OpenAITranscribeModel != "t" || cfg.AITranscribeMicro != 6000 {
		t.Errorf("com áudio: %v %+v", err, cfg)
	}
}

func TestAIVision(t *testing.T) {
	m := base(map[string]string{
		"OPENAI_API_KEY": "sk-x", "OPENAI_MODEL": "m", "OPENAI_PRICE_INPUT_PER_1M": "0.15", "OPENAI_PRICE_OUTPUT_PER_1M": "0.60",
	})
	cfg, err := LoadFrom(m)
	if err != nil || !cfg.AIVisionEnabled || cfg.OpenAIVisionModel != "" {
		t.Fatalf("padrão: %v %+v", err, cfg)
	}
	m["OPENAI_VISION_MODEL"] = "v"
	m["OPENAI_VISION_PRICE_INPUT_PER_1M"] = "1"
	if _, err := LoadFrom(m); err == nil || !strings.Contains(err.Error(), "OPENAI_VISION_PRICE_OUTPUT_PER_1M") {
		t.Errorf("sem preço de saída: %v", err)
	}
	m["OPENAI_VISION_PRICE_OUTPUT_PER_1M"] = "2,5"
	m["AI_VISION_ENABLED"] = "false"
	cfg, err = LoadFrom(m)
	if err != nil || cfg.AIVisionEnabled || cfg.AIVisionInputMicro != 1_000_000 || cfg.AIVisionOutputMicro != 2_500_000 {
		t.Errorf("com visão: %v %+v", err, cfg)
	}
}
