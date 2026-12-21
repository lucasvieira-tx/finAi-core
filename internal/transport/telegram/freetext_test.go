package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
)

type fakeAI struct {
	out      map[string]any
	err      error
	last     ai.Request
	noImages bool
}

func (f *fakeAI) CanReadImages() bool { return !f.noImages }

func (f *fakeAI) Structured(_ context.Context, req ai.Request, out any) error {
	f.last = req
	if f.err != nil {
		return f.err
	}
	b, _ := json.Marshal(f.out)
	return json.Unmarshal(b, out)
}

func (b *ledgerBot) aiSays(kind, amount, desc, tag string) {
	b.ai.err = nil
	b.ai.out = map[string]any{
		"is_transaction": true, "kind": kind, "amount": amount,
		"date": time.Now().Format("2006-01-02"), "description": desc, "category_tag": tag,
	}
}

// button devolve o Data do botão cujo texto contém label.
func button(t *testing.T, r Reply, label string) string {
	t.Helper()
	for _, row := range r.Buttons {
		for _, btn := range row {
			if strings.Contains(btn.Text, label) {
				return btn.Data
			}
		}
	}
	t.Fatalf("botão %q não encontrado em %+v", label, r.Buttons)
	return ""
}

// edited devolve a edição de um clique de navegação (seguida da resposta automática ao callback).
func edited(t *testing.T, out []sent) sent {
	t.Helper()
	if len(out) != 2 || out[0].Kind != "edit" || out[1].Kind != "answer" {
		t.Fatalf("esperava edit + answer, veio %+v", out)
	}
	return out[0]
}

func TestFreeTextConfirmFlow(t *testing.T) {
	b := newLedgerBot(t)
	b.aiSays("expense", "45,90", "ifood", "delivery")

	card := one(t, b.send(t, "gastei 45,90 no ifood"))
	mustContain(t, card.Reply.Text, "Confirma este lançamento?")
	mustContain(t, card.Reply.Text, "R$ 45,90</b> · Delivery (Alimentação)")
	mustContain(t, one(t, b.send(t, "/saldo")).Reply.Text, "R$ 0,00") // pendente não conta

	out := b.click(t, button(t, card.Reply, "Confirmar"))
	if len(out) != 2 || out[0].Kind != "edit" || out[1].Kind != "answer" {
		t.Fatalf("confirmar: %+v", out)
	}
	mustContain(t, out[0].Reply.Text, "Despesa registrada")
	if !strings.HasPrefix(button(t, out[0].Reply, "Desfazer"), "desfazer:") {
		t.Error("cartão confirmado sem Desfazer")
	}
	mustContain(t, one(t, b.send(t, "/saldo")).Reply.Text, "-R$ 45,90")

	// clique repetido e botões antigos
	mustContain(t, one(t, b.click(t, button(t, card.Reply, "Confirmar"))).Text, "já foi confirmado")
	mustContain(t, one(t, b.click(t, button(t, card.Reply, "Categoria"))).Text, "já foi confirmado")
	mustContain(t, one(t, b.click(t, "lanc:ok:lixo")).Text, "não está mais disponível")
	mustContain(t, one(t, b.click(t, "lanc:xyz:1")).Text, "não está mais disponível")
}

func TestFreeTextCancel(t *testing.T) {
	b := newLedgerBot(t)
	b.aiSays("income", "1200", "freela do site", "freelance")
	card := one(t, b.send(t, "recebi 1200 do freela do site"))
	mustContain(t, card.Reply.Text, "💰 <b>R$ 1.200,00</b> · Freelance")

	out := b.click(t, button(t, card.Reply, "Cancelar"))
	mustContain(t, out[0].Reply.Text, "Cancelado")
	if len(out[0].Reply.Buttons) != 0 {
		t.Error("cartão cancelado ainda tem botões")
	}
	mustContain(t, one(t, b.click(t, button(t, card.Reply, "Confirmar"))).Text, "cancelado ou desfeito")
	mustContain(t, one(t, b.send(t, "/desfazer")).Reply.Text, "Não há nada para desfazer")
}

func TestFreeTextCategoryPickerAndLearning(t *testing.T) {
	b := newLedgerBot(t)
	b.aiSays("expense", "45,90", "ifood", "delivery")
	card := one(t, b.send(t, "ifood 45,90"))

	roots := edited(t, b.click(t, button(t, card.Reply, "Categoria")))
	mustContain(t, roots.Reply.Text, "Escolha a categoria")
	button(t, roots.Reply, "Lazer") // raiz sem filhas: escolha direta
	if strings.Contains(roots.Reply.Text, "Salário") {
		t.Error("seletor de despesa mostrou categoria de receita")
	}

	subs := edited(t, b.click(t, button(t, roots.Reply, "Alimentação ›")))
	mustContain(t, subs.Reply.Text, "Alimentação")
	button(t, subs.Reply, "✓ Delivery") // a atual vem marcada
	button(t, subs.Reply, "Alimentação (geral)")
	back := edited(t, b.click(t, button(t, subs.Reply, "Voltar")))
	mustContain(t, back.Reply.Text, "Escolha a categoria")

	out := b.click(t, button(t, subs.Reply, "Restaurante"))
	if len(out) != 2 || out[0].Kind != "edit" || out[1].Kind != "answer" {
		t.Fatalf("escolher: %+v", out)
	}
	mustContain(t, out[0].Reply.Text, "Restaurante (Alimentação)")
	mustContain(t, out[0].Reply.Text, "Confirma este lançamento?")
	mustContain(t, out[1].Text, `Vou lembrar disso para "ifood"`)

	// aprendeu: texto livre e /gasto sem tag
	b.aiSays("expense", "30", "ifood", "delivery")
	mustContain(t, one(t, b.send(t, "ifood 30")).Reply.Text, "Restaurante (Alimentação)")
	mustContain(t, one(t, b.send(t, "/gasto 20 ifood")).Reply.Text, "Restaurante (Alimentação)")

	// voltar ao cartão
	mustContain(t, edited(t, b.click(t, button(t, roots.Reply, "Voltar"))).Reply.Text, "Confirma este lançamento?")
	// categoria de outro tipo (forjada) é recusada
	mustContain(t, one(t, b.click(t, "lanc:set:1:10")).Text, "não está mais disponível")
}

func TestFreeTextErrors(t *testing.T) {
	b := newLedgerBot(t)
	cases := []struct {
		err  error
		out  map[string]any
		text string
		want string
	}{
		{err: ai.ErrDisabled, want: "IA, que está desligada"},
		{err: ai.ErrBudgetExceeded, want: "teto mensal"},
		{err: ai.ErrUnavailable, want: "Não consegui falar com a IA"},
		{err: ai.ErrInvalidOutput, want: "Não consegui entender"},
		{out: map[string]any{"is_transaction": false, "kind": "expense", "amount": "", "date": "", "description": "", "category_tag": ""},
			want: "Não entendi isso como um gasto"},
		{out: map[string]any{"is_transaction": true, "kind": "expense", "amount": "", "date": "", "description": "uber", "category_tag": ""},
			want: "Faltou o valor"},
		{text: strings.Repeat("a", 501), want: "Mensagem longa demais"},
	}
	for _, tc := range cases {
		b.ai.err, b.ai.out = tc.err, tc.out
		text := tc.text
		if text == "" {
			text = "qualquer coisa"
		}
		r := one(t, b.send(t, text))
		mustContain(t, r.Reply.Text, tc.want)
		if tc.err != nil && !errors.Is(tc.err, ai.ErrInvalidOutput) && !strings.Contains(r.Reply.Text, "/gasto") {
			t.Errorf("falha da IA deve sugerir /gasto: %q", r.Reply.Text)
		}
	}
}

func TestHelpMentionsFreeText(t *testing.T) {
	b := newLedgerBot(t)
	mustContain(t, one(t, b.send(t, "/ajuda")).Reply.Text, "Pode escrever normalmente")
}
