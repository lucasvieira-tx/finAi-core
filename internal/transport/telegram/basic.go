package telegram

import (
	"context"
	"fmt"
	"html"
	"strings"
)

// RegisterBasic registra /start e /ajuda. A lista de comandos é lida na hora da mensagem,
// então a ordem de registro não importa.
func RegisterBasic(d *Dispatcher, version string) {
	help := func(ctx context.Context, c *Ctx) error {
		return c.Reply(ctx, Reply{Text: helpText(d.Commands(), d.textHint)})
	}
	d.HandleCommand(Command{
		Name:        "start",
		Description: "Começar",
		Handler: func(ctx context.Context, c *Ctx) error {
			text := fmt.Sprintf("👋 Olá! Sou o <b>finAi</b> (v%s), seu assistente financeiro.\n\n", html.EscapeString(version)) +
				helpText(d.Commands(), d.textHint)
			return c.Reply(ctx, Reply{Text: text})
		},
	})
	d.HandleCommand(Command{Name: "ajuda", Description: "Lista os comandos", Handler: help})
}

func helpText(cmds []Command, textHint string) string {
	var b strings.Builder
	if textHint != "" {
		b.WriteString(textHint + "\n\n")
	}
	b.WriteString("<b>Comandos</b>\n")
	for _, c := range cmds {
		if c.Name == "start" {
			continue
		}
		fmt.Fprintf(&b, "/%s — %s", c.Name, html.EscapeString(c.Description))
		if c.Usage != "" {
			fmt.Fprintf(&b, "\n   <code>%s</code>", html.EscapeString(c.Usage))
		}
		b.WriteString("\n")
	}
	return b.String()
}
