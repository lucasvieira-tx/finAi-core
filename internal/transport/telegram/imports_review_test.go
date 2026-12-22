package telegram

import (
	"strings"
	"testing"
	"time"
)

func TestImportReviewFlow(t *testing.T) {
	b := newLedgerBot(t)
	day := time.Now().In(b.loc).AddDate(0, 0, -3)
	b.withImports(t, &statementAI{day: day})
	dm := day.Format("02/01")

	// já no bot: um Uber igual ao do extrato
	one(t, b.send(t, "/gasto 23,10 uber"))
	// o /gasto é de hoje: muda a data para o dia do extrato
	if _, err := b.store.Pool.Exec(t.Context(), "UPDATE transactions SET occurred_at = $1", day); err != nil {
		t.Fatal(err)
	}

	rows := [][3]string{{dm, "UBER *TRIP", "-23,10"}}
	for i := range 10 {
		rows = append(rows, [3]string{dm, "PIX ENVIADO MARIA " + strings.Repeat("A", i+1), "-10,00"})
	}
	pdf := extratoPDF(t, rows)
	prev := one(t, b.file(t, "f1", "a.pdf", "application/pdf", "@carteira", pdf))
	out := b.click(t, button(t, prev.Reply, "Categorizar"))
	sum := out[len(out)-1]
	mustContain(t, sum.Reply.Text, "10 lançamentos", "🔁 1 lançamento já estava no bot")

	// 🏷️ lista → Outros (10 linhas, 2 páginas)
	rev := edited(t, b.click(t, button(t, sum.Reply, "Revisar por categoria")))
	mustContain(t, rev.Reply.Text, "Revisar por categoria", "Cada troca ensina a regra")
	grp := edited(t, b.click(t, button(t, rev.Reply, "Outros · 10 · R$ 100,00")))
	mustContain(t, grp.Reply.Text, "<b>Outros</b> · 10 linhas · R$ 100,00 · pág. 1/2", "1. "+dm+" · R$ 10,00 · PIX ENVIADO")
	p2 := edited(t, b.click(t, button(t, grp.Reply, "Próximas")))
	mustContain(t, p2.Reply.Text, "pág. 2/2", "9. ", "10. ")

	// uma linha → Alimentação › Delivery: volta para Outros com 9 linhas
	pick := edited(t, b.click(t, button(t, p2.Reply, "✏️ 10")))
	mustContain(t, pick.Reply.Text, "Categoria de</b> PIX ENVIADO")
	child := edited(t, b.click(t, button(t, pick.Reply, "Alimentação ›")))
	out = b.click(t, button(t, child.Reply, "Delivery"))
	if kinds(out) != "edit,answer" || !strings.Contains(out[1].Text, "Vou lembrar disso") {
		t.Fatalf("trocar linha: %s %+v", kinds(out), out)
	}
	mustContain(t, out[0].Reply.Text, "<b>Outros</b> · 9 linhas · R$ 90,00 · pág. 2/2")

	// mover todas as 9 para Lazer
	mv := edited(t, b.click(t, button(t, out[0].Reply, "Mover todas")))
	mustContain(t, mv.Reply.Text, "Mover as 9 linhas de Outros para…")
	out = b.click(t, button(t, mv.Reply, "Lazer"))
	if kinds(out) != "edit,answer" || !strings.Contains(out[1].Text, "9 linhas movidas") {
		t.Fatalf("mover: %s %+v", kinds(out), out)
	}
	mustContain(t, out[0].Reply.Text, "Revisar por categoria")
	button(t, out[0].Reply, "Lazer · 9 · R$ 90,00")
	button(t, out[0].Reply, "Alimentação › Delivery · 1 · R$ 10,00")

	// 🔁 repetidos → ➕ inclui o Uber
	sum = edited(t, b.click(t, button(t, out[0].Reply, "Resumo")))
	dups := edited(t, b.click(t, button(t, sum.Reply, "Repetidos (1)")))
	mustContain(t, dups.Reply.Text, "1. "+dm+" · R$ 23,10 · UBER *TRIP · parecido com um lançamento")
	out = b.click(t, button(t, dups.Reply, "➕ 1"))
	if kinds(out) != "edit,answer" || !strings.Contains(out[1].Text, "Incluída") {
		t.Fatalf("incluir: %s %+v", kinds(out), out)
	}
	mustContain(t, out[0].Reply.Text, "✅ incluída")
	sum = edited(t, b.click(t, button(t, out[0].Reply, "Resumo")))
	mustContain(t, sum.Reply.Text, "11 lançamentos", "💸 Lazer · 9 · R$ 90,00", "R$ 10,00\n\nNada entra", "💸 Outros · 1 · R$ 23,10\n💸 Alimentação")
	if strings.Contains(sum.Reply.Text, "Repetidos") || strings.Contains(sum.Reply.Text, "já estava") {
		t.Errorf("repetido ainda no resumo: %s", sum.Reply.Text)
	}

	// confirmada: botões da revisão não mudam mais nada
	edited(t, b.click(t, button(t, sum.Reply, "Importar tudo")))
	out = b.click(t, button(t, rev.Reply, "Outros"))
	if len(out) != 1 || out[0].Kind != "answer" || !strings.Contains(out[0].Text, "já foi confirmada") {
		t.Errorf("revisão depois de confirmar: %+v", out)
	}
	mustContain(t, one(t, b.send(t, "/saldo")).Reply.Text, "-R$ 146,20")
}
