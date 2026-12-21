package telegram

import (
	"strconv"
	"strings"
	"testing"
)

func TestBudgetCommands(t *testing.T) {
	b := newLedgerBot(t)
	mustContain(t, one(t, b.send(t, "/orcamentos")).Reply.Text, "🎯 <b>Orçamentos · ", "Nenhum orçamento ainda")
	mustContain(t, one(t, b.send(t, "/orcamento")).Reply.Text, "/orcamento #alimentacao 1500")
	mustContain(t, one(t, b.send(t, "/orcamento #alimentacao muito")).Reply.Text, "Valor inválido")
	mustContain(t, one(t, b.send(t, "/orcamento #naoexiste 100")).Reply.Text, "Não achei a categoria")
	mustContain(t, one(t, b.send(t, "/orcamento #alimentacao 0")).Reply.Text, "não tem orçamento")
	mustContain(t, one(t, b.send(t, "/orcamento 100 #alimentacao")).Reply.Text, "🎯 Orçamento de <b>Alimentação</b>: R$ 100,00 por mês", "R$ 0,00 (0%)")

	// 70%: sem alerta; 85%: alerta de 80% junto com a confirmação
	if out := b.send(t, "/gasto 70 ifood #delivery"); len(out) != 1 {
		t.Fatalf("sem alerta: %+v", out)
	}
	out := b.send(t, "/gasto 15 padaria #restaurante")
	if len(out) != 2 {
		t.Fatalf("esperava confirmação + alerta: %+v", out)
	}
	mustContain(t, out[1].Reply.Text, "⚠️ <b>Alimentação</b> chegou a 85% do orçamento: R$ 85,00 de R$ 100,00 (restam R$ 15,00)")

	// texto livre: o alerta de 100% sai depois do ✅
	b.aiSays("expense", "20", "mercado", "mercado")
	card := one(t, b.send(t, "gastei 20 no mercado"))
	out = b.click(t, button(t, card.Reply, "Confirmar"))
	if len(out) != 3 || out[2].Kind != "send" {
		t.Fatalf("confirmar: %+v", out)
	}
	mustContain(t, out[2].Reply.Text, "🚨 <b>Alimentação</b> estourou o orçamento: R$ 105,00 de R$ 100,00 (R$ 5,00 acima)")
	if out := b.send(t, "/gasto 1 bala #restaurante"); len(out) != 1 {
		t.Errorf("100%% já avisado: %+v", out)
	}

	r := one(t, b.send(t, "/orcamentos")).Reply.Text
	mustContain(t, r, "🔴 <b>Alimentação</b> — 106%", "▓▓▓▓▓▓▓▓▓▓ R$ 106,00 de R$ 100,00 · R$ 6,00 acima")
	mustContain(t, one(t, b.send(t, "/orcamentos 7d")).Reply.Text, "por mês")
	mustContain(t, one(t, b.send(t, "/orcamento #alimentacao remover")).Reply.Text, "removido")
	if r := one(t, b.send(t, "/orcamentos")).Reply.Text; !strings.Contains(r, "Nenhum orçamento") {
		t.Errorf("depois de remover: %q", r)
	}
}

func TestBudgetAlertOnEdit(t *testing.T) {
	b := newLedgerBot(t)
	one(t, b.send(t, "/orcamento #transporte 100"))
	r := one(t, b.send(t, "/gasto 10 uber #appdetransporte"))
	menu := edited(t, b.click(t, button(t, r.Reply, "Editar")))
	q := asked(t, b.click(t, button(t, menu.Reply, "Valor")))
	out := b.answer(t, "95", q.MessageID)
	if len(out) != 2 {
		t.Fatalf("menu + alerta: %+v", out)
	}
	mustContain(t, out[1].Reply.Text, "⚠️ <b>Transporte</b> chegou a 95%")
}

func TestBudgetHelpers(t *testing.T) {
	if bar(0) != "░░░░░░░░░░" || bar(55) != "▓▓▓▓▓░░░░░" || bar(250) != "▓▓▓▓▓▓▓▓▓▓" {
		t.Error("bar")
	}
	for in, want := range map[string]string{"#mercado 1.500,00": "mercado/150000", "300 #lazer": "lazer/30000", "#x 0": "x/0"} {
		tag, cents, err := parseBudgetArgs(in)
		if err != nil || tag+"/"+strconv.FormatInt(cents, 10) != want {
			t.Errorf("%q → %q %d %v", in, tag, cents, err)
		}
	}
}
