package dashboard_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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
	now  time.Time
	d    app.Dashboard
	last app.DashboardQuery
	err  error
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
