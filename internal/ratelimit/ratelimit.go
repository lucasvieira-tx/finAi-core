// Package ratelimit limita quantas vezes algo acontece por janela de tempo (ADR 0016 §3), em
// memória: uma janela deslizante com os horários dos eventos aceitos. Serve para limites
// pequenos (dezenas por minuto) de um único usuário.
package ratelimit

import (
	"sync"
	"time"
)

// Window aceita até Limit eventos em qualquer intervalo de Per. Limit <= 0 aceita tudo.
type Window struct {
	limit int
	per   time.Duration
	now   func() time.Time

	mu   sync.Mutex
	hits []time.Time // aceitos dentro da janela, do mais antigo ao mais novo
}

// New cria a janela. now pode ser nil (time.Now).
func New(limit int, per time.Duration, now func() time.Time) *Window {
	if now == nil {
		now = time.Now
	}
	return &Window{limit: limit, per: per, now: now}
}

// Allow registra um evento e diz se ele cabe no limite. Eventos recusados não contam.
func (w *Window) Allow() bool {
	if w == nil || w.limit <= 0 {
		return true
	}
	now := w.now()
	w.mu.Lock()
	defer w.mu.Unlock()
	i := 0
	for i < len(w.hits) && now.Sub(w.hits[i]) >= w.per {
		i++
	}
	w.hits = w.hits[i:]
	if len(w.hits) >= w.limit {
		return false
	}
	w.hits = append(w.hits, now)
	return true
}
