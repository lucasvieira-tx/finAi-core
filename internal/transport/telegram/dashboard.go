package telegram

import (
	"context"
	"html"
)

// DashboardOptions configuram o /painel (ADR 0018).
type DashboardOptions struct {
	URL        string // link com o token (Handler.URL)
	FixedToken bool   // DASHBOARD_TOKEN: o link não muda quando o app reinicia
}

const painelUsage = "/painel — link do painel no navegador desta máquina"

// RegisterDashboard registra o /painel.
func RegisterDashboard(d *Dispatcher, opts DashboardOptions) {
	h := &dashboardHandlers{d: d, opts: opts}
	d.HandleCommand(Command{
		Name: "painel", Description: "Painel financeiro no navegador", Usage: painelUsage,
		Handler: h.link,
	})
}

type dashboardHandlers struct {
	d    *Dispatcher
	opts DashboardOptions
}

func (h *dashboardHandlers) link(ctx context.Context, c *Ctx) error {
	return c.Reply(ctx, Reply{Text: dashboardLinkText(h.opts)})
}

func dashboardLinkText(o DashboardOptions) string {
	u := html.EscapeString(o.URL)
	text := "📊 <b>Seu painel</b>\n<a href=\"" + u + "\">Abrir o painel</a>\n<code>" + u + "</code>\n\n" +
		"Abre só no navegador da máquina que roda o finAi (na VPS, pelo túnel SSH; veja o guia)."
	if o.FixedToken {
		return text + " O link é fixo: guarde nos favoritos."
	}
	return text + " O link vale até o app reiniciar."
}
