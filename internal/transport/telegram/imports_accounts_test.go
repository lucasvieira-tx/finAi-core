package telegram

import (
	"strings"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

func TestImportTransfersAndBalanceFlow(t *testing.T) {
	b := newLedgerBot(t)
	day := time.Now().In(b.loc).AddDate(0, 0, -3)
	b.withImports(t, &statementAI{day: day})
	dm := day.Format("02/01")

	if _, err := b.l.CreateAccount(t.Context(), app.NewAccount{Type: app.AccountChecking, Name: "Nubank"}); err != nil {
		t.Fatal(err)
	}
	// o outro lado da TED já está no bot, na Nubank, no mesmo dia
	one(t, b.send(t, "/receita 500 ted recebida @nubank"))
	if _, err := b.store.Pool.Exec(t.Context(), "UPDATE transactions SET occurred_at = $1", day); err != nil {
		t.Fatal(err)
	}

	pdf := extratoPDF(t, [][3]string{
		{dm, "TED ENVIADA", "-500,00"},
		{dm, "PIX ENVIADO JOÃO LUCAS VIEIRA", "-150,00"},
		{dm, "IFOOD", "-89,90"},
		{dm, "SALDO FINAL", "1.000,00"},
	})
	prev := one(t, b.file(t, "f1", "a.pdf", "application/pdf", "@carteira", pdf))
	out := b.click(t, button(t, prev.Reply, "Categorizar"))
	sum := out[len(out)-1]
	mustContain(t, sum.Reply.Text, "3 lançamentos", "🔄 2 linhas parecem transferências entre suas contas",
		"💰 Saldo final do extrato: R$ 1.000,00 em "+dm)

	tr := edited(t, b.click(t, button(t, sum.Reply, "Transferências (2)")))
	mustContain(t, tr.Reply.Text, "1. "+dm+" · R$ 500,00 · TED ENVIADA → @nubank (mesmo valor em Nubank)",
		"2. "+dm+" · R$ 150,00 · PIX ENVIADO JOÃO LUCAS VIEIRA → escolher a conta (seu nome)")

	// 1: aceita direto (a conta já é conhecida)
	out = b.click(t, button(t, tr.Reply, "🔄 1"))
	if kinds(out) != "edit,answer" || !strings.Contains(out[1].Text, "Virou transferência") {
		t.Fatalf("aceitar: %s %+v", kinds(out), out)
	}
	tr = out[0]
	mustContain(t, tr.Reply.Text, "✅ "+dm+" · R$ 500,00 · @carteira → @nubank · reaproveita o que já estava no bot")

	// 2: escolhe a conta, depois desfaz
	pick := edited(t, b.click(t, button(t, tr.Reply, "🔄 1")))
	mustContain(t, pick.Reply.Text, "Para qual conta foi?")
	if strings.Contains(pick.Reply.Text+buttonsText(pick.Reply), "@carteira") {
		t.Errorf("a própria conta na escolha: %+v", pick.Reply.Buttons)
	}
	tr = edited(t, b.click(t, button(t, pick.Reply, "@nubank")))
	mustContain(t, tr.Reply.Text, "✅ "+dm+" · R$ 150,00 · @carteira → @nubank")
	tr = edited(t, b.click(t, button(t, tr.Reply, "↩️ 2")))
	mustContain(t, tr.Reply.Text, "PIX ENVIADO JOÃO LUCAS VIEIRA → escolher a conta")

	sum = edited(t, b.click(t, button(t, tr.Reply, "Resumo")))
	mustContain(t, sum.Reply.Text, "saídas R$ 239,90", "🔄 Transferências entre suas contas · 1 · R$ 500,00")

	// confirmar: o saldo do bot é comparado com o do extrato
	ok := edited(t, b.click(t, button(t, sum.Reply, "Importar tudo")))
	mustContain(t, ok.Reply.Text, "3 lançamentos importados", "💰 O saldo final do extrato em", "é <b>R$ 1.000,00</b>; no bot, <b>-R$ 739,90</b>",
		"de R$ 0,00 para R$ 1.739,90")
	adj := edited(t, b.click(t, button(t, ok.Reply, "Ajustar o saldo inicial")))
	mustContain(t, adj.Reply.Text, "Saldo inicial de Carteira ajustado</b> para R$ 1.739,90", "igual ao extrato")
	bal := one(t, b.send(t, "/saldo")).Reply.Text
	mustContain(t, bal, "R$ 1.000,00", "R$ 500,00") // Carteira bate; Nubank só a transferência (a TED à mão saiu)
	mustContain(t, edited(t, b.click(t, button(t, ok.Reply, "Ajustar o saldo inicial"))).Reply.Text, "já bate com o extrato")
}

func buttonsText(r Reply) string {
	var b strings.Builder
	for _, row := range r.Buttons {
		for _, btn := range row {
			b.WriteString(btn.Text + " ")
		}
	}
	return b.String()
}
