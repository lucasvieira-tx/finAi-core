package telegram

import (
	"strings"
	"testing"
)

func TestCardInstallmentsAndBills(t *testing.T) {
	b := newLedgerBot(t)
	mustContain(t, one(t, b.send(t, "/fatura")).Reply.Text, "ainda não tem cartão")
	b.newAccount(t, "Cartão de crédito", "Nubank", "5 12")

	r := one(t, b.send(t, "/gasto 3000 tv 10x @nubank"))
	mustContain(t, r.Reply.Text, "Despesa registrada", "<b>R$ 3.000,00</b> em 10x de R$ 300,00", "tv · Nubank", "1ª parcela na fatura que fecha")
	mustContain(t, one(t, b.send(t, "/gasto 10 a 2x 3x")).Reply.Text, "só um parcelamento")
	mustContain(t, one(t, b.send(t, "/receita 10 pix 2x")).Reply.Text, "Parcelamento só para despesas")

	// só a 1ª parcela (a de hoje) aparece no extrato e no saldo
	ext := one(t, b.send(t, "/extrato")).Reply.Text
	mustContain(t, ext, "R$ 300,00", "(1/10)")
	if strings.Contains(ext, "(2/10)") {
		t.Error("parcela futura no extrato")
	}
	mustContain(t, one(t, b.send(t, "/saldo")).Reply.Text, "💳 Nubank: <b>R$ 300,00</b> a pagar")

	fat := one(t, b.send(t, "/fatura"))
	mustContain(t, fat.Reply.Text, "💳 <b>Nubank</b> · fecha dia 5, vence dia 12", "Aberta", "Próxima", "R$ 300,00", "Nada a pagar")
	mustContain(t, one(t, b.send(t, "/fatura xp")).Reply.Text, "Não achei o cartão")
	mustContain(t, one(t, b.send(t, "/pagar")).Reply.Text, "Nada a pagar")

	// pagamento antecipado com valor explícito
	p := one(t, b.send(t, "/pagar nubank 100"))
	mustContain(t, p.Reply.Text, "Pagar <b>R$ 100,00</b> da fatura do <b>Nubank</b> com <b>Carteira</b>")
	mustContain(t, edited(t, b.click(t, button(t, p.Reply, "Não"))).Reply.Text, "nenhum pagamento")
	done := edited(t, b.click(t, button(t, p.Reply, "Pagar")))
	mustContain(t, done.Reply.Text, "Pagamento registrado", "Pagamento da fatura · Carteira → Nubank")
	mustContain(t, one(t, b.send(t, "/saldo")).Reply.Text, "💳 Nubank: <b>R$ 200,00</b> a pagar")

	// desfazer a compra parcelada leva o grupo inteiro
	b.click(t, button(t, done.Reply, "Desfazer"))
	out := b.click(t, button(t, r.Reply, "Desfazer"))
	mustContain(t, out[0].Reply.Text, "Desfeito")
	mustContain(t, one(t, b.send(t, "/fatura")).Reply.Text, "Próxima (fecha")
	if txt := one(t, b.send(t, "/fatura")).Reply.Text; strings.Contains(txt, "R$ 300,00") {
		t.Errorf("parcelas ficaram depois de desfazer:\n%s", txt)
	}
}

func TestCardPayChoice(t *testing.T) {
	b := newLedgerBot(t)
	b.newAccount(t, "Cartão de crédito", "Nubank", "5 12")
	b.newAccount(t, "Cartão de crédito", "Inter Black", "20 28")
	ch := one(t, b.send(t, "/pagar"))
	mustContain(t, ch.Reply.Text, "qual cartão")
	out := b.click(t, button(t, ch.Reply, "Inter Black"))
	mustContain(t, out[0].Reply.Text, "Nada a pagar", "/pagar interblack 500")
	mustContain(t, one(t, b.send(t, "/pagar inter 50 @nubank")).Reply.Text, "com <b>Nubank</b>")
	mustContain(t, one(t, b.send(t, "/pagar inter 50 @xp")).Reply.Text, "Não achei a conta")
}

func TestFreeTextInstallmentsCard(t *testing.T) {
	b := newLedgerBot(t)
	b.newAccount(t, "Cartão de crédito", "Nubank", "5 12")
	b.ai.out = map[string]any{"is_transaction": true, "kind": "expense", "amount": "3000", "description": "tv", "date": "", "category_tag": "", "account": "nubank", "installments": 10, "amount_per_installment": false}
	r := one(t, b.send(t, "tv 3000 em 10x no nubank"))
	mustContain(t, r.Reply.Text, "Confirma", "em 10x de R$ 300,00", "1ª parcela na fatura")
	ok := edited(t, b.click(t, button(t, r.Reply, "Confirmar")))
	mustContain(t, ok.Reply.Text, "em 10x de R$ 300,00")
	mustContain(t, one(t, b.send(t, "/saldo")).Reply.Text, "R$ 300,00</b> a pagar")
}
