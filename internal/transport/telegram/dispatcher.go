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
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/lucasvieira-tx/finAi-core/internal/ratelimit"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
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
	MsgStaleButton    = "Este botão não está mais disponível."
	MsgInternalError  = "⚠️ Algo deu errado do meu lado. Tente de novo em instantes."
	MsgUnknownCommand = "Não conheço esse comando. Veja /ajuda."
	MsgRateLimited    = "Calma, recebi muitas mensagens em pouco tempo. 😅 Espere um minuto e mande de novo o que faltou."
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
	media     map[MediaKind]HandlerFunc
	textHint  string // dica do texto livre no /start e /ajuda (HTML)

	inputs  InputStore           // perguntas abertas (ADR 0009); nil = desligado
	replies map[string]ReplyFunc // por ação da pergunta
	now     func() time.Time
	filters filterCache // filtros de consulta que não cabem no botão (ADR 0013)

	limit       *ratelimit.Window // updates por minuto (ADR 0016 §3); nil = sem limite
	limitWarned atomic.Bool       // já avisou desta rajada
}

// SetRateLimit limita os updates do dono a perMinute por minuto (0 = sem limite). Os jobs do
// agendador (Notify) não contam.
func (d *Dispatcher) SetRateLimit(perMinute int) {
	d.limit = ratelimit.New(perMinute, time.Minute, func() time.Time { return d.now() })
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
		media:         map[MediaKind]HandlerFunc{},
		replies:       map[string]ReplyFunc{},
		now:           time.Now,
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
	if req.Group {
		// o dono escreveu num grupo em que o bot está: nada é respondido lá
		log.Warn("update fora do chat privado ignorado")
		return
	}

	// Limite de mensagens: avisa uma vez por rajada e ignora o resto até a janela liberar.
	// Botões sempre recebem o aviso (senão ficam "carregando" no app).
	if !d.limit.Allow() {
		if !d.limitWarned.Swap(true) {
			log.Warn("limite de mensagens por minuto atingido")
			d.replyError(ctx, &req, Userf(MsgRateLimited))
		} else if req.IsCallback() {
			d.replyError(ctx, &req, Userf(MsgRateLimited))
		}
		return
	}
	d.limitWarned.Store(false)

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

	c := &Ctx{Request: req, client: d.client, d: d}
	route, h, err := d.replyRoute(ctx, &req)
	if err != nil {
		log.Error("falha ao ler pergunta aberta", "err", err)
		d.replyError(ctx, &req, err)
		return
	}
	if h == nil {
		route, h = d.route(&req)
	}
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
	if req.Media != nil {
		return d.mediaRoute(req)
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
	if _, e := d.client.Send(ctx, req.ChatID, Reply{Text: msg}); e != nil {
		d.log.Warn("falha ao enviar mensagem de erro", "err", e)
	}
}

// Ctx é o que um handler recebe: o Request e atalhos para responder.
type Ctx struct {
	Request
	client   Client
	d        *Dispatcher
	answered bool
}

// Reply envia uma nova mensagem no chat.
func (c *Ctx) Reply(ctx context.Context, r Reply) error {
	_, err := c.client.Send(ctx, c.ChatID, r)
	return err
}

// Edit substitui a mensagem do bot onde o botão foi clicado (só em callbacks).
func (c *Ctx) Edit(ctx context.Context, r Reply) error {
	return c.client.Edit(ctx, c.ChatID, c.MessageID, r)
}

// Ask envia uma pergunta com resposta forçada e guarda o que se espera (ADR 0009). A resposta
// do usuário a esta mensagem vai para o ReplyFunc registrado para in.Action. Uma pergunta nova
// da mesma ação substitui a anterior.
func (c *Ctx) Ask(ctx context.Context, r Reply, in Input) error {
	return c.d.ask(ctx, c.ChatID, r, in)
}

// Answer responde o clique no botão (texto curto opcional, exibido como toast).
func (c *Ctx) Answer(ctx context.Context, text string) error {
	c.answered = true
	return c.client.AnswerCallback(ctx, c.CallbackID, text)
}

// ---- perguntas abertas (ADR 0009) ----

// InputTTL é quanto tempo uma pergunta do bot fica aberta.
const InputTTL = 10 * time.Minute

// MsgInputExpired é a resposta a uma pergunta vencida.
const MsgInputExpired = "⌛ Essa pergunta expirou. Toque no botão de novo."

// InputStore guarda as perguntas abertas (implementado por sqlcgen.Queries).
type InputStore interface {
	CreatePendingInput(ctx context.Context, arg sqlcgen.CreatePendingInputParams) error
	GetPendingInput(ctx context.Context, arg sqlcgen.GetPendingInputParams) (sqlcgen.PendingInput, error)
	DeletePendingInput(ctx context.Context, arg sqlcgen.DeletePendingInputParams) error
	DeletePendingInputsByAction(ctx context.Context, arg sqlcgen.DeletePendingInputsByActionParams) error
}

// Input é o que uma pergunta aberta espera: a ação e o alvo.
type Input struct {
	Action   string // ex.: "edit_amount"
	TargetID int64  // ex.: id do lançamento
	Payload  string // dado extra opcional
}

// ReplyFunc trata a resposta a uma pergunta. c.Text é o texto respondido. Retornar um UserError
// reenvia a mensagem do erro como uma nova pergunta da mesma ação (o usuário responde de novo);
// retornar nil fecha a pergunta.
type ReplyFunc func(ctx context.Context, c *Ctx, in Input) error

// SetInputs liga as perguntas abertas. now pode ser nil (time.Now).
func (d *Dispatcher) SetInputs(s InputStore, now func() time.Time) {
	d.inputs = s
	if now != nil {
		d.now = now
	}
}

// HandleReply registra o handler das respostas às perguntas de uma ação.
func (d *Dispatcher) HandleReply(action string, h ReplyFunc) {
	if _, dup := d.replies[action]; dup {
		panic("telegram: resposta duplicada: " + action)
	}
	d.replies[action] = h
}

func (d *Dispatcher) ask(ctx context.Context, chatID int64, r Reply, in Input) error {
	if d.inputs == nil {
		return errors.New("telegram: perguntas abertas não configuradas (SetInputs)")
	}
	if _, ok := d.replies[in.Action]; !ok {
		return fmt.Errorf("telegram: ação sem handler de resposta: %s", in.Action)
	}
	now := d.now()
	if err := d.inputs.DeletePendingInputsByAction(ctx, sqlcgen.DeletePendingInputsByActionParams{
		ChatID: chatID, Action: in.Action, ExpiresAt: now,
	}); err != nil {
		return fmt.Errorf("telegram: limpando perguntas: %w", err)
	}
	r.ForceReply, r.Buttons = true, nil
	msgID, err := d.client.Send(ctx, chatID, r)
	if err != nil {
		return err
	}
	return d.inputs.CreatePendingInput(ctx, sqlcgen.CreatePendingInputParams{
		ChatID: chatID, MessageID: int64(msgID), Action: in.Action, TargetID: in.TargetID,
		Payload: in.Payload, ExpiresAt: now.Add(InputTTL),
	})
}

// replyRoute devolve o handler de uma resposta a pergunta aberta; h=nil se não é o caso
// (comando, botão, texto solto, resposta a outra mensagem ou ação desconhecida).
func (d *Dispatcher) replyRoute(ctx context.Context, req *Request) (string, HandlerFunc, error) {
	if d.inputs == nil || req.IsCallback() || req.Command != "" || req.Media != nil || req.ReplyToMessageID == 0 {
		return "", nil, nil
	}
	key := sqlcgen.GetPendingInputParams{ChatID: req.ChatID, MessageID: int64(req.ReplyToMessageID)}
	p, err := d.inputs.GetPendingInput(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	del := func(ctx context.Context) error {
		return d.inputs.DeletePendingInput(ctx, sqlcgen.DeletePendingInputParams(key))
	}
	h, ok := d.replies[p.Action]
	if !ok {
		return "", nil, del(ctx)
	}
	if d.now().After(p.ExpiresAt) {
		return "resposta:expirada", func(ctx context.Context, c *Ctx) error {
			if err := del(ctx); err != nil {
				return err
			}
			return c.Reply(ctx, Reply{Text: MsgInputExpired})
		}, nil
	}
	in := Input{Action: p.Action, TargetID: p.TargetID, Payload: p.Payload}
	return "resposta:" + p.Action, func(ctx context.Context, c *Ctx) error {
		err := h(ctx, c, in)
		var ue *UserError
		if errors.As(err, &ue) {
			// resposta inválida: mostra o erro já como uma nova pergunta, para responder de novo
			if err := del(ctx); err != nil {
				return err
			}
			return c.Ask(ctx, Reply{Text: ue.Msg + "\n\n↩️ Responda a esta mensagem para tentar de novo."}, in)
		}
		if err != nil {
			return err
		}
		return del(ctx)
	}, nil
}

// Notify envia uma mensagem ao dono sem que ele tenha pedido (agendador, ADR 0015). Num chat
// privado, o id do chat é o id do usuário; nada vai para outro chat.
func (d *Dispatcher) Notify(ctx context.Context, r Reply) error {
	_, err := d.client.Send(ctx, d.allowedUserID, r)
	return err
}

// NotifyPhoto envia uma imagem ao dono (gráficos dos resumos).
func (d *Dispatcher) NotifyPhoto(ctx context.Context, p Photo) error {
	_, err := d.client.SendPhoto(ctx, d.allowedUserID, p)
	return err
}
