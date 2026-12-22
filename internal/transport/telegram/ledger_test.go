package telegram

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/pgtest"
)

func TestParseAddArgs(t *testing.T) {
	ok := map[string]addArgs{
		"45,90 ifood #delivery":         {4590, "ifood", "delivery", "", 0},
		"R$ 45,90 ifood jantar":         {4590, "ifood jantar", "", "", 0},
		"1.234,56":                      {123456, "", "", "", 0},
		"30 #appdetransporte uber casa": {3000, "uber casa", "appdetransporte", "", 0},
		"10 pão # leite":                {1000, "pão leite", "", "", 0},
		"10 pão @nubank #padaria":       {1000, "pão", "padaria", "nubank", 0},
		"10 @ x":                        {1000, "@ x", "", "", 0},
		"3000 tv 10X @nubank":           {300000, "tv", "", "nubank", 10},
		"10 1x":                         {1000, "", "", "", 0},
	}
	for in, want := range ok {
		got, err := parseAddArgs(in, usageExpense)
		if err != nil || got != want {
			t.Errorf("parseAddArgs(%q) = %+v, %v; quer %+v", in, got, err, want)
		}
	}

	bad := map[string]string{
		"":             "Faltou o valor",
		"ifood 45":     "Não entendi o valor",
		"0 nada":       "maior que zero",
		"999999999999": "grande demais",
		"10 a #x #y":   "só uma #categoria",
		"10 a @x @y":   "só uma @conta",
		"10 a 2x 3x":   "só um parcelamento",
		"<b>10</b> x":  "&lt;b&gt;", // entrada do usuário é escapada
	}
	for in, want := range bad {
		_, err := parseAddArgs(in, usageExpense)
		var ue *UserError
		if !errors.As(err, &ue) || !strings.Contains(ue.Msg, want) {
			t.Errorf("parseAddArgs(%q) err = %v; quer UserError com %q", in, err, want)
		}
	}
}

func TestWhenAndShortDate(t *testing.T) {
	loc, _ := time.LoadLocation("America/Sao_Paulo")
	now := time.Date(2026, 12, 21, 15, 0, 0, 0, loc)
	h := &ledgerHandlers{loc: loc, now: func() time.Time { return now }}

	cases := []struct {
		at         time.Time
		when, date string
	}{
		{time.Date(2026, 12, 21, 9, 5, 0, 0, loc), "hoje 09:05", "21/12"},
		// 01:30 UTC de 21/12 = 22:30 de 20/12 em São Paulo: é "ontem"
		{time.Date(2026, 12, 21, 1, 30, 0, 0, time.UTC), "ontem 22:30", "20/12"},
		{time.Date(2026, 12, 18, 12, 0, 0, 0, loc), "18/12/2026", "18/12"},
		{time.Date(2025, 12, 31, 12, 0, 0, 0, loc), "31/12/2025", "31/12/25"},
	}
	for _, c := range cases {
		if got := h.when(c.at); got != c.when {
			t.Errorf("when(%v) = %q, quer %q", c.at, got, c.when)
		}
		if got := h.shortDate(c.at); got != c.date {
			t.Errorf("shortDate(%v) = %q, quer %q", c.at, got, c.date)
		}
	}
}

// ledgerBot monta Dispatcher + Ledger real sobre um banco novo.
type ledgerBot struct {
	d      *Dispatcher
	client *fakeClient
	ai     *fakeAI
	tr     *fakeTranscriber
	l      *app.Ledger
	store  *postgres.Store
	loc    *time.Location
	now    func() time.Time // nil = relógio real
	nextID int64
}

func newLedgerBot(t *testing.T) *ledgerBot {
	t.Helper()
	return newLedgerBotAt(t, nil)
}

// newLedgerBotAt é o newLedgerBot com o relógio do teste (nil = relógio real, crescente).
func newLedgerBotAt(t *testing.T, clock func() time.Time) *ledgerBot {
	t.Helper()
	s, err := postgres.Open(t.Context(), pgtest.New(t), 4)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(t.Context(), postgres.MigrateUp, quiet); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	loc, _ := time.LoadLocation("America/Sao_Paulo")

	// relógio real, mas estritamente crescente: ordem estável sem depender da resolução do relógio
	last := time.Now().Add(-time.Hour)
	var appNow func() time.Time // relógio das telas: nil = time.Now
	if clock == nil {
		clock = func() time.Time {
			n := time.Now()
			if !n.After(last) {
				n = last.Add(time.Millisecond)
			}
			last = n
			return n
		}
	} else {
		appNow = clock
	}

	c := &fakeClient{}
	d := NewDispatcher(owner, s.Queries, quiet)
	d.SetClient(c)
	d.SetInputs(s.Queries, nil)
	l := app.NewLedger(s, clock)
	l.SetLocation(loc)
	f := &fakeAI{}
	RegisterLedger(d, l, loc, appNow)
	tr := &fakeTranscriber{}
	ft := app.NewFreeText(l, f, loc, appNow)
	ft.SetTranscriber(tr)
	RegisterFreeText(d, l, ft, loc, appNow)
	RegisterReports(d, l, f)
	RegisterExport(d, l)
	RegisterBasic(d, "test")
	return &ledgerBot{d: d, client: c, ai: f, tr: tr, l: l, store: s, loc: loc, now: appNow}
}

// send manda uma mensagem e devolve o que o bot respondeu.
func (b *ledgerBot) send(t *testing.T, text string) []sent {
	t.Helper()
	b.nextID++
	before := len(b.client.all())
	b.d.Dispatch(t.Context(), msg(b.nextID, text))
	return b.client.all()[before:]
}

// answer responde (reply) à mensagem do bot to.
func (b *ledgerBot) answer(t *testing.T, text string, to int) []sent {
	t.Helper()
	b.nextID++
	before := len(b.client.all())
	b.d.Dispatch(t.Context(), reply(b.nextID, text, to))
	return b.client.all()[before:]
}

func (b *ledgerBot) click(t *testing.T, data string) []sent {
	t.Helper()
	b.nextID++
	before := len(b.client.all())
	b.d.Dispatch(t.Context(), cb(b.nextID, data))
	return b.client.all()[before:]
}

func one(t *testing.T, out []sent) sent {
	t.Helper()
	if len(out) != 1 {
		t.Fatalf("esperava 1 saída, veio %d: %+v", len(out), out)
	}
	return out[0]
}

func mustContain(t *testing.T, s string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			t.Errorf("faltou %q em:\n%s", sub, s)
		}
	}
}

func TestLedgerFlow(t *testing.T) {
	b := newLedgerBot(t)

	r := one(t, b.send(t, "/receita 5000 salário #salario"))
	mustContain(t, r.Reply.Text, "Receita registrada", "💰", "R$ 5.000,00", "Salário", "salário", "Carteira", "hoje")

	r = one(t, b.send(t, "/gasto 45,90 ifood #delivery"))
	mustContain(t, r.Reply.Text, "Despesa registrada", "💸", "R$ 45,90", "Delivery (Alimentação)", "ifood")
	if len(r.Reply.Buttons) != 1 || !strings.HasPrefix(r.Reply.Buttons[0][0].Data, "desfazer:") {
		t.Fatalf("faltou o botão de desfazer: %+v", r.Reply.Buttons)
	}
	undoIfood := r.Reply.Buttons[0][0].Data

	one(t, b.send(t, "/gasto R$ 10 café")) // sem tag → Outros
	mustContain(t, one(t, b.send(t, "/saldo")).Reply.Text, "Carteira", fmt.Sprintf("R$ %s", "4.944,10"))

	ext := one(t, b.send(t, "/extrato")).Reply.Text
	mustContain(t, ext, "Extrato", "café", "Outros", "ifood", "salário")
	if strings.Index(ext, "café") > strings.Index(ext, "ifood") {
		t.Errorf("extrato fora de ordem (mais recente primeiro):\n%s", ext)
	}

	// desfazer pelo botão do cartão do ifood
	out := b.click(t, undoIfood)
	if len(out) != 2 || out[0].Kind != "edit" || out[1].Kind != "answer" {
		t.Fatalf("desfazer pelo botão: %+v", out)
	}
	mustContain(t, out[0].Reply.Text, "Desfeito", "<s>", "R$ 45,90")
	mustContain(t, one(t, b.send(t, "/saldo")).Reply.Text, "R$ 4.990,00")

	// clicar de novo no mesmo botão
	r = one(t, b.click(t, undoIfood))
	if r.Kind != "answer" || !strings.Contains(r.Text, "já foi desfeito") {
		t.Errorf("segundo clique: %+v", r)
	}
}

func TestUndoCommand(t *testing.T) {
	b := newLedgerBot(t)

	r := one(t, b.send(t, "/desfazer"))
	mustContain(t, r.Reply.Text, "Não há nada para desfazer")

	one(t, b.send(t, "/gasto 12 pastel"))
	one(t, b.send(t, "/gasto 8 caldo de cana"))

	r = one(t, b.send(t, "/desfazer"))
	mustContain(t, r.Reply.Text, "Desfazer o último", "caldo de cana")
	yes, no := r.Reply.Buttons[0][0].Data, r.Reply.Buttons[0][1].Data

	out := b.click(t, no)
	if out[0].Kind != "edit" || !strings.Contains(out[0].Reply.Text, "nada foi desfeito") {
		t.Errorf("Não: %+v", out)
	}
	b.click(t, yes)

	ext := one(t, b.send(t, "/extrato")).Reply.Text
	if strings.Contains(ext, "caldo") || !strings.Contains(ext, "pastel") {
		t.Errorf("extrato após desfazer:\n%s", ext)
	}
}

func TestStatementPaging(t *testing.T) {
	b := newLedgerBot(t)
	mustContain(t, one(t, b.send(t, "/extrato")).Reply.Text, "Nenhum lançamento")

	for i := 1; i <= StatementPageSize+3; i++ {
		one(t, b.send(t, fmt.Sprintf("/gasto %d item%02d", i, i)))
	}

	p1 := one(t, b.send(t, "/extrato"))
	mustContain(t, p1.Reply.Text, "página 1", "item13", "item04")
	if strings.Contains(p1.Reply.Text, "item03") {
		t.Error("página 1 não deveria ter item03")
	}
	if len(p1.Reply.Buttons) != 2 || len(p1.Reply.Buttons[0]) != 1 || p1.Reply.Buttons[0][0].Data != "extrato:1" || p1.Reply.Buttons[1][0].Data != "ed:pick:0" {
		t.Fatalf("botões da página 1: %+v", p1.Reply.Buttons)
	}

	out := b.click(t, "extrato:1")
	if out[0].Kind != "edit" {
		t.Fatalf("paginação deveria editar a mensagem: %+v", out)
	}
	mustContain(t, out[0].Reply.Text, "página 2", "item03", "item01")
	if btns := out[0].Reply.Buttons; len(btns) != 2 || len(btns[0]) != 1 || btns[0][0].Data != "extrato:0" || btns[1][0].Data != "ed:pick:1" {
		t.Errorf("botões da página 2: %+v", btns)
	}

	mustContain(t, b.click(t, "extrato:lixo")[0].Reply.Text, "página 1")
}

func TestAddErrorsShownToUser(t *testing.T) {
	b := newLedgerBot(t)
	cases := map[string]string{
		"/gasto":                                "Faltou o valor",
		"/gasto abc":                            "Não entendi o valor",
		"/gasto 10 x #naotem":                   "Não achei a categoria de despesa",
		"/receita 10 #mercado":                  "Não achei a categoria de receita",
		"/gasto 10 " + strings.Repeat("a", 201): "no máximo 200",
	}
	for in, want := range cases {
		mustContain(t, one(t, b.send(t, in)).Reply.Text, want)
	}
	mustContain(t, one(t, b.send(t, "/extrato")).Reply.Text, "Nenhum lançamento")
}

func TestCategoriesAndHelp(t *testing.T) {
	b := newLedgerBot(t)
	mustContain(t, one(t, b.send(t, "/categorias")).Reply.Text,
		"Despesas", "Receitas", "Alimentação <code>#alimentacao</code>", "└ Delivery <code>#delivery</code>", "Salário <code>#salario</code>")
	mustContain(t, one(t, b.send(t, "/ajuda")).Reply.Text,
		"/gasto", "/receita", "/saldo", "/extrato", "/desfazer", "/categorias", usageExpense)
}

var _ Ledger = (*app.Ledger)(nil)
