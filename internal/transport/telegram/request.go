package telegram

import (
	"strings"

	"github.com/go-telegram/bot/models"
)

// Request é a forma interna de um update do Telegram: só o que os handlers precisam.
// Mantém os handlers independentes da biblioteca do Telegram.
type Request struct {
	UpdateID  int64
	UserID    int64
	ChatID    int64
	MessageID int // mensagem do usuário (ou a mensagem do bot, num callback)
	// Group: o chat não é o privado com o bot (grupo, supergrupo). O bot só atende no privado:
	// num grupo, as respostas (com dados financeiros) seriam vistas por todos.
	Group bool

	// Mensagem de texto
	Text    string // texto completo
	Command string // nome do comando em minúsculas, sem "/" e sem "@bot" ("" se não for comando)
	Args    string // texto depois do comando, sem espaços nas pontas

	// ReplyToMessageID é a mensagem que esta responde (0 se não é resposta). Usado nas
	// perguntas abertas do bot (ADR 0009).
	ReplyToMessageID int

	// Arquivo (voz, áudio, foto, documento); Caption é a legenda (vai também em Text, sem
	// Command). nil para mensagens só de texto.
	Media   *Media
	Caption string

	// Clique em botão inline
	CallbackID   string
	CallbackData string
}

// IsCallback indica se o update é um clique em botão.
func (r *Request) IsCallback() bool { return r.CallbackID != "" }

// parseUpdate converte um update. ok=false para tipos que o bot não trata
// (mensagens editadas, canais, mensagens sem texto etc.).
func parseUpdate(u *models.Update) (req Request, ok bool) {
	req.UpdateID = u.ID
	switch {
	case u.Message != nil:
		m := u.Message
		if m.From == nil {
			return req, false
		}
		req.Media = parseMedia(m)
		if m.Text == "" && req.Media == nil {
			return req, false
		}
		req.UserID = m.From.ID
		req.ChatID = m.Chat.ID
		req.Group = m.Chat.Type != models.ChatTypePrivate
		req.MessageID = m.ID
		if req.Media != nil {
			req.Caption = strings.TrimSpace(m.Caption)
			req.Text = req.Caption
		} else {
			req.Text = m.Text
			req.Command, req.Args = splitCommand(m.Text)
		}
		if m.ReplyToMessage != nil {
			req.ReplyToMessageID = m.ReplyToMessage.ID
		}
		return req, true

	case u.CallbackQuery != nil:
		cq := u.CallbackQuery
		req.UserID = cq.From.ID
		req.CallbackID = cq.ID
		req.CallbackData = cq.Data
		if msg := cq.Message.Message; msg != nil {
			req.ChatID = msg.Chat.ID
			req.Group = msg.Chat.Type != models.ChatTypePrivate
			req.MessageID = msg.ID
		} else {
			// mensagem antiga/inacessível: responde no chat privado do usuário
			req.ChatID = cq.From.ID
		}
		return req, true
	}
	return req, false
}

// splitCommand separa "/Gasto@finai_bot 45 ifood" em ("gasto", "45 ifood").
func splitCommand(text string) (cmd, args string) {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "/") {
		return "", text
	}
	head, rest, _ := strings.Cut(text, " ")
	head, _, _ = strings.Cut(head[1:], "@")
	return strings.ToLower(head), strings.TrimSpace(rest)
}
