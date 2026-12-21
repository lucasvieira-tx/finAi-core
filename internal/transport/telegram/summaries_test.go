package telegram

import (
	"testing"
	"time"
)

func TestWeeklySummaryJob(t *testing.T) {
	loc, _ := time.LoadLocation("America/Sao_Paulo")
	now := time.Date(2026, 3, 1, 20, 0, 0, 0, loc) // domingo
	b := newLedgerBotAt(t, func() time.Time { now = now.Add(time.Millisecond); return now })
	job := WeeklySummaryJob(b.d, b.l, loc, b.now)

	run := func() sent {
		t.Helper()
		before := len(b.client.all())
		if err := job(t.Context(), now); err != nil {
			t.Fatal(err)
		}
		return one(t, b.client.all()[before:])
	}
	empty := run()
	mustContain(t, empty.Reply.Text, "🗓️ <b>Sua semana · 23/02 a 01/03</b>", "Semana tranquila")
	if len(empty.Reply.Buttons) != 0 {
		t.Errorf("semana vazia sem botão: %+v", empty.Reply.Buttons)
	}

	one(t, b.send(t, "/orcamento #transporte 35"))
	one(t, b.send(t, "/gasto 100 mercado <b> #mercado"))
	b.send(t, "/gasto 30 uber #appdetransporte")
	one(t, b.send(t, "/receita 500 freela"))
	one(t, b.send(t, "/recorrente 1500 aluguel #aluguel todo dia 5"))
	b.aiSays("expense", "20", "padaria", "restaurante")
	one(t, b.send(t, "gastei 20 na padaria")) // fica pendente

	s := run()
	mustContain(t, s.Reply.Text, "💸 Despesas: <b>R$ 130,00</b>", "💰 Receitas: <b>R$ 500,00</b>",
		"<b>Onde mais gastou</b>\n1. Alimentação — R$ 100,00\n2. Transporte — R$ 30,00",
		"🎯 <b>Orçamentos de março</b>\n🟡 Transporte — 86% (R$ 30,00 de R$ 35,00)",
		"⏳ 1 lançamento esperando confirmação.", "🔁 <b>Próximos 7 dias</b>\n05/03 💸 · aluguel R$ 1.500,00")
	list := b.click(t, button(t, s.Reply, "Lançamentos da semana"))[0]
	if list.Kind != "send" {
		t.Errorf("o resumo não pode ser trocado: %+v", list)
	}
	mustContain(t, list.Reply.Text, "mercado &lt;b&gt;", "uber", "freela")
}

func TestMonthlySummaryJob(t *testing.T) {
	loc, _ := time.LoadLocation("America/Sao_Paulo")
	now := time.Date(2026, 3, 10, 10, 0, 0, 0, loc)
	b := newLedgerBotAt(t, func() time.Time { now = now.Add(time.Millisecond); return now })
	job := MonthlySummaryJob(b.d, b.l, b.l, b.ai)

	one(t, b.send(t, "/orcamento #transporte 20"))
	one(t, b.send(t, "/orcamento #alimentacao 1000"))
	one(t, b.send(t, "/gasto 100 mercado #mercado"))
	b.send(t, "/gasto 30 uber #appdetransporte")

	now = time.Date(2026, 4, 1, 9, 0, 0, 0, loc)
	b.ai.out = map[string]any{"insights": []string{"Transporte passou do limite."}}
	before := len(b.client.all())
	if err := job(t.Context(), now); err != nil {
		t.Fatal(err)
	}
	out := b.client.all()[before:]
	if len(out) != 3 || out[0].ChatID != owner || photos(out) != 2 {
		t.Fatalf("texto + 2 gráficos: %+v", out)
	}
	mustContain(t, out[0].Reply.Text, "📊 <b>Relatório · março</b>", "💡 Insights",
		"🎯 <b>Orçamentos:</b> 1 de 2 dentro do limite", "🔴 Transporte: R$ 30,00 de R$ 20,00 (R$ 10,00 acima)")
}
