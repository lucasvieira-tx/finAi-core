package telegram

import (
	"strings"
	"testing"
	"time"
)

func TestEditConfirmedByButtons(t *testing.T) {
	b := newLedgerBot(t)
	b.newAccount(t, "Conta corrente", "Inter", "")
	r := one(t, b.send(t, "/gasto 45,90 ifood #delivery"))
	if len(r.Reply.Buttons[0]) != 2 {
		t.Fatalf("botões: %+v", r.Reply.Buttons)
	}
	menu := edited(t, b.click(t, button(t, r.Reply, "Editar")))
	mustContain(t, menu.Reply.Text, "Editar deste lançamento", "R$ 45,90")

	// valor por resposta (com erro no meio)
	q := asked(t, b.click(t, button(t, menu.Reply, "Valor")))
	mustContain(t, q.Reply.Text, "Novo valor deste lançamento (agora R$ 45,90)")
	again := one(t, b.answer(t, "muito", q.MessageID))
	mustContain(t, again.Reply.Text, "Não entendi o valor")
	m2 := one(t, b.answer(t, "50", again.MessageID))
	mustContain(t, m2.Reply.Text, "✅ Valor alterado", "<b>R$ 50,00</b>")

	// descrição e apagar descrição
	q = asked(t, b.click(t, button(t, m2.Reply, "Descrição")))
	m3 := one(t, b.answer(t, "ifood <jantar>", q.MessageID))
	mustContain(t, m3.Reply.Text, "Descrição alterada", "ifood &lt;jantar&gt;")

	// data
	q = asked(t, b.click(t, button(t, m3.Reply, "Data")))
	bad := one(t, b.answer(t, "31/02", q.MessageID))
	mustContain(t, bad.Reply.Text, "Não entendi a data")
	m4 := one(t, b.answer(t, "ontem", bad.MessageID))
	mustContain(t, m4.Reply.Text, "Data alterada", "ontem")

	// categoria e conta por botões
	cats := edited(t, b.click(t, button(t, m4.Reply, "Categoria")))
	lazer := edited(t, b.click(t, button(t, cats.Reply, "Lazer")))
	mustContain(t, lazer.Reply.Text, "Lazer")
	accs := edited(t, b.click(t, button(t, lazer.Reply, "Conta")))
	m5 := edited(t, b.click(t, button(t, accs.Reply, "Inter")))
	mustContain(t, m5.Reply.Text, "Lazer", "Inter")
	done := edited(t, b.click(t, button(t, m5.Reply, "Pronto")))
	mustContain(t, done.Reply.Text, "<b>R$ 50,00</b> · Lazer", "ifood &lt;jantar&gt; · Inter · ontem")
	mustContain(t, one(t, b.send(t, "/saldo")).Reply.Text, "🏦 Inter: <b>-R$ 50,00</b>")

	// excluir
	menu = edited(t, b.click(t, button(t, done.Reply, "Editar")))
	del := edited(t, b.click(t, button(t, menu.Reply, "Excluir")))
	mustContain(t, edited(t, b.click(t, button(t, del.Reply, "Voltar"))).Reply.Text, "Editar deste lançamento")
	gone := edited(t, b.click(t, button(t, del.Reply, "Sim, excluir")))
	mustContain(t, gone.Reply.Text, "Excluído", "<s>")
	mustContain(t, one(t, b.send(t, "/extrato")).Reply.Text, "Nenhum lançamento")
	out := b.click(t, button(t, menu.Reply, "Valor"))
	if out[0].Kind != "answer" || !strings.Contains(out[0].Text, "excluído") {
		t.Fatalf("botão de lançamento excluído: %+v", out)
	}
}

func TestEditInstallmentScope(t *testing.T) {
	b := newLedgerBot(t)
	b.newAccount(t, "Cartão de crédito", "Nubank", "5 12")
	r := one(t, b.send(t, "/gasto 400 tv 4x @nubank"))
	sc := edited(t, b.click(t, button(t, r.Reply, "Editar")))
	mustContain(t, sc.Reply.Text, "Editar a parcela 1 de 4", "<b>R$ 100,00</b> (1/4)")
	menu := edited(t, b.click(t, button(t, sc.Reply, "Esta e as próximas")))
	mustContain(t, menu.Reply.Text, "Editar desta parcela e das próximas")
	q := asked(t, b.click(t, button(t, menu.Reply, "Valor")))
	mustContain(t, one(t, b.answer(t, "120", q.MessageID)).Reply.Text, "<b>R$ 120,00</b> (1/4)")
	mustContain(t, one(t, b.send(t, "/fatura")).Reply.Text, "R$ 120,00")

	// pelo /extrato: escolha numerada → "só esta" → excluir
	ext := one(t, b.send(t, "/extrato"))
	mustContain(t, ext.Reply.Text, "1. <code>")
	pick := edited(t, b.click(t, button(t, ext.Reply, "Editar ou excluir")))
	mustContain(t, pick.Reply.Text, "Qual lançamento")
	sc = edited(t, b.click(t, button(t, pick.Reply, "✏️ 1")))
	menu = edited(t, b.click(t, button(t, sc.Reply, "Só esta parcela")))
	del := edited(t, b.click(t, button(t, menu.Reply, "Excluir")))
	mustContain(t, edited(t, b.click(t, button(t, del.Reply, "Sim, excluir"))).Reply.Text, "Excluído</b> (só desta parcela)")
	mustContain(t, one(t, b.send(t, "/saldo")).Reply.Text, "nada a pagar")
	back := edited(t, b.click(t, button(t, pick.Reply, "Voltar")))
	mustContain(t, back.Reply.Text, "Nenhum lançamento")
}

func TestEditPendingAndTransfer(t *testing.T) {
	b := newLedgerBot(t)
	b.newAccount(t, "Conta corrente", "Inter", "")
	b.aiSays("expense", "10", "pão", "")
	p := one(t, b.send(t, "comprei pão por 10"))
	id := strings.TrimPrefix(button(t, p.Reply, "Confirmar"), "lanc:ok:")
	out := b.click(t, "ed:m:"+id)
	if !strings.Contains(out[0].Text, "pendente") {
		t.Fatalf("pendente: %+v", out)
	}

	tr := one(t, b.send(t, "/transferir 50 carteira inter"))
	menu := edited(t, b.click(t, button(t, tr.Reply, "Editar")))
	for _, row := range menu.Reply.Buttons {
		for _, btn := range row {
			if strings.Contains(btn.Text, "Categoria") || strings.Contains(btn.Text, "Conta") {
				t.Errorf("transferência com %q", btn.Text)
			}
		}
	}
}

func TestParseDay(t *testing.T) {
	sp, _ := time.LoadLocation("America/Sao_Paulo")
	now := time.Date(2026, 1, 3, 15, 0, 0, 0, sp)
	cases := map[string]string{
		"hoje": "2026-01-03", "Ontem": "2026-01-02", "anteontem": "2026-01-01",
		"02/01": "2026-01-02", "28/12": "2025-12-28", "5/1/25": "2025-01-05", "29/02/2028": "2028-02-29",
	}
	for in, want := range cases {
		got, err := parseDay(in, now, sp)
		if err != nil || got.Format("2006-01-02") != want {
			t.Errorf("%q: %v %v, quer %s", in, got, err, want)
		}
	}
	for _, in := range []string{"", "31/02", "1/13", "amanhã", "1/1/123"} {
		if _, err := parseDay(in, now, sp); err == nil {
			t.Errorf("%q deveria falhar", in)
		}
	}
}
