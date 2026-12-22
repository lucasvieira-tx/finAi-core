package dashboard

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

// comments são os comentários da IA de um mês (ADR 0018 §5), guardados em memória.
type comments struct {
	Lines []string
	Err   string // mensagem amigável se a IA não respondeu
	At    time.Time
}

const commentTimeout = 30 * time.Second

// comment gera os comentários do mês: o único POST do painel. Exige o cookie (ServeHTTP), a
// mesma origem e o token anti-CSRF do formulário.
func (h *Handler) comment(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if r.Header.Get("Sec-Fetch-Site") != "same-origin" || (r.Header.Get("Origin") != "" && !localOrigin(r.Header.Get("Origin"))) ||
		!h.validCSRF(r.PostFormValue("csrf")) {
		http.Error(w, "proibido", http.StatusForbidden)
		return
	}
	now, loc := h.src.Now(), h.src.Location()
	q := parseQuery(r.PostForm, now, loc)
	key := q.Month.Format("2006-01")

	ctx, cancel := context.WithTimeout(r.Context(), commentTimeout)
	defer cancel()
	c := comments{At: now}
	rep, err := h.src.Report(ctx, app.MonthPeriod(q.Month, now, loc))
	if err == nil {
		c.Lines, err = app.Insights(ctx, h.ai, rep, now, loc)
	}
	if err != nil {
		c.Err = commentError(err)
		h.log.Warn("comentários do painel falharam", "route", "painel", "err", err)
	}
	h.mu.Lock()
	h.comments[key] = c
	h.mu.Unlock()
	http.Redirect(w, r, Prefix+"?"+Query{Month: q.Month}.values().Encode()+"#comentarios", http.StatusSeeOther)
}

func (h *Handler) validCSRF(v string) bool {
	return subtle.ConstantTimeCompare([]byte(v), []byte(h.csrf)) == 1
}

func (h *Handler) monthComments(m time.Time) (comments, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c, ok := h.comments[m.Format("2006-01")]
	return c, ok
}

func localOrigin(o string) bool {
	for _, p := range []string{"http://", "https://"} {
		if len(o) > len(p) && o[:len(p)] == p {
			return localHost(o[len(p):])
		}
	}
	return false
}

func commentError(err error) string {
	switch {
	case errors.Is(err, ai.ErrDisabled), errors.Is(err, ai.ErrNotConfigured):
		return "A IA está desligada (configure OPENAI_API_KEY)."
	case errors.Is(err, ai.ErrBudgetExceeded):
		return "O teto mensal da IA foi atingido; os comentários voltam no mês que vem."
	case errors.Is(err, ai.ErrRateLimited):
		return "Muitas chamadas à IA neste minuto. Tente de novo daqui a pouco."
	case errors.Is(err, app.ErrNoInsights), errors.Is(err, ai.ErrInvalidOutput), errors.Is(err, ai.ErrTruncated), errors.Is(err, ai.ErrRefused):
		return "A IA não trouxe comentários que dava para usar. Tente de novo."
	default:
		return "A IA não respondeu agora. Tente de novo em instantes."
	}
}
