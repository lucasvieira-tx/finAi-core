package telegram

import (
	"context"
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

// PanelFile monta o painel de um mês num HTML único (dashboard.Handler.RenderFile).
type PanelFile interface {
	RenderFile(ctx context.Context, month time.Time, summary bool) ([]byte, error)
}

// Clock dá a hora e o fuso do app (o Ledger).
type Clock interface {
	Now() time.Time
	Location() *time.Location
}

// DashboardOptions configuram o /painel (ADR 0018).
type DashboardOptions struct {
	URL        string // link com o token (Handler.URL)
	FixedToken bool   // DASHBOARD_TOKEN: o link não muda quando o app reinicia
	File       PanelFile
	Clock      Clock
}

const painelUsage = "/painel — link do painel no navegador desta máquina\n" +
	"/painel arquivo [mês] [resumido] — o painel num arquivo HTML (ex.: /painel arquivo mês passado)"

// RegisterDashboard registra o /painel e o botão 📄 (pnl:aamm[r]).
func RegisterDashboard(d *Dispatcher, opts DashboardOptions) {
	h := &dashboardHandlers{d: d, opts: opts}
	d.HandleCommand(Command{
		Name: "painel", Description: "Painel financeiro no navegador ou em arquivo", Usage: painelUsage,
		Handler: h.command,
	})
	d.HandleCallback("pnl", h.callback)
}

type dashboardHandlers struct {
	d    *Dispatcher
	opts DashboardOptions
}

func (h *dashboardHandlers) command(ctx context.Context, c *Ctx) error {
	args := strings.Fields(strings.ToLower(c.Args))
	if len(args) == 0 {
		return c.Reply(ctx, Reply{Text: dashboardLinkText(h.opts), Buttons: h.fileButtons()})
	}
	if args[0] != "arquivo" {
		return Userf("Use /painel para o link ou /painel arquivo [mês] [resumido].")
	}
	summary := false
	if n := len(args); n > 1 && args[n-1] == "resumido" {
		summary, args = true, args[:n-1]
	}
	now, loc := h.opts.Clock.Now(), h.opts.Clock.Location()
	month := strings.Join(args[1:], " ")
	if month == "" {
		month = "este mês"
	}
	p, err := app.ParseMonth(month, now, loc)
	if err != nil {
		return Userf("Não entendi o mês. Exemplos: /painel arquivo, /painel arquivo mês passado, /painel arquivo 03/2026 resumido.")
	}
	return h.send(ctx, c, p.From, summary)
}

func (h *dashboardHandlers) fileButtons() [][]Button {
	if h.opts.File == nil {
		return nil
	}
	m := h.opts.Clock.Now().In(h.opts.Clock.Location()).Format("0601")
	return [][]Button{{{Text: "📄 Arquivo do mês", Data: "pnl:" + m}, {Text: "📄 Resumido", Data: "pnl:" + m + "r"}}}
}

func (h *dashboardHandlers) callback(ctx context.Context, c *Ctx) error {
	data := strings.TrimPrefix(c.CallbackData, "pnl:")
	summary := strings.HasSuffix(data, "r")
	data = strings.TrimSuffix(data, "r")
	n, err := strconv.Atoi(data)
	if len(data) != 4 || err != nil || n%100 < 1 || n%100 > 12 || h.opts.File == nil {
		return Userf("Botão inválido.")
	}
	_ = c.Answer(ctx, "Gerando o arquivo…")
	return h.send(ctx, c, time.Date(2000+n/100, time.Month(n%100), 1, 0, 0, 0, 0, h.opts.Clock.Location()), summary)
}

// send gera e envia o arquivo do mês.
func (h *dashboardHandlers) send(ctx context.Context, c *Ctx, month time.Time, summary bool) error {
	if h.opts.File == nil {
		return Userf("O painel está desligado (DASHBOARD_ENABLED=false).")
	}
	_ = c.client.ChatAction(ctx, c.ChatID, "upload_document")
	data, err := h.opts.File.RenderFile(ctx, month, summary)
	if err != nil {
		return err
	}
	name := "finai-painel-" + month.Format("2006-01")
	caption := fmt.Sprintf("📄 Painel de %s. Abra no navegador: funciona sem internet.", app.MonthName(month))
	if summary {
		name += "-resumido"
		caption += " Versão resumida, sem descrições nem contas."
	} else {
		caption += " Tem as descrições dos lançamentos: cuidado ao repassar."
	}
	if err := c.SendDocument(ctx, Document{Name: name + ".html", Data: data, Caption: caption}); err != nil {
		if errors.Is(err, ErrSendDocument) {
			return Userf("Não consegui enviar o arquivo agora. Tente de novo.")
		}
		return err
	}
	return nil
}

func dashboardLinkText(o DashboardOptions) string {
	u := html.EscapeString(o.URL)
	text := "📊 <b>Seu painel</b>\n<a href=\"" + u + "\">Abrir o painel</a>\n<code>" + u + "</code>\n\n" +
		"Abre só no navegador da máquina que roda o finAi (na VPS, pelo túnel SSH; veja o guia)."
	if o.FixedToken {
		text += " O link é fixo: guarde nos favoritos."
	} else {
		text += " O link vale até o app reiniciar."
	}
	if o.File != nil {
		text += "\n\nLonge da máquina? Peça o painel em arquivo pelos botões abaixo."
	}
	return text
}
