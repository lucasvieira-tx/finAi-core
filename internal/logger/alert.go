package logger

import (
	"context"
	"html"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// Limites dos avisos de erro (ADR 0016 §2).
const (
	AlertEvery    = time.Hour // mesmo aviso no máximo 1 vez por hora
	AlertsPerDay  = 20        // no máximo 20 avisos em 24h
	alertQueue    = 32
	alertsTimeout = 15 * time.Second
)

// componentKeys são os únicos atributos que entram no aviso, como nome do componente. Valores
// fixos do código (nome do job, rota do bot, finalidade da IA), nunca dados do usuário.
var componentKeys = []string{"job", "route", "check", "purpose"}

// Notifier envia o texto (HTML) de um aviso ao dono.
type Notifier func(ctx context.Context, text string) error

// Alerter conta os registros de nível ERROR e manda um aviso ao dono para cada mensagem nova,
// respeitando AlertEvery e AlertsPerDay. Só a mensagem do log e o componente vão no aviso,
// nunca os demais atributos.
type Alerter struct {
	enabled bool
	now     func() time.Time
	queue   chan string

	mu     sync.Mutex
	last   map[string]time.Time // último aviso por mensagem+componente
	sent   []time.Time          // avisos enviados nas últimas 24h
	errors [24]hourCount        // erros por hora, para o /status
}

type hourCount struct {
	hour int64 // unix/3600
	n    int
}

// NewAlerter cria o Alerter. Desligado (enabled=false), só conta os erros. now pode ser nil.
func NewAlerter(enabled bool, now func() time.Time) *Alerter {
	if now == nil {
		now = time.Now
	}
	return &Alerter{enabled: enabled, now: now, queue: make(chan string, alertQueue), last: map[string]time.Time{}}
}

// Wrap devolve um handler que passa tudo para h e observa os erros.
func (a *Alerter) Wrap(h slog.Handler) slog.Handler { return &alertHandler{inner: h, a: a} }

// Errors24h é quantos registros de nível ERROR houve nas últimas 24 horas.
func (a *Alerter) Errors24h() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	cur := a.now().Unix() / 3600
	total := 0
	for _, c := range a.errors {
		if c.hour > cur-24 {
			total += c.n
		}
	}
	return total
}

// Run envia os avisos da fila por notify até ctx acabar. Uma falha no envio vai para log como
// aviso (Warn), que não gera outro aviso.
func (a *Alerter) Run(ctx context.Context, notify Notifier, log *slog.Logger) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case text := <-a.queue:
			sctx, cancel := context.WithTimeout(ctx, alertsTimeout)
			if err := notify(sctx, text); err != nil {
				log.Warn("não foi possível enviar o aviso de erro ao Telegram")
			}
			cancel()
		}
	}
}

// observe conta o erro e, se couber nos limites, põe o aviso na fila.
func (a *Alerter) observe(msg, component string) {
	now := a.now()
	a.mu.Lock()
	defer a.mu.Unlock()

	h := now.Unix() / 3600
	slot := &a.errors[h%24]
	if slot.hour != h {
		*slot = hourCount{hour: h}
	}
	slot.n++

	if !a.enabled {
		return
	}
	key := msg + "\x00" + component
	if t, ok := a.last[key]; ok && now.Sub(t) < AlertEvery {
		return
	}
	kept := a.sent[:0]
	for _, t := range a.sent {
		if now.Sub(t) < 24*time.Hour {
			kept = append(kept, t)
		}
	}
	a.sent = kept
	if len(a.sent) >= AlertsPerDay {
		return
	}
	for k, t := range a.last { // não deixa o mapa crescer sem fim
		if now.Sub(t) >= AlertEvery {
			delete(a.last, k)
		}
	}

	text := "🚨 <b>Erro:</b> " + html.EscapeString(msg)
	if component != "" {
		text += " (" + html.EscapeString(component) + ")"
	}
	if len(a.sent)+1 == AlertsPerDay {
		text += "\n\nÉ o último aviso das próximas horas; os outros erros ficam no log e no /status."
	}
	select {
	case a.queue <- text:
		a.last[key] = now
		a.sent = append(a.sent, now)
	default: // fila cheia: o erro já foi contado
	}
}

type alertHandler struct {
	inner     slog.Handler
	a         *Alerter
	component []string // "chave=valor" dos componentKeys vindos de With
}

func (h *alertHandler) Enabled(ctx context.Context, l slog.Level) bool {
	// erros são observados mesmo que o nível do log os esconda (não esconde: ERROR é o maior)
	return l >= slog.LevelError || h.inner.Enabled(ctx, l)
}

func (h *alertHandler) Handle(ctx context.Context, r slog.Record) error {
	if r.Level >= slog.LevelError {
		comp := h.component
		r.Attrs(func(at slog.Attr) bool {
			if c, ok := componentAttr(at); ok {
				comp = append(comp[:len(comp):len(comp)], c)
			}
			return true
		})
		h.a.observe(r.Message, strings.Join(comp, ", "))
	}
	if !h.inner.Enabled(ctx, r.Level) {
		return nil
	}
	return h.inner.Handle(ctx, r)
}

func (h *alertHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	comp := h.component
	for _, at := range attrs {
		if c, ok := componentAttr(at); ok {
			comp = append(comp[:len(comp):len(comp)], c)
		}
	}
	return &alertHandler{inner: h.inner.WithAttrs(attrs), a: h.a, component: comp}
}

func (h *alertHandler) WithGroup(name string) slog.Handler {
	// atributos dentro de um grupo não contam como componente
	return &alertHandler{inner: h.inner.WithGroup(name), a: h.a, component: h.component}
}

func componentAttr(at slog.Attr) (string, bool) {
	for _, k := range componentKeys {
		if at.Key == k {
			v := at.Value.Resolve()
			if v.Kind() != slog.KindString {
				return "", false
			}
			s := v.String()
			if s == "" || len(s) > 60 {
				return "", false
			}
			return k + " " + s, true
		}
	}
	return "", false
}
