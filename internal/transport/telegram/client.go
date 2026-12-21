package telegram

import (
	"context"
	"net/http"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// Button é um botão inline. Data volta no callback (máx. 64 bytes, limite do Telegram).
type Button struct {
	Text string
	Data string
}

// Reply é uma mensagem do bot. Text usa HTML do Telegram: escape o que vier do usuário
// com html.EscapeString.
type Reply struct {
	Text    string
	Buttons [][]Button // linhas de botões

	// ForceReply abre o campo de resposta do app citando esta mensagem (ADR 0009).
	// Não combina com Buttons. Placeholder é o texto cinza do campo (até 64 caracteres).
	ForceReply  bool
	Placeholder string
}

// Client envia mensagens ao Telegram. Em produção é o botClient; nos testes, um fake.
type Client interface {
	Send(ctx context.Context, chatID int64, r Reply) (messageID int, err error)
	Edit(ctx context.Context, chatID int64, messageID int, r Reply) error
	AnswerCallback(ctx context.Context, callbackID, text string) error
	ChatAction(ctx context.Context, chatID int64, action string) error
	Download(ctx context.Context, fileID string, maxBytes int64) ([]byte, error)
	SendPhoto(ctx context.Context, chatID int64, p Photo) (fileID string, err error)
	SendDocument(ctx context.Context, chatID int64, doc Document) error
}

// botClient implementa Client sobre a biblioteca go-telegram/bot. http baixa os arquivos.
type botClient struct {
	b    *bot.Bot
	http *http.Client
}

func (c botClient) Send(ctx context.Context, chatID int64, r Reply) (int, error) {
	markup := keyboard(r.Buttons)
	if r.ForceReply {
		markup = &models.ForceReply{ForceReply: true, InputFieldPlaceholder: r.Placeholder}
	}
	m, err := c.b.SendMessage(ctx, &bot.SendMessageParams{
		ChatID:             chatID,
		Text:               r.Text,
		ParseMode:          models.ParseModeHTML,
		ReplyMarkup:        markup,
		LinkPreviewOptions: &models.LinkPreviewOptions{IsDisabled: bot.True()},
	})
	if err != nil {
		return 0, err
	}
	return m.ID, nil
}

func (c botClient) Edit(ctx context.Context, chatID int64, messageID int, r Reply) error {
	_, err := c.b.EditMessageText(ctx, &bot.EditMessageTextParams{
		ChatID:             chatID,
		MessageID:          messageID,
		Text:               r.Text,
		ParseMode:          models.ParseModeHTML,
		ReplyMarkup:        keyboard(r.Buttons),
		LinkPreviewOptions: &models.LinkPreviewOptions{IsDisabled: bot.True()},
	})
	return err
}

func (c botClient) AnswerCallback(ctx context.Context, callbackID, text string) error {
	_, err := c.b.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{
		CallbackQueryID: callbackID,
		Text:            toastText(text),
	})
	return err
}

// MaxToastLen é o limite do Telegram para o texto de answerCallbackQuery.
const MaxToastLen = 200

// toastText corta o aviso do botão em MaxToastLen caracteres: acima disso o Telegram recusa a
// resposta inteira (ex.: "Vou lembrar disso para" + uma descrição de 200 caracteres).
func toastText(s string) string {
	r := []rune(s)
	if len(r) <= MaxToastLen {
		return s
	}
	return string(r[:MaxToastLen-1]) + "…"
}

// keyboard devolve nil sem botões: assim um Edit sem botões remove o teclado anterior.
func keyboard(rows [][]Button) models.ReplyMarkup {
	if len(rows) == 0 {
		return &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{}}
	}
	kb := make([][]models.InlineKeyboardButton, len(rows))
	for i, row := range rows {
		kb[i] = make([]models.InlineKeyboardButton, len(row))
		for j, b := range row {
			kb[i][j] = models.InlineKeyboardButton{Text: b.Text, CallbackData: b.Data}
		}
	}
	return &models.InlineKeyboardMarkup{InlineKeyboard: kb}
}
