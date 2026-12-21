package telegram

import (
	"strings"
	"testing"
	"time"
)

func (b *ledgerBot) aiAsks(metric, kind, tag, text string) {
	today := time.Now().Format("2006-01-02")
	first := time.Now().Format("2006-01") + "-01"
	b.ai.err = nil
	b.ai.out = map[string]any{
		"intent": "question", "is_transaction": false, "kind": "expense", "amount": "", "date": "", "description": "",
		"category_tag": "", "account": "", "installments": 1, "amount_per_installment": false,
		"query": map[string]any{"metric": metric, "kind": kind, "from": first, "to": today, "category_tag": tag, "account": "", "text": text},
	}
}

func TestQuestionAnswers(t *testing.T) {
	b := newLedgerBot(t)
	for _, cmd := range []string{"/gasto 30 Uber centro #appdetransporte", "/gasto 12 uber volta #appdetransporte", "/gasto 100 mercado #mercado"} {
		one(t, b.send(t, cmd))
	}

	b.aiAsks("total", "expense", "", "uber")
	r := one(t, b.send(t, "quanto gastei com uber esse mês?")).Reply
	mustContain(t, r.Text, "🔎 💸 <b>Gastos · ", "🔎 “uber”", "<b>R$ 42,00</b> em 2 lançamentos")
	if strings.Contains(r.Text, "Confirma") {
		t.Error("pergunta virou lançamento")
	}
	ex := edited(t, b.click(t, button(t, r, "Lançamentos")))
	mustContain(t, ex.Reply.Text, "Uber centro", "uber volta")

	// lista: responde com o extrato filtrado
	b.aiAsks("list", "expense", "alimentacao", "")
	mustContain(t, one(t, b.send(t, "quais foram meus gastos com alimentação?")).Reply.Text, "🔎 <b>Extrato</b>", "🏷️ Alimentação", "mercado")

	// categoria que não existe: avisa e mostra tudo
	b.aiAsks("total", "expense", "viagem", "")
	mustContain(t, one(t, b.send(t, "quanto gastei com viagem?")).Reply.Text, "⚠️ não achei a categoria #viagem, mostrei todas", "R$ 142,00")

	// por voz
	b.client.addFile("v1", []byte("OggS"))
	b.tr.text = "quanto gastei com uber?"
	b.aiAsks("total", "expense", "", "uber")
	mustContain(t, one(t, b.voice(t, "v1", 3)).Reply.Text, "🎙️ <i>“quanto gastei com uber?”</i>", "🔎 💸", "R$ 42,00")

	// "other" continua com a mensagem de sempre
	b.aiAsks("total", "expense", "", "")
	b.ai.out["intent"] = "other"
	mustContain(t, one(t, b.send(t, "bom dia")).Reply.Text, "Não entendi isso como um gasto")
}
