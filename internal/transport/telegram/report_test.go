package telegram

import (
	"bytes"
	"strings"
	"testing"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
)

func photos(out []sent) int {
	n := 0
	for _, s := range out {
		if s.Kind == "photo" && s.Photo.MIME == "image/png" && bytes.HasPrefix(s.Photo.Data, []byte("\x89PNG")) {
			n++
		}
	}
	return n
}

func TestReportCommand(t *testing.T) {
	b := newLedgerBot(t)

	// mês vazio: sem IA e sem gráficos
	b.ai.err = ai.ErrUnavailable
	r := one(t, b.send(t, "/relatorio")).Reply
	mustContain(t, r.Text, "📊 <b>Relatório · ", "Nenhuma receita ou despesa")
	mustContain(t, one(t, b.send(t, "/relatorio 7d")).Reply.Text, "O relatório é de um mês")
	mustContain(t, one(t, b.send(t, "/relatorio xyz")).Reply.Text, "O relatório é de um mês")

	for _, cmd := range []string{"/gasto 45,90 ifood #delivery", "/gasto 100 mercado <b> #mercado", "/gasto 30 uber #appdetransporte", "/receita 5000 salário #salario"} {
		one(t, b.send(t, cmd))
	}
	b.ai.err = nil
	b.ai.out = map[string]any{"insights": []string{"Alimentação foi 83% das despesas.", "Sobrou <muito>."}}
	out := b.send(t, "/relatorio mês")
	if len(out) != 3 || out[0].Kind != "send" || photos(out) != 2 {
		t.Fatalf("esperava texto + 2 gráficos: %+v", out)
	}
	mustContain(t, out[0].Reply.Text, "💰 Receitas: <b>R$ 5.000,00</b>", "💸 Despesas: <b>R$ 175,90</b>",
		"🟰 Saldo: <b>R$ 4.824,10</b>", "1. Alimentação — R$ 145,90 · 83% · nova", "<b>Maiores gastos</b>",
		"1. R$ 100,00 — mercado &lt;b&gt; · Alimentação › Mercado", "💡 Insights", "• Sobrou &lt;muito&gt;.")
	if b.ai.last.Purpose != ai.PurposeInsights || strings.Contains(b.ai.last.User, "ifood") {
		t.Errorf("IA: %q %q", b.ai.last.Purpose, b.ai.last.User)
	}

	// sem IA: aviso curto, o resto sai
	b.ai.err = ai.ErrBudgetExceeded
	out = b.send(t, "/relatorio")
	mustContain(t, out[0].Reply.Text, "teto mensal da IA", "Despesas por categoria")
	if photos(out) != 2 {
		t.Errorf("gráficos: %+v", out)
	}

	// botão no /gastos do mês (sem filtro); com filtro, não
	g := one(t, b.send(t, "/gastos")).Reply
	rel := button(t, g, "Relatório")
	if !strings.HasPrefix(rel, "rel:") || len(rel) != 8 {
		t.Errorf("botão: %q", rel)
	}
	for _, row := range one(t, b.send(t, "/gastos #alimentacao")).Reply.Buttons {
		for _, btn := range row {
			if strings.Contains(btn.Text, "Relatório") {
				t.Error("com filtro não tem relatório")
			}
		}
	}
	out = b.click(t, rel)
	if out[0].Kind != "answer" || out[0].Text != "Gerando o relatório…" || photos(out) != 2 {
		t.Errorf("clique: %+v", out)
	}
	mustContain(t, b.click(t, "rel:9913")[0].Text, "Botão inválido")
	mustContain(t, b.click(t, "rel:9912")[0].Text, "ainda não começou")
}
