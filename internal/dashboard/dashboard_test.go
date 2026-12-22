package dashboard_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
	"github.com/lucasvieira-tx/finAi-core/internal/app"
	"github.com/lucasvieira-tx/finAi-core/internal/dashboard"
)

var sp = func() *time.Location {
	l, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		panic(err)
	}
	return l
}()

// fakeSource devolve um painel fixo e guarda a última consulta.
type fakeSource struct {
	now     time.Time
	d       app.Dashboard
	last    app.DashboardQuery
	err     error
	txs     []app.TxView
	filter  app.Filter
	page    int
	reports int
}

func (f *fakeSource) Find(_ context.Context, fl app.Filter, page, size int) ([]app.TxView, bool, error) {
	f.filter, f.page = fl, page
	return f.txs, len(f.txs) >= size, nil
}

func (f *fakeSource) Report(_ context.Context, p app.Period) (app.Report, error) {
	f.reports++
	return app.Report{Period: p, Income: app.Totals{Cents: 1000000}, Expense: app.Totals{Cents: 800000}}, nil
}

func (f *fakeSource) Dashboard(_ context.Context, q app.DashboardQuery) (app.Dashboard, error) {
	f.last = q
	if f.err != nil {
		return app.Dashboard{}, f.err
	}
	d := f.d
	d.Query = q
	return d, nil
}

func (f *fakeSource) Accounts(context.Context) ([]app.Account, error) {
	return []app.Account{{ID: 1, Name: "Inter", Type: app.AccountChecking}, {ID: 2, Name: "Nubank", Type: app.AccountCard}}, nil
}

func (f *fakeSource) Categories(context.Context, app.Kind) ([]app.CategoryInfo, error) {
	return []app.CategoryInfo{{ID: 7, Name: "Alimentação"}, {ID: 8, ParentID: 7, Name: "Mercado", Parent: "Alimentação"}}, nil
}

func (f *fakeSource) Now() time.Time           { return f.now }
func (f *fakeSource) Location() *time.Location { return sp }

const token = "0123456789abcdef0123456789abcdef0123456789abcdef"

func sample() app.Dashboard {
	return app.Dashboard{
		Income: 1050000, Expense: 812000, PrevIncome: 1000000, PrevExpense: 900000,
		AvgIncome: 1000000, AvgExpense: 800000, HasHistory: true,
		NetWorth: 1843000, Liquid: 1600000,
		Accounts: []app.AccountBalance{
			{Account: app.Account{ID: 1, Name: "Inter <b>", Type: app.AccountChecking}, Cents: 2000000},
			{Account: app.Account{ID: 2, Name: "Nubank", Type: app.AccountCard}, Cents: -157000},
		},
		Commitments: app.Commitments{BillsCents: 157000, ParcelCents: 100000, RecurringCents: 80000},
	}
}

func newHandler(t *testing.T) (*dashboard.Handler, *fakeSource) {
	t.Helper()
	src := &fakeSource{now: time.Date(2026, 11, 20, 15, 0, 0, 0, sp), d: sample()}
	h, err := dashboard.New(src, dashboard.Options{Token: token})
	if err != nil {
		t.Fatal(err)
	}
	return h, src
}

func get(h http.Handler, method, target, host, cookie string) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(context.Background(), method, target, nil)
	r.Host = host
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: "finai_painel", Value: cookie})
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestAccess(t *testing.T) {
	h, _ := newHandler(t)
	cases := []struct {
		name, method, target, host, cookie string
		code                               int
	}{
		{"sem token", "GET", "/painel", "127.0.0.1:8080", "", 404},
		{"token errado", "GET", "/painel?t=errado", "127.0.0.1:8080", "", 404},
		{"cookie errado", "GET", "/painel", "127.0.0.1:8080", "errado", 404},
		{"outro host", "GET", "/painel?t=" + token, "evil.example:8080", "", 404},
		{"outro host com cookie", "GET", "/painel", "evil.example", token, 404},
		{"token certo", "GET", "/painel?t=" + token, "127.0.0.1:8080", "", 303},
		{"cookie", "GET", "/painel", "127.0.0.1:8080", token, 200},
		{"localhost", "GET", "/painel", "localhost:9000", token, 200},
		{"ipv6", "GET", "/painel", "[::1]:8080", token, 200},
		{"POST", "POST", "/painel", "127.0.0.1:8080", token, 405},
		{"POST sem cookie", "POST", "/painel", "127.0.0.1:8080", "", 404},
		{"caminho desconhecido", "GET", "/painel/nada", "127.0.0.1:8080", token, 404},
		{"css", "GET", "/painel/static/painel.css", "127.0.0.1:8080", token, 200},
		{"css sem cookie", "GET", "/painel/static/painel.css", "127.0.0.1:8080", "", 404},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := get(h, c.method, c.target, c.host, c.cookie)
			if w.Code != c.code {
				t.Fatalf("código %d, quero %d", w.Code, c.code)
			}
			hd := w.Header()
			if hd.Get("Content-Security-Policy") != dashboard.CSP || hd.Get("X-Content-Type-Options") != "nosniff" ||
				hd.Get("Referrer-Policy") != "no-referrer" || hd.Get("Cache-Control") != "no-store" {
				t.Errorf("cabeçalhos: %v", hd)
			}
			if c.code == 404 && strings.Contains(w.Body.String(), "painel") {
				t.Errorf("404 revela o painel: %q", w.Body.String())
			}
		})
	}
}

func TestTokenBecomesCookie(t *testing.T) {
	h, _ := newHandler(t)
	w := get(h, "GET", "/painel?mes=2026-10&t="+token, "127.0.0.1:8080", "")
	if loc := w.Header().Get("Location"); loc != "/painel?mes=2026-10" {
		t.Errorf("redirecionou para %q", loc)
	}
	cs := w.Result().Cookies()
	if len(cs) != 1 || cs[0].Value != token || !cs[0].HttpOnly || cs[0].SameSite != http.SameSiteStrictMode || cs[0].Path != "/painel" || cs[0].MaxAge != 12*3600 {
		t.Errorf("cookie: %+v", cs)
	}
}

func TestNewToken(t *testing.T) {
	a, b := dashboard.NewToken(), dashboard.NewToken()
	if len(a) != 64 || a == b {
		t.Errorf("tokens %q %q", a, b)
	}
	if _, err := dashboard.New(&fakeSource{}, dashboard.Options{Token: "curto"}); err == nil {
		t.Error("token curto aceito")
	}
	h, err := dashboard.New(&fakeSource{}, dashboard.Options{})
	if err != nil || len(h.Token()) != 64 {
		t.Fatalf("token gerado: %v", err)
	}
	if u := h.URL("http://127.0.0.1:8080/"); u != "http://127.0.0.1:8080/painel?t="+h.Token() {
		t.Errorf("URL %q", u)
	}
}

func TestOverview(t *testing.T) {
	h, src := newHandler(t)
	w := get(h, "GET", "/painel?mes=2026-10&conta=1&cat=7", "127.0.0.1:8080", token)
	if w.Code != 200 {
		t.Fatalf("código %d: %s", w.Code, w.Body)
	}
	body := w.Body.String()
	for _, want := range []string{
		"outubro de 2026", "R$ 10.500,00", "R$ 8.120,00", "R$ 2.380,00", "23% da receita",
		"R$ 18.430,00", "2,0 <span class=\"unit\">meses", "34% <span class=\"unit\">da renda",
		"▲ 5%", "▼ 10%", // receitas vs. anterior; despesas vs. anterior
		"Inter &lt;b&gt;", "-R$ 1.570,00", `<option value="2026-10" selected>`, `<option value="1" selected>Inter`,
		`<option value="8">Alimentação › Mercado`, "Limpar filtros", `href="/painel?mes=2026-10"`,
		`<link rel="stylesheet" href="/painel/static/painel.css">`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("falta %q", want)
		}
	}
	if strings.Contains(body, "<b>") || strings.Contains(body, "style=") || strings.Contains(body, "<script>") {
		t.Error("HTML sem escape, style ou script inline")
	}
	if !src.last.Month.From.Equal(time.Date(2026, 10, 1, 0, 0, 0, 0, sp)) || src.last.AccountID != 1 || src.last.CategoryID != 7 {
		t.Errorf("consulta: %+v", src.last)
	}

	// mês inválido, futuro ou antigo demais: o mês atual
	for _, m := range []string{"xx", "2026-12", "2020-01"} {
		get(h, "GET", "/painel?mes="+m, "127.0.0.1:8080", token)
		if !src.last.Month.From.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, sp)) {
			t.Errorf("mes=%s → %v", m, src.last.Month.From)
		}
	}
}

func TestOverviewError(t *testing.T) {
	h, src := newHandler(t)
	src.err = context.DeadlineExceeded
	w := get(h, "GET", "/painel", "127.0.0.1:8080", token)
	if w.Code != 500 || strings.Contains(w.Body.String(), "deadline") {
		t.Errorf("%d %q", w.Code, w.Body)
	}
}

func TestSpending(t *testing.T) {
	h, src := newHandler(t)
	d := sample()
	for i := range 12 {
		d.Months = append(d.Months, app.DashMonth{Month: time.Date(2025, time.Month(12+i), 1, 0, 0, 0, 0, sp), Income: 1000000, Expense: 800000, Fixed: 300000, NetWorth: int64(i) * 100000})
	}
	d.Categories = []app.DashCategory{{ID: 7, Name: "Alimentação", Cents: 124000, PrevCents: 100000, AvgCents: 90000, Trend: make([]int64, 12)}}
	d.Largest = []app.DashboardTx{{Description: "Mercado <x>", Root: "Alimentação", Cents: 50000, OccurredAt: time.Date(2026, 11, 3, 10, 0, 0, 0, sp)}}
	d.Places = []app.Place{{Description: "Mercado", Cents: 90000, Count: 3}}
	d.Calendar = [][7]app.HeatDay{{{Day: time.Date(2026, 11, 2, 0, 0, 0, 0, sp), InMonth: true, Cents: 50000, Count: 1}, {InMonth: true, Day: time.Date(2026, 11, 3, 0, 0, 0, 0, sp)}}}
	src.d = d
	w := get(h, "GET", "/painel/gastos?mes=2026-11", "127.0.0.1:8080", token)
	if w.Code != 200 {
		t.Fatalf("código %d: %s", w.Code, w.Body)
	}
	body := w.Body.String()
	for _, want := range []string{
		"Categorias no mês", `href="/painel/gastos?cat=7&amp;mes=2026-11"`, "▲ 38%", "Fixo e variável", "37% das despesas",
		`class="q5" title="02/11: R$ 500,00 em 1 gasto"`, `class="q0"`, "Mercado &lt;x&gt;", "Onde você mais gasta", `aria-current="page"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("falta %q", want)
		}
	}
	// resumo da visão geral com os gráficos
	w = get(h, "GET", "/painel?mes=2026-11", "127.0.0.1:8080", token)
	for _, want := range []string{"Receitas e despesas", "Ver em tabela", `<svg class="chart"`, "novembro de 2026 — Receitas"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("visão geral: falta %q", want)
		}
	}
}

func TestCommitments(t *testing.T) {
	h, src := newHandler(t)
	d := sample()
	day := func(dd int) time.Time { return time.Date(2026, 11, dd, 0, 0, 0, 0, sp) }
	d.Commitments.Bills = []app.BillDue{{Account: "Nubank", Due: day(25), Closing: day(18), Cents: 157000}}
	d.Commitments.Recurring = []app.RecurrenceDue{
		{Recurrence: app.Recurrence{Kind: app.KindExpense, AmountCents: 280000, Description: "Aluguel", Category: "Moradia"}, On: day(28)},
		{Recurrence: app.Recurrence{Kind: app.KindIncome, AmountCents: 1000000, Description: "Salário", Category: "Salário"}, On: day(30)},
	}
	d.Commitments.Parcels = []app.MonthParcels{{Month: day(1), Cents: 35900, Count: 1}, {Month: day(1).AddDate(0, 1, 0), Cents: 35900, Count: 1}}
	for i := range 31 {
		d.Commitments.Projection = append(d.Commitments.Projection, app.ProjectionDay{Day: day(20).AddDate(0, 0, i), Cents: 500000 - int64(i)*10000})
	}
	src.d = d
	w := get(h, "GET", "/painel/compromissos", "127.0.0.1:8080", token)
	if w.Code != 200 {
		t.Fatalf("código %d: %s", w.Code, w.Body)
	}
	body := w.Body.String()
	for _, want := range []string{
		"Saldo previsto", "R$ 2.000,00</strong> em 20/12", "fechada, a pagar", "+R$ 10.000,00", "Aluguel",
		"2 parcelas ainda vão cair", "R$ 718,00", "34% <span class=\"unit\">da renda",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("falta %q", want)
		}
	}
}

func TestAttentionTab(t *testing.T) {
	h, src := newHandler(t)
	d := sample()
	d.Attention = []app.Attention{
		{Rule: "reserva", Severity: app.SevCritical, Title: "Reserva de 0,4 mês", Detail: "O saldo <b>"},
		{Rule: "categoria", Severity: app.SevWarning, Title: "Alimentação 38% acima da média", Detail: "x", CategoryID: 7},
		{Rule: "comprometido", Severity: app.SevSerious, Title: "40% da renda", Detail: "y", Tab: "compromissos"},
		{Rule: "assinatura", Severity: app.SevInfo, Title: "Netflix parece uma conta fixa", Detail: "z"},
	}
	src.d = d
	body := get(h, "GET", "/painel/atencao?mes=2026-11", "127.0.0.1:8080", token).Body.String()
	for _, want := range []string{
		`class="badge critical"`, "Crítico", "O saldo &lt;b&gt;", `href="/painel/gastos?cat=7&amp;mes=2026-11">Alimentação 38%`,
		`href="/painel/compromissos?mes=2026-11">40% da renda`, "Dica",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("falta %q", want)
		}
	}
	body = get(h, "GET", "/painel?mes=2026-11", "127.0.0.1:8080", token).Body.String()
	if !strings.Contains(body, "Pontos de atenção") || !strings.Contains(body, "Ver todos os 4") || strings.Contains(body, "Netflix") {
		t.Error("visão geral: os 3 primeiros e o link")
	}
	src.d = sample()
	body = get(h, "GET", "/painel/atencao?mes=2026-11", "127.0.0.1:8080", token).Body.String()
	if !strings.Contains(body, "Nada fora do normal") {
		t.Error("sem pontos")
	}
}

func TestTransactions(t *testing.T) {
	h, src := newHandler(t)
	src.txs = []app.TxView{
		{Kind: app.KindExpense, AmountCents: 4590, Description: "Netflix <x>", Category: "Assinaturas", CategoryID: 9, Account: "Nubank", OccurredAt: time.Date(2026, 11, 19, 8, 0, 0, 0, sp)},
		{Kind: app.KindIncome, AmountCents: 1000000, Description: "Salário", Category: "Salário", Account: "Inter", OccurredAt: time.Date(2026, 11, 5, 8, 0, 0, 0, sp)},
		{Kind: app.KindTransfer, AmountCents: 50000, Description: "Pagamento", Account: "Inter", ToAccount: "Nubank", OccurredAt: time.Date(2026, 11, 10, 8, 0, 0, 0, sp)},
	}
	w := get(h, "GET", "/painel/lancamentos?mes=2026-11&cat=9&conta=2&q=+netflix++&tipo=despesa&pag=2", "127.0.0.1:8080", token)
	if w.Code != 200 {
		t.Fatalf("código %d: %s", w.Code, w.Body)
	}
	if f := src.filter; f.Text != "netflix" || f.Kind != app.KindExpense || f.CategoryID != 9 || f.AccountID != 2 || src.page != 1 ||
		!f.Period.From.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, sp)) {
		t.Errorf("filtro: %+v página %d", f, src.page)
	}
	body := w.Body.String()
	for _, want := range []string{
		"Netflix &lt;x&gt;", "−R$ 45,90", "+R$ 10.000,00", "Inter → Nubank", `value="netflix"`, `<option value="despesa" selected>`,
		"← Anteriores", "página 2",
		`href="/painel/lancamentos?cat=9&amp;conta=2&amp;mes=2026-11&amp;q=netflix&amp;tipo=despesa"`, // categoria do lançamento
		`href="/painel/gastos?cat=9&amp;conta=2&amp;mes=2026-11"`,                                     // outra aba: sem texto, tipo nem página
	} {
		if !strings.Contains(body, want) {
			t.Errorf("falta %q", want)
		}
	}
	// texto longo demais é ignorado
	get(h, "GET", "/painel/lancamentos?q="+strings.Repeat("a", 41), "127.0.0.1:8080", token)
	if src.filter.Text != "" {
		t.Errorf("texto longo: %q", src.filter.Text)
	}
}

type fakeAI struct {
	calls int
	err   error
}

func (f *fakeAI) Structured(_ context.Context, _ ai.Request, out any) error {
	f.calls++
	if f.err != nil {
		return f.err
	}
	p := out.(*struct {
		Insights []string `json:"insights"`
	})
	p.Insights = []string{"Você gastou menos <b> que a média."}
	return nil
}

func TestComments(t *testing.T) {
	src := &fakeSource{now: time.Date(2026, 11, 20, 15, 0, 0, 0, sp), d: sample()}
	fai := &fakeAI{}
	h, err := dashboard.New(src, dashboard.Options{Token: token, AI: fai})
	if err != nil {
		t.Fatal(err)
	}
	body := get(h, "GET", "/painel?mes=2026-10", "127.0.0.1:8080", token).Body.String()
	i := strings.Index(body, `name="csrf" value="`)
	if i < 0 || fai.calls != 0 || !strings.Contains(body, "Gerar comentários") {
		t.Fatalf("formulário ou chamada ao abrir: %d", fai.calls)
	}
	csrf := body[i+19 : i+19+64]

	post := func(form, site, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(context.Background(), "POST", "/painel/comentarios", strings.NewReader(form))
		r.Host = "127.0.0.1:8080"
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if site != "" {
			r.Header.Set("Sec-Fetch-Site", site)
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		r.AddCookie(&http.Cookie{Name: "finai_painel", Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, c := range []struct{ form, site, origin string }{
		{"mes=2026-10&csrf=" + csrf, "cross-site", ""},
		{"mes=2026-10&csrf=" + csrf, "", ""},
		{"mes=2026-10&csrf=errado", "same-origin", ""},
		{"mes=2026-10&csrf=" + csrf, "same-origin", "http://evil.example"},
	} {
		if w := post(c.form, c.site, c.origin); w.Code != 403 {
			t.Errorf("%+v: %d", c, w.Code)
		}
	}
	if fai.calls != 0 {
		t.Fatal("chamou a IA sem passar nas proteções")
	}
	w := post("mes=2026-10&csrf="+csrf, "same-origin", "http://127.0.0.1:8080")
	if w.Code != 303 || w.Header().Get("Location") != "/painel?mes=2026-10#comentarios" || fai.calls != 1 || src.reports != 1 {
		t.Fatalf("POST: %d %q calls=%d", w.Code, w.Header().Get("Location"), fai.calls)
	}
	body = get(h, "GET", "/painel?mes=2026-10", "127.0.0.1:8080", token).Body.String()
	if !strings.Contains(body, "Você gastou menos &lt;b&gt; que a média.") || !strings.Contains(body, "Gerar de novo") || fai.calls != 1 {
		t.Error("comentário guardado")
	}
	// outro mês não tem; erro da IA vira mensagem
	fai.err = ai.ErrBudgetExceeded
	post("mes=2026-09&csrf="+csrf, "same-origin", "")
	body = get(h, "GET", "/painel?mes=2026-09", "127.0.0.1:8080", token).Body.String()
	if !strings.Contains(body, "teto mensal da IA") {
		t.Error("erro da IA")
	}
	// sem IA: sem formulário e POST recusado
	h2, _ := newHandler(t)
	if strings.Contains(get(h2, "GET", "/painel", "127.0.0.1:8080", token).Body.String(), "Gerar comentários") {
		t.Error("botão sem IA")
	}
	if w := get(h2, "POST", "/painel/comentarios", "127.0.0.1:8080", token); w.Code != 405 {
		t.Errorf("POST sem IA: %d", w.Code)
	}
}

func TestRenderFile(t *testing.T) {
	h, src := newHandler(t)
	d := sample()
	d.Attention = []app.Attention{
		{Rule: "reserva", Severity: app.SevWarning, Title: "Reserva de 2,0 meses", Detail: "x"},
		{Rule: "assinatura", Severity: app.SevInfo, Title: "Netflix parece uma conta fixa", Detail: "y", Text: "netflix"},
	}
	src.d = d
	for _, summary := range []bool{false, true} {
		out, err := h.RenderFile(t.Context(), time.Date(2026, 11, 15, 0, 0, 0, 0, sp), summary)
		if err != nil {
			t.Fatal(err)
		}
		body := string(out)
		for _, want := range []string{`<style>`, `<script>`, `id="aba-geral"`, `id="aba-gastos"`, `id="aba-compromissos"`, `id="aba-atencao"`, `href="#gastos"`, "Reserva de 2,0 meses", "Content-Security-Policy"} {
			if !strings.Contains(body, want) {
				t.Errorf("resumido=%v: falta %q", summary, want)
			}
		}
		for _, bad := range []string{token, "/painel/static", `action="/painel`, `href="/painel`, "Gerar comentários", "Lançamentos</a>"} {
			if strings.Contains(body, bad) {
				t.Errorf("resumido=%v: não devia ter %q", summary, bad)
			}
		}
		if summary == strings.Contains(body, "Netflix") {
			t.Errorf("resumido=%v: assinatura", summary)
		}
		if !src.last.Month.From.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, sp)) {
			t.Errorf("mês: %v", src.last.Month)
		}
	}
}
