// Comando finai: o assistente financeiro pessoal no Telegram.
//
// Uso:
//
//	finai                     sobe o app (padrão; o mesmo que "finai serve")
//	finai migrate up|down|status
//	finai healthcheck         consulta o /healthz local (usado pelo HEALTHCHECK do Docker)
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
	"github.com/lucasvieira-tx/finAi-core/internal/app"
	"github.com/lucasvieira-tx/finAi-core/internal/config"
	"github.com/lucasvieira-tx/finAi-core/internal/dashboard"
	"github.com/lucasvieira-tx/finAi-core/internal/httpserver"
	"github.com/lucasvieira-tx/finAi-core/internal/logger"
	"github.com/lucasvieira-tx/finAi-core/internal/scheduler"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres"
	"github.com/lucasvieira-tx/finAi-core/internal/transport/telegram"
	"github.com/lucasvieira-tx/finAi-core/internal/version"
)

const usage = "uso: finai [serve | migrate up|down|status | healthcheck | version]"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
	}

	switch cmd {
	case "serve":
		return withApp(serve)
	case "migrate":
		if len(args) != 2 {
			return errors.New(usage)
		}
		return withApp(func(ctx context.Context, _ config.Config, log *slog.Logger, _ *logger.Alerter, store *postgres.Store) error {
			return store.Migrate(ctx, postgres.MigrateCommand(args[1]), log)
		})
	case "healthcheck":
		return healthcheck()
	case "version":
		fmt.Println(version.Version)
		return nil
	default:
		return errors.New(usage)
	}
}

// withApp carrega config, logger e banco, e chama fn com um contexto cancelado por SIGINT/SIGTERM.
// O logger passa pelo Alerter (ADR 0016 §2), que conta os erros e avisa o dono no serve.
func withApp(fn func(context.Context, config.Config, *slog.Logger, *logger.Alerter, *postgres.Store) error) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	level, _ := cfg.SlogLevel() // já validado em config.Load
	alerter := logger.NewAlerter(cfg.ErrorAlertsEnabled, nil)
	log := slog.New(alerter.Wrap(logger.NewHandler(os.Stdout, level))).With("app", "finai", "version", version.Version)
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	store, err := postgres.Open(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer store.Close()

	return fn(ctx, cfg, log, alerter, store)
}

func serve(ctx context.Context, cfg config.Config, log *slog.Logger, alerter *logger.Alerter, store *postgres.Store) error {
	started := time.Now()
	log.Info("iniciando", "env", cfg.AppEnv, "timezone", cfg.Timezone)

	if cfg.MigrateOnStart {
		if err := store.Migrate(ctx, postgres.MigrateUp, log); err != nil {
			return err
		}
	}

	dispatcher := telegram.NewDispatcher(cfg.TelegramAllowedUserID, store.Queries, log)
	dispatcher.SetInputs(store.Queries, nil)
	dispatcher.SetRateLimit(cfg.RateLimitMessages)
	aiClient := ai.New(ai.Config{
		Enabled:            cfg.AIEnabled(),
		APIKey:             cfg.OpenAIAPIKey,
		Model:              cfg.OpenAIModel,
		PriceInputPer1M:    cfg.AIPriceInputMicro,
		PriceOutputPer1M:   cfg.AIPriceOutputMicro,
		MonthlyBudgetMicro: cfg.AIBudgetMicro,
		Timeout:            cfg.AITimeout,
		BaseURL:            cfg.OpenAIBaseURL,
		Location:           cfg.Location,

		TranscribeModel:       cfg.OpenAITranscribeModel,
		PriceTranscribePerMin: cfg.AITranscribeMicro,

		VisionEnabled:          cfg.AIVisionEnabled,
		VisionModel:            cfg.OpenAIVisionModel,
		PriceVisionInputPer1M:  cfg.AIVisionInputMicro,
		PriceVisionOutputPer1M: cfg.AIVisionOutputMicro,

		RateLimitPerMinute: cfg.RateLimitAI,
	}, store.Queries, log)
	if cfg.AIEnabled() {
		log.Info("IA ligada", "model", cfg.OpenAIModel, "monthly_budget", ai.FormatUSD(cfg.AIBudgetMicro),
			"audio", aiClient.CanTranscribe(), "photo", aiClient.CanReadImages())
	} else {
		log.Info("IA desligada (sem OPENAI_API_KEY ou AI_ENABLED=false)")
	}

	ledger := app.NewLedger(store, nil)
	ledger.SetLocation(cfg.Location)
	telegram.RegisterLedger(dispatcher, ledger, cfg.Location, nil)
	freeText := app.NewFreeText(ledger, aiClient, cfg.Location, nil)
	freeText.SetTranscriber(aiClient)
	telegram.RegisterFreeText(dispatcher, ledger, freeText, cfg.Location, nil)
	telegram.RegisterReports(dispatcher, ledger, aiClient)
	telegram.RegisterExport(dispatcher, ledger)
	telegram.RegisterUsage(dispatcher, aiClient)
	if cfg.ImportEnabled {
		importer := app.NewImporter(ledger, store, aiClient, cfg.Location, app.ImporterOptions{
			OwnerNames: cfg.ImportOwnerNames, MaxLines: cfg.ImportMaxLines,
		})
		telegram.RegisterImports(dispatcher, importer, ledger, cfg.Location, telegram.ImportOptions{
			OwnerNamesSet: len(cfg.ImportOwnerNames) > 0, MaxLines: cfg.ImportMaxLines,
		})
	}

	// Painel local (ADR 0018): só leitura, no mesmo servidor HTTP.
	var panel *dashboard.Handler
	if cfg.DashboardEnabled {
		var err error
		opts := dashboard.Options{Token: cfg.DashboardToken, Log: log}
		if cfg.AIEnabled() {
			opts.AI = aiClient // "Gerar comentários" (ADR 0018 §5); sem IA, o botão não aparece
		}
		if panel, err = dashboard.New(ledger, opts); err != nil {
			return err
		}
		telegram.RegisterDashboard(dispatcher, telegram.DashboardOptions{
			URL: panel.URL(cfg.DashboardURL), FixedToken: cfg.DashboardToken != "",
			File: panel, Clock: ledger,
		})
		if openToNetwork(cfg.HTTPAddr) && !inContainer() {
			log.Warn("painel ligado com HTTP_ADDR aceitando a rede: use HTTP_ADDR=127.0.0.1:8080", "addr", cfg.HTTPAddr)
		}
		log.Info("painel ligado (/painel no bot)")
	}

	// Agendador (ADR 0015): sem jobs, com SCHEDULER_ENABLED=false.
	sched := scheduler.New(store.Queries, log, nil)
	status := telegram.Status{
		Version: version.Version, Started: started, DB: store,
		BackupFile: cfg.BackupStatusFile, BackupMaxAge: cfg.BackupMaxAge,
		Usage: aiClient, Errors24h: alerter.Errors24h, Location: cfg.Location,
	}
	checks := []httpserver.HealthChecker{store}
	if cfg.SchedulerEnabled {
		status.Scheduler = sched
		checks = append(checks, sched)
	}
	telegram.RegisterStatus(dispatcher, status)
	telegram.RegisterBasic(dispatcher, version.Version)

	tgBot, err := telegram.NewBot(ctx, telegram.Options{
		Token:       cfg.TelegramBotToken,
		PollTimeout: cfg.TelegramPollTimeout,
	}, dispatcher, log)
	if err != nil {
		return err
	}

	srv := httpserver.New(cfg.HTTPAddr, version.Version, log, checks...)
	if panel != nil {
		srv.Mount(dashboard.Prefix, panel)
	}

	if cfg.SchedulerEnabled {
		sched.Add(scheduler.Job{
			Name: "purge_attachments", Due: scheduler.Daily(scheduler.Clock{Hour: 3}, cfg.Location),
			Run: func(ctx context.Context, _ time.Time) error { return purgeAttachments(ctx, ledger, log) },
		})
		sched.Add(scheduler.Job{
			// sem gravar em job_runs: o next_on de cada recorrência já evita duplicar, e uma
			// falha (banco fora) é tentada de novo no minuto seguinte
			Name: "recurrences", Unclaimed: true, Due: scheduler.Daily(cfg.RecurringAt, cfg.Location),
			Run: telegram.RecurringJob(dispatcher, ledger, cfg.Location, nil),
		})
		sched.Add(scheduler.Job{
			Name: "backup_check", Due: scheduler.Daily(scheduler.Clock{Hour: 7}, cfg.Location),
			Run: telegram.BackupCheckJob(dispatcher, cfg.BackupStatusFile, cfg.BackupMaxAge, cfg.Location, log),
		})
		if cfg.WeeklySummaryEnabled {
			// domingo no horário, até segunda às 12h
			sched.Add(scheduler.Job{
				Name: "weekly_summary", Due: scheduler.Weekly(time.Sunday, cfg.WeeklySummaryAt, untilNext(cfg.WeeklySummaryAt, 12), cfg.Location),
				Run: telegram.WeeklySummaryJob(dispatcher, ledger, cfg.Location, nil),
			})
		}
		if cfg.MonthlySummaryEnabled {
			// dia 1 no horário, até o fim do dia 3
			sched.Add(scheduler.Job{
				Name: "monthly_summary", Due: scheduler.Monthly(cfg.MonthlySummaryAt, untilNext(cfg.MonthlySummaryAt, 48), cfg.Location),
				Run: telegram.MonthlySummaryJob(dispatcher, ledger, ledger, aiClient),
			})
		}
	} else {
		log.Info("agendador desligado (SCHEDULER_ENABLED=false)")
	}

	// HTTP, bot, agendador, avisos e batimento rodam juntos; se um falhar, os outros são encerrados.
	tasks := []func(context.Context) error{
		func(ctx context.Context) error {
			if err := srv.Run(ctx, cfg.ShutdownTimeout); err != nil {
				return fmt.Errorf("servidor HTTP: %w", err)
			}
			return nil
		},
		tgBot.Run,
		sched.Run,
		func(ctx context.Context) error {
			return alerter.Run(ctx, func(ctx context.Context, text string) error {
				return dispatcher.Notify(ctx, telegram.Reply{Text: text})
			}, log)
		},
	}
	if cfg.HeartbeatURL != "" {
		hb := httpserver.Heartbeat{URL: cfg.HeartbeatURL, Checks: append([]httpserver.HealthChecker{tgBot}, checks...), Log: log}
		tasks = append(tasks, hb.Run)
	}
	err = runAll(ctx, tasks...)
	if err != nil {
		return err
	}

	log.Info("encerrado")
	return nil
}

// openToNetwork indica um endereço que aceita conexões de fora da máquina (":8080", "0.0.0.0:8080").
func openToNetwork(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	switch host {
	case "", "0.0.0.0", "::":
		return true
	}
	return false
}

// inContainer: no Docker, ":8080" é o normal (o compose publica só em 127.0.0.1 da máquina).
func inContainer() bool {
	_, err := os.Stat("/.dockerenv")
	return err == nil
}

// untilNext é a janela de at até h horas depois da meia-noite do dia seguinte (mínimo 1h).
func untilNext(at scheduler.Clock, h int) time.Duration {
	w := time.Duration(24+h)*time.Hour - time.Duration(at.Hour)*time.Hour - time.Duration(at.Minute)*time.Minute
	return max(w, time.Hour)
}

// purgeAttachments apaga os bytes dos comprovantes de lançamentos excluídos há mais de 30 dias
// (ADR 0012). Roda uma vez por dia pelo agendador.
func purgeAttachments(ctx context.Context, l *app.Ledger, log *slog.Logger) error {
	n, err := l.PurgeAttachments(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		log.Info("comprovantes excluídos limpos", "count", n)
	}
	return nil
}

// runAll roda as funções em paralelo. A primeira que retornar erro cancela as demais;
// devolve esse primeiro erro depois que todas terminam.
func runAll(ctx context.Context, fns ...func(context.Context) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	errs := make(chan error, len(fns))
	for _, fn := range fns {
		go func() {
			err := fn(ctx)
			if err != nil {
				cancel()
			}
			errs <- err
		}()
	}

	var first error
	for range fns {
		if err := <-errs; err != nil && first == nil {
			first = err
		}
	}
	return first
}

// healthcheck não carrega a config completa: só usa a porta de HTTP_ADDR,
// e sempre consulta 127.0.0.1 (o próprio container).
func healthcheck() error {
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("HTTP_ADDR inválido %q: %w", addr, err)
	}
	if _, err := strconv.ParseUint(port, 10, 16); err != nil {
		return fmt.Errorf("porta inválida em HTTP_ADDR %q", addr)
	}
	url := "http://" + net.JoinHostPort("127.0.0.1", port) + "/healthz"

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil) //nolint:gosec // G704: host fixo em 127.0.0.1, porta validada
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req) //nolint:gosec // G704: host fixo em 127.0.0.1, porta validada
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz respondeu %d", resp.StatusCode)
	}
	return nil
}
