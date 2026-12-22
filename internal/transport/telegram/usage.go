package telegram

import (
	"context"
	"fmt"
	"html"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
)

// UsageSource fornece o consumo de IA do mês (implementado por *ai.Client).
type UsageSource interface {
	MonthUsage(ctx context.Context) (ai.Usage, error)
}

var monthsPT = [...]string{"janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho",
	"agosto", "setembro", "outubro", "novembro", "dezembro"}

// RegisterUsage registra o /uso (consumo da IA no mês).
func RegisterUsage(d *Dispatcher, src UsageSource) {
	d.HandleCommand(Command{
		Name:        "uso",
		Description: "Consumo da IA no mês",
		Handler: func(ctx context.Context, c *Ctx) error {
			u, err := src.MonthUsage(ctx)
			if err != nil {
				return err
			}
			return c.Reply(ctx, Reply{Text: usageText(u)})
		},
	})
}

func usageText(u ai.Usage) string {
	month := monthsPT[u.MonthStart.Month()-1]
	text := fmt.Sprintf("🤖 <b>IA em %s</b>\n%d %s · %s de %s", month, u.Calls, plural(u.Calls, "chamada", "chamadas"),
		ai.FormatUSD(u.CostMicro), ai.FormatUSD(u.BudgetMicro))
	if u.BudgetMicro > 0 {
		text += fmt.Sprintf(" (%d%%)", u.CostMicro*100/u.BudgetMicro)
	}
	for _, p := range u.ByPurpose {
		text += fmt.Sprintf("\n• %s: %d · %s", purposeLabel(p.Purpose), p.Calls, ai.FormatUSD(p.CostMicro))
	}
	switch {
	case !u.Enabled:
		text += "\n\nA IA está <b>desligada</b>. Para ligar, configure <code>OPENAI_API_KEY</code> (veja o guia de deploy)."
	case u.CostMicro >= u.BudgetMicro:
		next := u.MonthStart.AddDate(0, 1, 0)
		text += fmt.Sprintf("\n\n⚠️ Teto atingido: a IA fica pausada até %s. Os comandos continuam funcionando.", dayMonth(next))
	}
	return text
}

// purposeLabels traduz a finalidade gravada em ai_calls.
var purposeLabels = map[string]string{
	"extract_transaction": "texto",
	ai.PurposeTranscribe:  "áudio",
	ai.PurposeReadReceipt: "comprovantes",
	ai.PurposeInsights:    "relatórios",
	ai.PurposeImport:      "importação de extratos",
}

func purposeLabel(p string) string {
	if l, ok := purposeLabels[p]; ok {
		return l
	}
	return html.EscapeString(p)
}

func plural(n int64, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// dayMonth: "1º de janeiro".
func dayMonth(t time.Time) string {
	day := fmt.Sprintf("%d", t.Day())
	if t.Day() == 1 {
		day = "1º"
	}
	return day + " de " + monthsPT[t.Month()-1]
}
