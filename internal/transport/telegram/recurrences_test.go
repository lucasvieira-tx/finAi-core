package telegram

import (
	"strings"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

func TestParseRecurringArgs(t *testing.T) {
	loc, _ := time.LoadLocation("America/Sao_Paulo")
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, loc)
	in, err := parseRecurringArgs("1.500 aluguel todo dia 5 #aluguel @nubank", now, loc)
	if err != nil || in.Kind != app.KindExpense || in.AmountCents != 150000 || in.Description != "aluguel" ||
		in.CategoryTag != "aluguel" || in.AccountRef != "nubank" || in.Schedule.Label() != "todo dia 5" {
		t.Errorf("%+v %v", in, err)
	}
	in, err = parseRecurringArgs("receita 5000 salário", now, loc)
	if err != nil || in.Kind != app.KindIncome || in.Description != "salário" || in.Schedule.Label() != "todo dia 21" {
		t.Errorf("%+v %v", in, err)
	}
	for in, want := range map[string]string{
		"":                     "Quando:",
		"100":                  "Faltou a descrição",
		"100 aula toda semana": "",
		"100 tv 10x":           "não tem parcelas",
		"100 academia dia 40":  "Não entendi quando",
		"muito academia dia 4": "Não entendi o valor",
		"receita":              "Quando:",
	} {
		_, err := parseRecurringArgs(in, now, loc)
		switch {
		case want == "" && err != nil:
			t.Errorf("%q: %v", in, err)
		case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
			t.Errorf("%q: %v (quero %q)", in, err, want)
		}
	}
}

func TestRecurringCommands(t *testing.T) {
	b := newLedgerBot(t)
	mustContain(t, one(t, b.send(t, "/recorrentes")).Reply.Text, "Nenhuma recorrência ainda")
	mustContain(t, one(t, b.send(t, "/recorrente")).Reply.Text, "todo dia 5")
	mustContain(t, one(t, b.send(t, "/recorrente 100 x #naoexiste")).Reply.Text, "Não achei a categoria")
	r := one(t, b.send(t, "/recorrente 1500 aluguel #aluguel todo dia 5")).Reply.Text
	mustContain(t, r, "🔁 <b>Recorrência criada</b>", "💸 <b>aluguel</b> · R$ 1.500,00", "todo dia 5 · Moradia › Aluguel · @", "próxima 05/")
	one(t, b.send(t, "/recorrente receita 5000 salário #salario toda sexta"))

	list := one(t, b.send(t, "/recorrentes")).Reply
	mustContain(t, list.Text, "💸 <b>aluguel</b>", "💰 <b>salário</b>", "toda sexta")
	if len(list.Buttons) != 2 {
		t.Fatalf("botões: %+v", list.Buttons)
	}
	// a ordem é pela próxima data: descobre qual linha é o aluguel
	n := "1"
	if strings.Index(list.Text, "aluguel") > strings.Index(list.Text, "salário") {
		n = "2"
	}
	out := b.click(t, button(t, list, "⏸️ "+n))
	if len(out) != 2 || out[0].Kind != "edit" {
		t.Fatalf("pausar: %+v", out)
	}
	mustContain(t, out[0].Reply.Text, "⏸️ pausada")
	out = b.click(t, button(t, out[0].Reply, "▶️ "+n))
	mustContain(t, out[0].Reply.Text, "próxima 05/")
	mustContain(t, out[1].Text, "Retomada")

	conf := b.click(t, button(t, out[0].Reply, "🗑️ "+n))
	mustContain(t, conf[0].Reply.Text, "Excluir esta recorrência?", "continuam no extrato")
	back := b.click(t, button(t, conf[0].Reply, "Voltar"))
	mustContain(t, back[0].Reply.Text, "aluguel")
	conf = b.click(t, button(t, back[0].Reply, "🗑️ "+n))
	out = b.click(t, button(t, conf[0].Reply, "🗑️ Excluir"))
	if strings.Contains(out[0].Reply.Text, "aluguel") || out[1].Text != "Excluída" {
		t.Errorf("excluir: %+v", out)
	}
	// botão velho
	mustContain(t, b.click(t, button(t, conf[0].Reply, "🗑️ Excluir"))[0].Text, "não existe mais")
}

func TestRecurringJob(t *testing.T) {
	loc, _ := time.LoadLocation("America/Sao_Paulo")
	now := time.Date(2026, 3, 10, 10, 0, 0, 0, loc)
	b := newLedgerBotAt(t, func() time.Time { now = now.Add(time.Millisecond); return now })
	job := RecurringJob(b.d, b.l, loc, b.now)

	one(t, b.send(t, "/orcamento #moradia 1000"))
	one(t, b.send(t, "/recorrente 1500 aluguel #aluguel todo dia 11"))
	before := len(b.client.all())
	if err := job(t.Context(), now); err != nil || len(b.client.all()) != before {
		t.Fatalf("nada vence hoje: %v", err)
	}

	now = time.Date(2026, 3, 11, 8, 0, 0, 0, loc)
	if err := job(t.Context(), now); err != nil {
		t.Fatal(err)
	}
	out := b.client.all()[before:]
	if len(out) != 1 || out[0].Kind != "send" || out[0].ChatID != owner {
		t.Fatalf("cartão: %+v", out)
	}
	card := out[0].Reply
	mustContain(t, card.Text, "🔁 <b>Vence hoje. Foi pago?</b>", "aluguel", "R$ 1.500,00")
	button(t, card, "Não desta vez")
	// rodar de novo no mesmo dia não manda outro
	before = len(b.client.all())
	if err := job(t.Context(), now); err != nil || len(b.client.all()) != before {
		t.Errorf("duplicou: %v", err)
	}
	// confirmar registra e dispara o alerta do orçamento (150%)
	done := b.click(t, button(t, card, "Confirmar"))
	if len(done) != 3 {
		t.Fatalf("confirmar: %+v", done)
	}
	mustContain(t, done[2].Reply.Text, "🚨 <b>Moradia</b> estourou o orçamento")

	// bot parado até agosto: avisa as 2 puladas e manda 3 cartões (venceram em 11/06, 11/07 e hoje)
	now = time.Date(2026, 8, 11, 9, 0, 0, 0, loc)
	before = len(b.client.all())
	if err := job(t.Context(), now); err != nil {
		t.Fatal(err)
	}
	out = b.client.all()[before:]
	if len(out) != 4 {
		t.Fatalf("recuperação: %+v", out)
	}
	mustContain(t, out[0].Reply.Text, "⏭️ <b>aluguel</b>: 2 ocorrência(s)")
	mustContain(t, out[1].Reply.Text, "Venceu em 11/06. Foi pago?")
	mustContain(t, out[2].Reply.Text, "Venceu em 11/07. Foi pago?")
	mustContain(t, out[3].Reply.Text, "Vence hoje. Foi pago?")
	no := b.click(t, button(t, out[1].Reply, "Não desta vez"))
	mustContain(t, no[0].Reply.Text, "⏭️ <b>Não desta vez</b>")
}
