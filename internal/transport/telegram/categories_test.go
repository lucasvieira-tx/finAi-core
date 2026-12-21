package telegram

import (
	"strings"
	"testing"
)

// asked devolve a pergunta enviada por um clique (pergunta + resposta automática ao callback).
func asked(t *testing.T, out []sent) sent {
	t.Helper()
	if len(out) != 2 || out[0].Kind != "send" || !out[0].Reply.ForceReply || out[1].Kind != "answer" {
		t.Fatalf("esperava pergunta + answer, veio %+v", out)
	}
	return out[0]
}

func TestCategoriesCreateByButtons(t *testing.T) {
	b := newLedgerBot(t)
	home := one(t, b.send(t, "/categorias"))
	mustContain(t, home.Reply.Text, "Alimentação <code>#alimentacao</code>", "└ Delivery <code>#delivery</code>", "Salário <code>#salario</code>")

	q := asked(t, b.click(t, button(t, home.Reply, "Nova despesa")))
	mustContain(t, q.Reply.Text, "nova categoria de despesa")

	// nome inválido: o erro volta como nova pergunta
	again := one(t, b.answer(t, "Delivery", q.MessageID))
	if !again.Reply.ForceReply {
		t.Fatalf("erro deveria reabrir a pergunta: %+v", again)
	}
	mustContain(t, again.Reply.Text, "Já existe a categoria <b>Delivery</b>")

	ok := one(t, b.answer(t, "Pets <b>", again.MessageID))
	mustContain(t, ok.Reply.Text, "Categoria de despesa criada: <b>Pets &lt;b&gt;</b>", "#petsb")
	mustContain(t, one(t, b.send(t, "/gasto 50 ração #petsb")).Reply.Text, "Pets &lt;b&gt;")

	// receita
	q = asked(t, b.click(t, button(t, home.Reply, "Nova receita")))
	mustContain(t, one(t, b.answer(t, "Bônus", q.MessageID)).Reply.Text, "Categoria de receita criada: <b>Bônus</b>")
	mustContain(t, one(t, b.send(t, "/receita 300 #bonus")).Reply.Text, "Bônus")
}

func TestCategoriesManage(t *testing.T) {
	b := newLedgerBot(t)
	home := one(t, b.send(t, "/categorias"))

	list := edited(t, b.click(t, button(t, home.Reply, "Gerenciar despesas")))
	mustContain(t, list.Reply.Text, "Categorias de despesa")
	if strings.Contains(list.Reply.Text, "Salário") {
		t.Error("lista de despesas com receita")
	}
	button(t, list.Reply, "Voltar")

	alim := edited(t, b.click(t, button(t, list.Reply, "Alimentação")))
	mustContain(t, alim.Reply.Text, "<b>Alimentação</b> <code>#alimentacao</code>", "3 subcategorias")
	button(t, alim.Reply, "└ Delivery")

	// subcategoria nova
	q := asked(t, b.click(t, button(t, alim.Reply, "Subcategoria")))
	mustContain(t, q.Reply.Text, "subcategoria de <b>Alimentação</b>")
	mustContain(t, one(t, b.answer(t, "Padaria", q.MessageID)).Reply.Text, "criada em Alimentação: <b>Padaria</b>", "#padaria")
	mustContain(t, one(t, b.send(t, "/gasto 12 pão #padaria")).Reply.Text, "Padaria (Alimentação)")

	// subcategoria não tem "Subcategoria"; voltar leva à raiz
	deliv := edited(t, b.click(t, button(t, alim.Reply, "└ Delivery")))
	mustContain(t, deliv.Reply.Text, "Subcategoria de Alimentação")
	for _, row := range deliv.Reply.Buttons {
		for _, btn := range row {
			if strings.Contains(btn.Text, "Subcategoria") {
				t.Error("subcategoria oferece criar sub-sub")
			}
		}
	}
	mustContain(t, edited(t, b.click(t, button(t, deliv.Reply, "Voltar"))).Reply.Text, "<b>Alimentação</b>")

	// renomear
	q = asked(t, b.click(t, button(t, deliv.Reply, "Renomear")))
	mustContain(t, one(t, b.answer(t, "Apps de comida", q.MessageID)).Reply.Text, "Renomeada para <b>Apps de comida</b>", "#appsdecomida")

	// arquivar com confirmação
	conf := edited(t, b.click(t, button(t, alim.Reply, "Arquivar")))
	mustContain(t, conf.Reply.Text, "Arquivar <b>Alimentação</b>?", "4 subcategorias")
	mustContain(t, edited(t, b.click(t, button(t, conf.Reply, "Não"))).Reply.Text, "<b>Alimentação</b>")
	out := b.click(t, button(t, conf.Reply, "Sim, arquivar"))
	if len(out) != 2 || out[0].Kind != "edit" || out[1].Kind != "answer" {
		t.Fatalf("arquivar: %+v", out)
	}
	mustContain(t, out[0].Reply.Text, "e 4 subcategorias arquivadas")
	if strings.Contains(one(t, b.send(t, "/categorias")).Reply.Text, "Alimentação") {
		t.Error("arquivada ainda aparece no /categorias")
	}
	mustContain(t, one(t, b.click(t, button(t, alim.Reply, "Renomear"))).Text, "não existe mais")
	mustContain(t, one(t, b.send(t, "/gasto 10 #padaria")).Reply.Text, "Não achei a categoria")
}

func TestCategoriesProtectedAndCommand(t *testing.T) {
	b := newLedgerBot(t)
	home := one(t, b.send(t, "/categorias"))
	list := edited(t, b.click(t, button(t, home.Reply, "Gerenciar despesas")))
	outros := edited(t, b.click(t, button(t, list.Reply, "Outros")))
	mustContain(t, outros.Reply.Text, "categoria padrão")
	for _, row := range outros.Reply.Buttons {
		for _, btn := range row {
			if strings.Contains(btn.Text, "Arquivar") || strings.Contains(btn.Text, "Renomear") {
				t.Errorf("Outros com botão %q", btn.Text)
			}
		}
	}
	id := strings.TrimPrefix(button(t, outros.Reply, "Subcategoria"), "cat:sub:")
	mustContain(t, one(t, b.click(t, "cat:arcok:"+id)).Text, "não pode ser renomeada nem arquivada")

	for in, want := range map[string]string{
		"/categoria nova Pets":                 "Categoria de despesa criada: <b>Pets</b>",
		"/categoria nova Padaria #alimentacao": "criada em Alimentação: <b>Padaria</b>",
		"/categoria nova receita Bônus":        "Categoria de receita criada: <b>Bônus</b>",
		"/categoria nova Extra #freelance":     "Categoria de receita criada em Freelance: <b>Extra</b>",
	} {
		mustContain(t, one(t, b.send(t, in)).Reply.Text, want)
	}
	for in, want := range map[string]string{
		"/categoria":                      "Uso:",
		"/categoria apagar Pets":          "Uso:",
		"/categoria nova #alimentacao":    "Faltou o nome",
		"/categoria nova X #naoexiste":    "Não achei a categoria principal",
		"/categoria nova Pets":            "Já existe",
		"/categoria nova Y #padaria":      "Não achei a categoria principal", // padaria é sub
		"/categoria nova despesa Mercado": "Já existe",
	} {
		mustContain(t, one(t, b.send(t, in)).Reply.Text, want)
	}
	mustContain(t, one(t, b.click(t, "cat:open:999999")).Text, "não existe mais")
	mustContain(t, one(t, b.click(t, "cat:new:transfer")).Text, "não está mais disponível")
}
