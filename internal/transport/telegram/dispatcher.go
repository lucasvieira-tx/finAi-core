// Package telegram é a camada de entrada pelo Telegram: recebe updates, aplica whitelist,
// idempotência e proteção contra pânico, e roteia para os comandos.
//
// Regra de privacidade (RNF-08): nunca logar o texto das mensagens, só o nome do comando.
package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sort"
	"strings"
)

// HandlerFunc trata uma requisição. Um erro retornado vira log + mensagem genérica ao usuário;
// para mostrar uma mensagem específica, use UserError.
type HandlerFunc func(ctx context.Context, c *Ctx) error

// Command é um comando do bot ("/gasto").
type Command struct {
	Name        string // sem "/", minúsculo
	Description string // aparece no menu do Telegram e no /ajuda
	Usage       string // exemplo de uso, para o /ajuda (opcional)
	Handler     HandlerFunc
}

// UpdateMarker registra update_ids processados. n=1: novo; n=0: já visto.
// Implementado por sqlcgen.Queries.MarkUpdateProcessed.
type UpdateMarker interface {
	MarkUpdateProcessed(ctx context.Context, updateID int64) (int64, error)
}

// UserError é um erro cuja mensagem pode ser mostrada ao usuário (ex.: valor inválido).
type UserError struct{ Msg string }

func (e *UserError) Error() string { return e.Msg }

// Userf cria um UserError formatado.
func Userf(format string, args ...any) error { return &UserError{Msg: fmt.Sprintf(format, args...)} }

// Mensagens padrão.
const (
	MsgInternalError  = "⚠️ Algo deu errado do meu lado. Tente de novo em instantes."
	MsgUnknownCommand = "Não conheço esse comando. Veja /ajuda."
	MsgFreeText       = "Por enquanto eu só entendo comandos (veja /ajuda). Entender texto livre, áudio e foto vem nas próximas versões. 🙂"
)

// Dispatcher recebe Requests e os encaminha ao handler certo.
type Dispatcher struct {
	allowedUserID int64
	marker        UpdateMarker
	client        Client
	log           *slog.Logger

	commands  map[string]Command
	callbacks map[string]HandlerFunc // por prefixo de CallbackData ("extrato" em "extrato:2")
	text      HandlerFunc            // texto que não é comando
	textHint  string                 // dica do texto livre no /start e /ajuda (HTML)
}

// NewDispatcher cria um Dispatcher. client pode ser definido depois com SetClient
// (o cliente real só existe depois de criar o bot).
func NewDispatcher(allowedUserID int64, marker UpdateMarker, log *slog.Logger) *Dispatcher {
	d := &Dispatcher{
		allowedUserID: allowedUserID,
		marker:        marker,
		log:           log,
		commands:      map[string]Command{},
		callbacks:     map[string]HandlerFunc{},
	}
	d.text = func(ctx context.Context, c *Ctx) error { return c.Reply(ctx, Reply{Text: MsgFreeText}) }
	return d
}

// SetClient define o cliente usado para responder.
func (d *Dispatcher) SetClient(c Client) { d.client = c }

// HandleCommand registra um comando. Registrar o mesmo nome duas vezes é erro de programação.
func (d *Dispatcher) HandleCommand(cmd Command) {
	if _, dup := d.commands[cmd.Name]; dup {
		panic("telegram: comando duplicado: " + cmd.Name)
	}
	d.commands[cmd.Name] = cmd
}

// HandleCallback registra o handler dos botões cujo CallbackData começa com "prefix:" (ou é igual a prefix).
func (d *Dispatcher) HandleCallback(prefix string, h HandlerFunc) {
	if _, dup := d.callbacks[prefix]; dup {
		panic("telegram: callback duplicado: " + prefix)
	}
	d.callbacks[prefix] = h
}

// HandleText define o handler de mensagens que não são comando.
func (d *Dispatcher) HandleText(h HandlerFunc) { d.text = h }

// Commands lista os comandos registrados, em ordem alfabética.
func (d *Dispatcher) Commands() []Command {
	out := make([]Command, 0, len(d.commands))
	for _, c := range d.commands {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Dispatch processa um Request: whitelist → idempotência → roteamento, com recover.
func (d *Dispatcher) Dispatch(ctx context.Context, req Request) {
	log := d.log.With("update_id", req.UpdateID)

	if req.UserID != d.allowedUserID {
		// Silencioso para o remetente. O user_id não é segredo e ajuda a configurar
		// TELEGRAM_ALLOWED_USER_ID na primeira vez.
		log.Warn("update de usuário não autorizado ignorado", "user_id", req.UserID)
		return
	}

	// Marca antes de processar ("no máximo uma vez"): um update reentregue após restart nunca
	// cria um lançamento duplicado. Se o processamento falhar, o usuário recebe a mensagem de erro.
	n, err := d.marker.MarkUpdateProcessed(ctx, req.UpdateID)
	if err != nil {
		log.Error("falha ao registrar update", "err", err)
		d.replyError(ctx, &req, err)
		return
	}
	if n == 0 {
		log.Info("update repetido ignorado")
		return
	}

	c := &Ctx{Request: req, client: d.client}
	route, h := d.route(&req)
	log = log.With("route", route)

	defer func() {
		if p := recover(); p != nil {
			log.Error("pânico no handler", "panic", p, "stack", string(debug.Stack()))
			d.replyError(ctx, &req, errors.New("panic"))
		}
	}()

	if err := h(ctx, c); err != nil {
		var ue *UserError
		if !errors.As(err, &ue) {
			log.Error("handler falhou", "err", err)
		}
		d.replyError(ctx, &req, err)
		return
	}
	if req.IsCallback() && !c.answered {
		// todo callback precisa de resposta, senão o botão fica "carregando" no app
		if err := d.client.AnswerCallback(ctx, req.CallbackID, ""); err != nil {
			log.Warn("falha ao responder callback", "err", err)
		}
	}
	log.Debug("update processado")
}

func (d *Dispatcher) route(req *Request) (string, HandlerFunc) {
	if req.IsCallback() {
		prefix, _, _ := strings.Cut(req.CallbackData, ":")
		if h, ok := d.callbacks[prefix]; ok {
			return "callback:" + prefix, h
		}
		return "callback:desconhecido", func(ctx context.Context, c *Ctx) error {
			return c.Answer(ctx, "Este botão não está mais disponível.")
		}
	}
	if req.Command != "" {
		if cmd, ok := d.commands[req.Command]; ok {
			return "/" + cmd.Name, cmd.Handler
		}
		return "/desconhecido", func(ctx context.Context, c *Ctx) error {
			return c.Reply(ctx, Reply{Text: MsgUnknownCommand})
		}
	}
	return "texto", d.text
}

func (d *Dispatcher) replyError(ctx context.Context, req *Request, err error) {
	msg := MsgInternalError
	var ue *UserError
	if errors.As(err, &ue) {
		msg = ue.Msg
	}
	if req.IsCallback() {
		if e := d.client.AnswerCallback(ctx, req.CallbackID, msg); e != nil {
			d.log.Warn("falha ao responder callback com erro", "err", e)
		}
		return
	}
	if e := d.client.Send(ctx, req.ChatID, Reply{Text: msg}); e != nil {
		d.log.Warn("falha ao enviar mensagem de erro", "err", e)
	}
}

// Ctx é o que um handler recebe: o Request e atalhos para responder.
type Ctx struct {
	Request
	client   Client
	answered bool
}

// Reply envia uma nova mensagem no chat.
func (c *Ctx) Reply(ctx context.Context, r Reply) error { return c.client.Send(ctx, c.ChatID, r) }

// Edit substitui a mensagem do bot onde o botão foi clicado (só em callbacks).
func (c *Ctx) Edit(ctx context.Context, r Reply) error {
	return c.client.Edit(ctx, c.ChatID, c.MessageID, r)
}

// Answer responde o clique no botão (texto curto opcional, exibido como toast).
func (c *Ctx) Answer(ctx context.Context, text string) error {
	c.answered = true
	return c.client.AnswerCallback(ctx, c.CallbackID, text)
}
