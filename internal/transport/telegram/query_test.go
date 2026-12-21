package telegram

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

func TestSummaryCommands(t *testing.T) {
	b := newLedgerBot(t)
	mustContain(t, one(t, b.send(t, "/gastos")).Reply.Text, "💸 <b>Gastos · ", "Nenhum gasto em")

	for _, cmd := range []string{"/gasto 45,90 ifood #delivery", "/gasto 100 mercado #mercado", "/gasto 30 uber #appdetransporte",
		"/gasto 12 Uber volta #appdetransporte", "/gasto 5 bala", "/receita 5000 salário #salario"} {
		one(t, b.send(t, cmd))
	}
	r := one(t, b.send(t, "/gastos")).Reply
	mustContain(t, r.Text, "<b>R$ 192,90</b> em 5 lançamentos",
		"1. Alimentação — R$ 145,90 · 76%", "2. Transporte — R$ 42,00 · 22%", "3. Outros — R$ 5,00 · 3%")
	if strings.Contains(r.Text, " vs. ") {
		t.Errorf("sem período anterior não compara: %q", r.Text)
	}
	lanc := button(t, r, "Lançamentos")
	if !strings.HasPrefix(lanc, "extrato:0:e~") || len(lanc) > 64 {
		t.Errorf("botão: %q", lanc)
	}

	// filtros: categoria raiz quebra por subcategoria; texto sem acento/maiúsculas
	mustContain(t, one(t, b.send(t, "/gastos #alimentacao")).Reply.Text, "🏷️ Alimentação", "<b>R$ 145,90</b> em 2", "1. Mercado — R$ 100,00")
	r = one(t, b.send(t, "/gastos UBER")).Reply
	mustContain(t, r.Text, "🔎 “UBER”", "<b>R$ 42,00</b> em 2 lançamentos")
	mustContain(t, one(t, b.send(t, "/receitas mês")).Reply.Text, "💰 <b>Receitas · ", "R$ 5.000,00", "Salário")

	// o botão abre o extrato filtrado
	out := b.click(t, button(t, r, "Lançamentos"))
	ex := edited(t, out)
	mustContain(t, ex.Reply.Text, "<b>Extrato</b> · ", "🔎 “UBER”", "Uber volta", "uber")
	if strings.Contains(ex.Reply.Text, "mercado") {
		t.Errorf("extrato filtrado com item de fora: %q", ex.Reply.Text)
	}

	// erros mostrados ao usuário
	mustContain(t, one(t, b.send(t, "/gastos #naoexiste")).Reply.Text, "Não achei a categoria")
	mustContain(t, one(t, b.send(t, "/gastos 01/01/2020 a 01/01/2026")).Reply.Text, "Período longo demais")
	mustContain(t, one(t, b.send(t, "/gastos @fantasma")).Reply.Text, "fantasma")
}

func TestComparison(t *testing.T) {
	for _, tc := range []struct {
		cur, prev int64
		want      string
	}{{110, 100, "▲ 10%"}, {50, 100, "▼ 50%"}, {100, 100, "= igual"}, {5, 0, ""}, {0, 300, "▼ 100%"}} {
		if got := comparison(tc.cur, tc.prev); got != tc.want {
			t.Errorf("comparison(%d, %d) = %q, quer %q", tc.cur, tc.prev, got, tc.want)
		}
	}
	if percent(1, 3) != 33 || percent(2, 3) != 67 || percent(0, 0) != 0 {
		t.Error("percent")
	}
}

func TestFilteredStatementPagingAndEdit(t *testing.T) {
	b := newLedgerBot(t)
	for i := 1; i <= StatementPageSize+2; i++ {
		one(t, b.send(t, fmt.Sprintf("/gasto %d uber%02d #appdetransporte", i, i)))
	}
	one(t, b.send(t, "/gasto 99 mercado #mercado"))

	p1 := one(t, b.send(t, "/extrato #transporte mês"))
	mustContain(t, p1.Reply.Text, "🏷️ Transporte", "página 1", "uber12")
	if strings.Contains(p1.Reply.Text, "mercado") {
		t.Errorf("filtro de categoria: %q", p1.Reply.Text)
	}
	next := button(t, p1.Reply, "Mais antigos")
	p2 := edited(t, b.click(t, next))
	mustContain(t, p2.Reply.Text, "página 2", "uber01")

	// escolher para editar mantém o filtro, e o Voltar também
	pick := edited(t, b.click(t, button(t, p2.Reply, "Editar ou excluir")))
	mustContain(t, pick.Reply.Text, "uber01", "Qual lançamento")
	back := button(t, pick.Reply, "Voltar")
	if back != next {
		t.Errorf("voltar = %q, quer %q", back, next)
	}

	// extrato sem argumentos continua como antes
	mustContain(t, one(t, b.send(t, "/extrato")).Reply.Text, "<b>Extrato</b> · página 1", "mercado")
	mustContain(t, one(t, b.send(t, "/extrato #lazer")).Reply.Text, "Nenhum lançamento com esses filtros")
	stale := b.click(t, "extrato:0:z~lixo")[0]
	mustContain(t, stale.Text+stale.Reply.Text, "botão não está mais disponível")
}

func TestFilterEncoding(t *testing.T) {
	d, _, _ := newTestDispatcher()
	loc, _ := time.LoadLocation("America/Sao_Paulo")
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, loc)
	f := app.Filter{Period: app.Period{From: from, To: from.AddDate(0, 0, 21)}, Kind: app.KindExpense, CategoryID: 1234, AccountID: 7, Text: "uber eats"}
	enc := d.encodeFilter(f)
	if enc != "e~261201~261221~ya~7~uber eats" {
		t.Errorf("enc = %q", enc)
	}
	got, ok := d.decodeFilter(enc, loc)
	if !ok || !got.Period.From.Equal(f.Period.From) || !got.Period.To.Equal(f.Period.To) || got.CategoryID != 1234 || got.AccountID != 7 || got.Text != "uber eats" || got.Kind != app.KindExpense {
		t.Errorf("decode: %v %+v", ok, got)
	}

	// texto que não cabe ou tem ":" vai para a memória
	f.Text = strings.Repeat("á", 20) + ":"
	enc = d.encodeFilter(f)
	if !strings.HasPrefix(enc, "@") {
		t.Fatalf("enc = %q", enc)
	}
	if got, ok := d.decodeFilter(enc, loc); !ok || got.Text != f.Text {
		t.Errorf("memória: %v %+v", ok, got)
	}
	for _, bad := range []string{"@x", "@999", "q~1~2~3~4~5", "e~261221~261201~0~0~", "e~261201"} {
		if _, ok := d.decodeFilter(bad, loc); ok {
			t.Errorf("deveria rejeitar %q", bad)
		}
	}
}
