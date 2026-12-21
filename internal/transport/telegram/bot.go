package telegram

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// Options configura o Bot. ServerURL e HTTPClient existem para testes.
type Options struct {
	Token       string
	PollTimeout time.Duration // espera de cada getUpdates (long polling)
	ServerURL   string        // padrão: https://api.telegram.org
	HTTPClient  *http.Client
}

// Bot conecta o Dispatcher ao Telegram por long polling (ADR 0006).
type Bot struct {
	b   *bot.Bot
	d   *Dispatcher
	log *slog.Logger
}

// NewBot valida o token (getMe) e prepara o bot. Não começa a receber updates: veja Run.
func NewBot(ctx context.Context, opts Options, d *Dispatcher, log *slog.Logger) (*Bot, error) {
	if opts.PollTimeout <= 0 {
		opts.PollTimeout = 50 * time.Second
	}
	client := opts.HTTPClient
	if client == nil {
		// timeout do cliente > timeout do long polling, senão todo getUpdates estoura
		client = &http.Client{Timeout: opts.PollTimeout + 15*time.Second}
	}

	tb := &Bot{d: d, log: log}
	botOpts := []bot.Option{
		bot.WithHTTPClient(opts.PollTimeout, client),
		bot.WithDefaultHandler(tb.handle),
		bot.WithErrorsHandler(func(err error) { log.Warn("erro do cliente Telegram", "err", err) }),
		bot.WithAllowedUpdates(bot.AllowedUpdates{models.AllowedUpdateMessage, models.AllowedUpdateCallbackQuery}),
		bot.WithCheckInitTimeout(15 * time.Second),
		bot.WithShutdownGrace(5 * time.Second),
	}
	if opts.ServerURL != "" {
		botOpts = append(botOpts, bot.WithServerURL(opts.ServerURL))
	}

	b, err := bot.New(opts.Token, botOpts...)
	if err != nil {
		// o erro da biblioteca pode conter a URL com o token: não repassar o texto
		return nil, fmt.Errorf("telegram: não foi possível conectar o bot (token inválido ou Telegram indisponível)")
	}
	tb.b = b
	d.SetClient(botClient{b: b, http: &http.Client{Timeout: 60 * time.Second}})

	me, err := b.GetMe(ctx)
	if err == nil {
		log.Info("bot do Telegram conectado", "username", me.Username)
	}
	return tb, nil
}

// Run publica o menu de comandos e recebe updates até ctx ser cancelado.
func (tb *Bot) Run(ctx context.Context) error {
	// Um webhook configurado antes impede o getUpdates. Remove sem descartar updates pendentes.
	if _, err := tb.b.DeleteWebhook(ctx, &bot.DeleteWebhookParams{DropPendingUpdates: false}); err != nil {
		return fmt.Errorf("telegram: removendo webhook: %w", err)
	}

	cmds := tb.d.Commands()
	menu := make([]models.BotCommand, 0, len(cmds))
	for _, c := range cmds {
		menu = append(menu, models.BotCommand{Command: c.Name, Description: c.Description})
	}
	if _, err := tb.b.SetMyCommands(ctx, &bot.SetMyCommandsParams{Commands: menu}); err != nil {
		// não é fatal: o bot funciona sem o menu
		tb.log.Warn("não foi possível publicar o menu de comandos", "err", err)
	}

	tb.log.Info("recebendo mensagens do Telegram (long polling)")
	tb.b.Start(ctx) // bloqueia até ctx ser cancelado
	tb.log.Info("bot do Telegram parado")
	return nil
}

func (tb *Bot) handle(ctx context.Context, _ *bot.Bot, u *models.Update) {
	req, ok := parseUpdate(u)
	if !ok {
		tb.log.Debug("update ignorado (tipo não tratado)", "update_id", u.ID)
		return
	}
	tb.d.Dispatch(ctx, req)
}

// Name implementa httpserver.HealthChecker (usado pelo batimento externo, não pelo /healthz:
// o Telegram fora do ar não deve reiniciar o container).
func (tb *Bot) Name() string { return "telegram" }

// Check confirma que a API do Telegram responde (getMe).
func (tb *Bot) Check(ctx context.Context) error {
	if _, err := tb.b.GetMe(ctx); err != nil {
		return fmt.Errorf("telegram indisponível") // o erro da biblioteca pode ter o token
	}
	return nil
}
