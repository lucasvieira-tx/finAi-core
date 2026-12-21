package telegram

import (
	"strings"
	"testing"
)

// newCard cria um cartão pelos botões e devolve a mensagem final.
func (b *ledgerBot) newAccount(t *testing.T, typeLabel, name, days string) sent {
	t.Helper()
	home := one(t, b.send(t, "/contas"))
	types := edited(t, b.click(t, button(t, home.Reply, "Nova conta")))
	q := asked(t, b.click(t, button(t, types.Reply, typeLabel)))
	r := one(t, b.answer(t, name, q.MessageID))
	if days == "" {
		return r
	}
	if !r.Reply.ForceReply {
		t.Fatalf("esperava pergunta dos dias: %+v", r)
	}
	return one(t, b.answer(t, days, r.MessageID))
}

func TestAccountsCreateAndUse(t *testing.T) {
	b := newLedgerBot(t)
	mustContain(t, one(t, b.send(t, "/contas")).Reply.Text, "👛 Carteira <code>@carteira</code> · ⭐ padrão")

	inter := b.newAccount(t, "Conta corrente", "Banco Inter", "")
	mustContain(t, inter.Reply.Text, "Conta criada", "🏦 <b>Banco Inter</b> <code>@bancointer</code>", "Saldo inicial: R$ 0,00")

	q := asked(t, b.click(t, button(t, inter.Reply, "Saldo inicial")))
	again := one(t, b.answer(t, "muito", q.MessageID))
	mustContain(t, again.Reply.Text, "Não entendi o valor")
	mustContain(t, one(t, b.answer(t, "1.500,00", again.MessageID)).Reply.Text, "Saldo inicial de <b>Banco Inter</b>: R$ 1.500,00")

	// cartão: nome → dias (com erro no meio)
	home := one(t, b.send(t, "/contas"))
	types := edited(t, b.click(t, button(t, home.Reply, "Nova conta")))
	q = asked(t, b.click(t, button(t, types.Reply, "Cartão de crédito")))
	dup := one(t, b.answer(t, "carteira", q.MessageID))
	mustContain(t, dup.Reply.Text, "Já existe a conta <b>Carteira</b>")
	days := one(t, b.answer(t, "Nubank", dup.MessageID))
	mustContain(t, days.Reply.Text, "fechamento", "vencimento", "<b>Nubank</b>")
	bad := one(t, b.answer(t, "dia 5", days.MessageID))
	mustContain(t, bad.Reply.Text, "Mande os dois dias")
	bad = one(t, b.answer(t, "40 12", bad.MessageID))
	mustContain(t, bad.Reply.Text, "entre 1 e 31")
	card := one(t, b.answer(t, "fecha 5, vence 12", bad.MessageID))
	mustContain(t, card.Reply.Text, "Cartão criado", "💳 <b>Nubank</b> <code>@nubank</code>", "Fecha dia 5 · vence dia 12")

	// uso
	mustContain(t, one(t, b.send(t, "/gasto 45,90 ifood @nubank")).Reply.Text, "ifood · Nubank")
	mustContain(t, one(t, b.send(t, "/gasto 10 pão @nu")).Reply.Text, "pão · Nubank")
	mustContain(t, one(t, b.send(t, "/gasto 10 pão @xp")).Reply.Text, "Não achei a conta <code>@xp</code>", "@carteira @bancointer @nubank")
	mustContain(t, one(t, b.send(t, "/receita 100 pix @banco")).Reply.Text, "Banco Inter")

	tr := one(t, b.send(t, "/transferir 500 de @banco para nubank pagamento fatura"))
	mustContain(t, tr.Reply.Text, "Transferência registrada", "🔁 <b>R$ 500,00</b> · Transferência", "pagamento fatura · Banco Inter → Nubank")
	mustContain(t, one(t, b.send(t, "/transferir 500 nubank")).Reply.Text, "Uso:")
	mustContain(t, one(t, b.send(t, "/transferir 5 nubank nu")).Reply.Text, "mesma conta")
	mustContain(t, one(t, b.send(t, "/transferir")).Reply.Text, "Uso:")

	saldo := one(t, b.send(t, "/saldo")).Reply.Text
	// Inter: 1500 + 100 - 500 = 1100; Carteira 0; total 1100; Nubank: -55,90 + 500 = 444,10 de crédito
	mustContain(t, saldo, "🏦 Banco Inter: <b>R$ 1.100,00</b>", "Total: <b>R$ 1.100,00</b>", "<b>Cartões</b>", "💳 Nubank: R$ 444,10 de crédito")
	if strings.Contains(saldo, "🏦 Nubank") {
		t.Error("cartão listado entre as contas")
	}
	mustContain(t, one(t, b.send(t, "/extrato")).Reply.Text, "🔁 R$ 500,00 · Transferência — pagamento fatura")

	// desfazer a transferência
	out := b.click(t, button(t, tr.Reply, "Desfazer"))
	mustContain(t, out[0].Reply.Text, "Desfeito")
	mustContain(t, one(t, b.send(t, "/saldo")).Reply.Text, "💳 Nubank: <b>R$ 55,90</b> a pagar")
}

func TestAccountsManage(t *testing.T) {
	b := newLedgerBot(t)
	card := b.newAccount(t, "Cartão de crédito", "Nubank", "5 12")
	inter := b.newAccount(t, "Conta corrente", "Inter", "")

	// renomear e dias
	q := asked(t, b.click(t, button(t, inter.Reply, "Renomear")))
	mustContain(t, one(t, b.answer(t, "Banco Inter", q.MessageID)).Reply.Text, "Renomeada para <b>Banco Inter</b>", "@bancointer")
	q = asked(t, b.click(t, button(t, card.Reply, "Fechamento e vencimento")))
	mustContain(t, one(t, b.answer(t, "28 5", q.MessageID)).Reply.Text, "Dias atualizados", "Fecha dia 28 · vence dia 5")

	// padrão
	carteiraMenu := func() sent {
		home := one(t, b.send(t, "/contas"))
		return edited(t, b.click(t, button(t, home.Reply, "Carteira")))
	}
	cm := carteiraMenu()
	mustContain(t, cm.Reply.Text, "⭐ padrão", "Lançamentos sem <code>@conta</code> vão para ela")
	for _, row := range cm.Reply.Buttons {
		for _, btn := range row {
			if strings.Contains(btn.Text, "Arquivar") || strings.Contains(btn.Text, "padrão") {
				t.Errorf("padrão com botão %q", btn.Text)
			}
		}
	}
	out := b.click(t, button(t, inter.Reply, "Tornar padrão"))
	if len(out) != 2 || out[1].Kind != "answer" || !strings.Contains(out[1].Text, "agora é a conta padrão") {
		t.Fatalf("tornar padrão: %+v", out)
	}
	mustContain(t, one(t, b.send(t, "/gasto 10 x")).Reply.Text, "x · Banco Inter")
	mustContain(t, one(t, b.send(t, "/contas")).Reply.Text, "Banco Inter <code>@bancointer</code> · ⭐ padrão")

	// arquivar a carteira (agora não é padrão)
	cm = carteiraMenu()
	conf := edited(t, b.click(t, button(t, cm.Reply, "Arquivar")))
	mustContain(t, conf.Reply.Text, "Arquivar <b>Carteira</b>?")
	mustContain(t, edited(t, b.click(t, button(t, conf.Reply, "Sim, arquivar"))).Reply.Text, "<b>Carteira</b> arquivada")
	if strings.Contains(one(t, b.send(t, "/saldo")).Reply.Text, "Carteira") {
		t.Error("arquivada no /saldo")
	}
	mustContain(t, one(t, b.click(t, button(t, cm.Reply, "Renomear"))).Text, "não existe mais")
	// a padrão não pode ser arquivada nem por botão forjado
	id := strings.TrimPrefix(button(t, inter.Reply, "Renomear"), "acc:ren:")
	mustContain(t, one(t, b.click(t, "acc:arcok:"+id)).Text, "padrão não pode ser arquivada")
	mustContain(t, one(t, b.click(t, "acc:type:bitcoin")).Text, "não está mais disponível")
}

func TestFreeTextAccount(t *testing.T) {
	b := newLedgerBot(t)
	b.aiSays("expense", "45,90", "ifood", "delivery")
	card := one(t, b.send(t, "ifood 45,90"))
	for _, row := range card.Reply.Buttons {
		for _, btn := range row {
			if strings.Contains(btn.Text, "Conta") {
				t.Error("com uma conta só, o botão Conta não deveria aparecer")
			}
		}
	}

	b.newAccount(t, "Cartão de crédito", "Nubank", "5 12")
	b.aiSays("expense", "45,90", "ifood", "delivery")
	b.ai.out["account"] = "nubank"
	card = one(t, b.send(t, "ifood 45,90 no nubank"))
	mustContain(t, card.Reply.Text, "ifood · Nubank")

	pick := edited(t, b.click(t, button(t, card.Reply, "Conta")))
	mustContain(t, pick.Reply.Text, "Escolha a conta")
	button(t, pick.Reply, "✓ 💳 Nubank")
	back := edited(t, b.click(t, button(t, pick.Reply, "Carteira")))
	mustContain(t, back.Reply.Text, "Confirma este lançamento?", "ifood · Carteira")
	mustContain(t, edited(t, b.click(t, button(t, pick.Reply, "Voltar"))).Reply.Text, "Confirma este lançamento?")

	b.click(t, button(t, card.Reply, "Confirmar"))
	mustContain(t, one(t, b.click(t, button(t, pick.Reply, "Nubank"))).Text, "já foi confirmado")
}
