package dashboard

import (
	"bytes"
	"context"
	"html/template"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

// fileTabs são as abas do arquivo (a de Lançamentos precisa do servidor).
var fileTabs = tabs[:4]

// rulesWithDescriptions são as regras de atenção que citam descrições (fora do resumido).
var rulesWithDescriptions = map[string]bool{"recorrencia": true, "fora-do-padrao": true, "assinatura": true}

// RenderFile monta o painel do mês num HTML único (ADR 0018 §6): CSS e JS dentro, todas as
// abas na página (troca por JS; sem JS, uma depois da outra), sem links para o servidor.
// summary tira descrições e contas.
func (h *Handler) RenderFile(ctx context.Context, month time.Time, summary bool) ([]byte, error) {
	p, err := h.build(ctx, tabs[0], Query{Month: firstDay(month, h.src.Location())})
	if err != nil {
		return nil, err
	}
	p.Tabs, p.File, p.Summary, p.CanComment = fileTabs, true, summary, false
	if summary {
		var keep []app.Attention
		for _, a := range p.D.Attention {
			if !rulesWithDescriptions[a.Rule] {
				keep = append(keep, a)
			}
		}
		p.D.Attention = keep
	}
	css, err := files.ReadFile("static/painel.css")
	if err != nil {
		return nil, err
	}
	js, err := files.ReadFile("static/painel.js")
	if err != nil {
		return nil, err
	}
	p.CSS, p.JS = template.CSS(css), template.JS(js) //nolint:gosec // arquivos nossos, embutidos
	var buf bytes.Buffer
	if err := h.tmpl.ExecuteTemplate(&buf, "file", p); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
