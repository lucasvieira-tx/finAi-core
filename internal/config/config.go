// Package config carrega e valida a configuração do app a partir de variáveis de ambiente.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
	"github.com/lucasvieira-tx/finAi-core/internal/scheduler"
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

	// TelegramBotToken é o token do @BotFather. Segredo: só no .env.
	TelegramBotToken string `env:"TELEGRAM_BOT_TOKEN,required,notEmpty"`
	// TelegramAllowedUserID é o único usuário atendido (o dono). Os demais são ignorados.
	TelegramAllowedUserID int64 `env:"TELEGRAM_ALLOWED_USER_ID,required"`
	// TelegramMode: "polling" (ADR 0006). "webhook" fica para o futuro.
	TelegramMode        string        `env:"TELEGRAM_MODE" envDefault:"polling"`
	TelegramPollTimeout time.Duration `env:"TELEGRAM_POLL_TIMEOUT" envDefault:"50s"`

	// IA (ADR 0008). Liga só com OPENAI_API_KEY preenchida; AI_ENABLED=false força desligar.
	AIEnabledFlag     bool          `env:"AI_ENABLED" envDefault:"true"`
	OpenAIAPIKey      string        `env:"OPENAI_API_KEY"`
	OpenAIModel       string        `env:"OPENAI_MODEL"`
	OpenAIPriceInput  string        `env:"OPENAI_PRICE_INPUT_PER_1M"`  // US$ por 1M tokens de entrada
	OpenAIPriceOutput string        `env:"OPENAI_PRICE_OUTPUT_PER_1M"` // US$ por 1M tokens de saída
	OpenAIBaseURL     string        `env:"OPENAI_BASE_URL"`            // opcional (proxy/compatível)
	AIMonthlyBudget   string        `env:"AI_MONTHLY_BUDGET_USD" envDefault:"5"`
	AITimeout         time.Duration `env:"AI_TIMEOUT" envDefault:"15s"`
	// Áudio (ADR 0011): sem o modelo, o bot não transcreve. O preço é obrigatório com o modelo.
	OpenAITranscribeModel string `env:"OPENAI_TRANSCRIBE_MODEL"`
	OpenAIPriceTranscribe string `env:"OPENAI_PRICE_TRANSCRIBE_PER_MIN"` // US$ por minuto de áudio
	// Foto (ADR 0011): sem OPENAI_VISION_MODEL usa OPENAI_MODEL e os mesmos preços.
	AIVisionEnabled         bool   `env:"AI_VISION_ENABLED" envDefault:"true"`
	OpenAIVisionModel       string `env:"OPENAI_VISION_MODEL"`
	OpenAIVisionPriceInput  string `env:"OPENAI_VISION_PRICE_INPUT_PER_1M"`
	OpenAIVisionPriceOutput string `env:"OPENAI_VISION_PRICE_OUTPUT_PER_1M"`
	// Importação de extratos em PDF (ADR 0017). Os nomes viram "[você]" antes da IA.
	ImportEnabled    bool     `env:"IMPORT_ENABLED" envDefault:"true"`
	ImportOwnerNames []string `env:"IMPORT_OWNER_NAMES"`
	ImportMaxLines   int      `env:"IMPORT_MAX_LINES" envDefault:"1000"`

	// Painel local (ADR 0018): só leitura, no servidor HTTP do app. DashboardToken vazio = um
	// novo a cada vez que o app sobe; DashboardURL é a base do link que o /painel manda.
	DashboardEnabled bool   `env:"DASHBOARD_ENABLED" envDefault:"false"`
	DashboardToken   string `env:"DASHBOARD_TOKEN"`
	DashboardURL     string `env:"DASHBOARD_URL" envDefault:"http://127.0.0.1:8080"`

	// Valores derivados em Load (micro-dólares).
	AIPriceInputMicro   int64 `env:"-"`
	AIPriceOutputMicro  int64 `env:"-"`
	AIBudgetMicro       int64 `env:"-"`
	AITranscribeMicro   int64 `env:"-"` // por minuto
	AIVisionInputMicro  int64 `env:"-"`
	AIVisionOutputMicro int64 `env:"-"`

	// SchedulerEnabled liga o agendador (ADR 0015): recorrências, resumos e limpezas.
	SchedulerEnabled bool `env:"SCHEDULER_ENABLED" envDefault:"true"`
	// RecurringAt é o horário (HH:MM, no fuso) em que as recorrências do dia viram pendentes.
	RecurringAt scheduler.Clock `env:"RECURRING_AT" envDefault:"08:00"`
	// Resumo semanal (domingo) e mensal (dia 1), com o horário de cada um (HH:MM, no fuso).
	WeeklySummaryEnabled  bool            `env:"WEEKLY_SUMMARY_ENABLED" envDefault:"true"`
	WeeklySummaryAt       scheduler.Clock `env:"WEEKLY_SUMMARY_AT" envDefault:"20:00"`
	MonthlySummaryEnabled bool            `env:"MONTHLY_SUMMARY_ENABLED" envDefault:"true"`
	MonthlySummaryAt      scheduler.Clock `env:"MONTHLY_SUMMARY_AT" envDefault:"09:00"`
	// Backup (ADR 0016): o status que o container finai-backup grava e a idade máxima aceita do
	// último dump. Sem a pasta do arquivo, a verificação diária não faz nada.
	BackupStatusFile string        `env:"BACKUP_STATUS_FILE" envDefault:"/backups/status.json"`
	BackupMaxAge     time.Duration `env:"BACKUP_MAX_AGE" envDefault:"26h"`

	// Observabilidade (ADR 0016 §2): aviso no Telegram para cada erro novo do log e batimento
	// externo opcional (GET a cada 5 min enquanto banco e Telegram respondem). A URL do
	// batimento costuma ter um código secreto: nunca é logada.
	ErrorAlertsEnabled bool   `env:"ERROR_ALERTS_ENABLED" envDefault:"true"`
	HeartbeatURL       string `env:"HEARTBEAT_URL"`

	// Limites por minuto (ADR 0016 §3), em memória; 0 = sem limite. Os jobs não contam.
	RateLimitMessages int `env:"RATE_LIMIT_MESSAGES" envDefault:"30"`
	RateLimitAI       int `env:"RATE_LIMIT_AI" envDefault:"20"`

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

	if c.TelegramAllowedUserID <= 0 {
		errs = append(errs, errors.New("TELEGRAM_ALLOWED_USER_ID deve ser o seu user_id do Telegram (número positivo)"))
	}
	if c.TelegramMode != "polling" {
		errs = append(errs, fmt.Errorf("TELEGRAM_MODE %q não suportado (por enquanto só \"polling\")", c.TelegramMode))
	}
	if c.TelegramPollTimeout < 5*time.Second || c.TelegramPollTimeout > 60*time.Second {
		errs = append(errs, errors.New("TELEGRAM_POLL_TIMEOUT deve estar entre 5s e 60s"))
	}

	errs = append(errs, c.validateAI()...)

	if c.BackupMaxAge < time.Hour {
		errs = append(errs, errors.New("BACKUP_MAX_AGE deve ser de pelo menos 1h (ex.: 26h)"))
	}
	if c.ImportMaxLines < 1 || c.ImportMaxLines > 5000 {
		errs = append(errs, errors.New("IMPORT_MAX_LINES deve ficar entre 1 e 5000"))
	}
	if c.DashboardToken != "" && len(c.DashboardToken) < 32 {
		errs = append(errs, errors.New("DASHBOARD_TOKEN deve ter pelo menos 32 caracteres (ou fique vazio para um novo a cada início)"))
	}
	if u, err := url.Parse(c.DashboardURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || (u.Path != "" && u.Path != "/") {
		errs = append(errs, fmt.Errorf("DASHBOARD_URL inválida %q: use só o endereço, ex.: http://127.0.0.1:8080", c.DashboardURL))
	}
	if c.RateLimitMessages < 0 || c.RateLimitAI < 0 {
		errs = append(errs, errors.New("RATE_LIMIT_MESSAGES e RATE_LIMIT_AI não podem ser negativos (0 = sem limite)"))
	}
	if c.HeartbeatURL != "" {
		// a mensagem não repete a URL (pode ter um código secreto)
		if u, err := url.Parse(c.HeartbeatURL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			errs = append(errs, errors.New("HEARTBEAT_URL inválida: use o endereço completo, ex.: https://hc-ping.com/<código>"))
		}
	}

	if c.ShutdownTimeout <= 0 {
		errs = append(errs, errors.New("SHUTDOWN_TIMEOUT deve ser maior que zero"))
	}

	if len(errs) > 0 {
		return fmt.Errorf("config inválida: %w", errors.Join(errs...))
	}
	return nil
}

// AIEnabled indica se a IA deve ser usada: chave presente e não desligada por AI_ENABLED.
func (c Config) AIEnabled() bool { return c.AIEnabledFlag && c.OpenAIAPIKey != "" }

func (c *Config) validateAI() []error {
	var errs []error
	budget, err := ai.ParseUSD(c.AIMonthlyBudget)
	if err != nil || budget <= 0 {
		errs = append(errs, fmt.Errorf("AI_MONTHLY_BUDGET_USD inválido %q (ex.: 5 ou 2.50)", c.AIMonthlyBudget))
	}
	c.AIBudgetMicro = budget
	if c.AITimeout < time.Second || c.AITimeout > 60*time.Second {
		errs = append(errs, errors.New("AI_TIMEOUT deve estar entre 1s e 60s"))
	}
	if !c.AIEnabled() {
		return errs
	}
	if strings.TrimSpace(c.OpenAIModel) == "" {
		errs = append(errs, errors.New("OPENAI_MODEL é obrigatório quando a IA está ligada (escolha um modelo pequeno no painel da OpenAI)"))
	}
	if c.AIPriceInputMicro, err = ai.ParseUSD(c.OpenAIPriceInput); err != nil {
		errs = append(errs, fmt.Errorf("OPENAI_PRICE_INPUT_PER_1M inválido %q (US$ por 1M tokens, ex.: 0.15)", c.OpenAIPriceInput))
	}
	if c.AIPriceOutputMicro, err = ai.ParseUSD(c.OpenAIPriceOutput); err != nil {
		errs = append(errs, fmt.Errorf("OPENAI_PRICE_OUTPUT_PER_1M inválido %q (US$ por 1M tokens, ex.: 0.60)", c.OpenAIPriceOutput))
	}
	c.OpenAITranscribeModel = strings.TrimSpace(c.OpenAITranscribeModel)
	if c.OpenAITranscribeModel != "" {
		if c.AITranscribeMicro, err = ai.ParseUSD(c.OpenAIPriceTranscribe); err != nil {
			errs = append(errs, fmt.Errorf("OPENAI_PRICE_TRANSCRIBE_PER_MIN inválido %q (US$ por minuto de áudio, ex.: 0.006)", c.OpenAIPriceTranscribe))
		}
	}
	c.OpenAIVisionModel = strings.TrimSpace(c.OpenAIVisionModel)
	if c.OpenAIVisionModel != "" {
		if c.AIVisionInputMicro, err = ai.ParseUSD(c.OpenAIVisionPriceInput); err != nil {
			errs = append(errs, fmt.Errorf("OPENAI_VISION_PRICE_INPUT_PER_1M inválido %q (US$ por 1M tokens, obrigatório com OPENAI_VISION_MODEL)", c.OpenAIVisionPriceInput))
		}
		if c.AIVisionOutputMicro, err = ai.ParseUSD(c.OpenAIVisionPriceOutput); err != nil {
			errs = append(errs, fmt.Errorf("OPENAI_VISION_PRICE_OUTPUT_PER_1M inválido %q (US$ por 1M tokens, obrigatório com OPENAI_VISION_MODEL)", c.OpenAIVisionPriceOutput))
		}
	}
	return errs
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
