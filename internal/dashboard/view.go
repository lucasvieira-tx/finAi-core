package dashboard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
	"github.com/lucasvieira-tx/finAi-core/internal/domain/money"
)

// MaxMonthsBack é até quantos meses para trás o seletor de mês vai.
const MaxMonthsBack = 24

// tab é uma aba do painel.
type tab struct {
	Path  string // depois de Prefix ("" = visão geral)
	Name  string
	Short string // no celular
	tmpl  string
}

var tabs = []tab{
	{Path: "", Name: "Visão geral", Short: "Geral", tmpl: "overview"},
	{Path: "/gastos", Name: "Para onde vai", Short: "Gastos", tmpl: "spending"},
	{Path: "/compromissos", Name: "Compromissos", Short: "Futuro", tmpl: "commitments"},
	{Path: "/atencao", Name: "Atenção", Short: "Atenção", tmpl: "attention"},
	{Path: "/lancamentos", Name: "Lançamentos", Short: "Lista", tmpl: "transactions"},
}

// Query são os filtros da URL (?mes=2026-11&conta=3&cat=7).
type Query struct {
	Month    time.Time // dia 1, no fuso
	Account  int64
	Category int64
	// Só na aba Lançamentos:
	Text string   // trecho da descrição
	Kind app.Kind // "" = todos
	Page int      // a partir de 0
}

func (q Query) values() url.Values {
	v := url.Values{}
	v.Set("mes", q.Month.Format("2006-01"))
	if q.Account != 0 {
		v.Set("conta", strconv.FormatInt(q.Account, 10))
	}
	if q.Category != 0 {
		v.Set("cat", strconv.FormatInt(q.Category, 10))
	}
	if q.Text != "" {
		v.Set("q", q.Text)
	}
	if q.Kind != "" {
		v.Set("tipo", kindParam[q.Kind])
	}
	if q.Page > 0 {
		v.Set("pag", strconv.Itoa(q.Page+1))
	}
	return v
}

var kindParam = map[app.Kind]string{app.KindExpense: "despesa", app.KindIncome: "receita", app.KindTransfer: "transferencia"}

// base são só os filtros que valem em todas as abas.
func (q Query) base() Query { return Query{Month: q.Month, Account: q.Account, Category: q.Category} }

// parseQuery lê os filtros; valores inválidos voltam ao padrão (mês atual, todas).
func parseQuery(v url.Values, now time.Time, loc *time.Location) Query {
	cur := firstDay(now, loc)
	q := Query{Month: cur}
	if m, err := time.ParseInLocation("2006-01", v.Get("mes"), loc); err == nil && !m.After(cur) && !m.Before(cur.AddDate(0, -MaxMonthsBack, 0)) {
		q.Month = m
	}
	q.Account, _ = strconv.ParseInt(v.Get("conta"), 10, 64)
	q.Category, _ = strconv.ParseInt(v.Get("cat"), 10, 64)
	q.Account, q.Category = max(q.Account, 0), max(q.Category, 0)
	if t := strings.Join(strings.Fields(v.Get("q")), " "); len([]rune(t)) <= app.MaxQueryText {
		q.Text = t
	}
	for k, name := range kindParam {
		if v.Get("tipo") == name {
			q.Kind = k
		}
	}
	if n, err := strconv.Atoi(v.Get("pag")); err == nil && n > 1 && n <= 1000 {
		q.Page = n - 1
	}
	return q
}

func firstDay(t time.Time, loc *time.Location) time.Time {
	t = t.In(loc)
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
}

type option struct {
	Value    string
	Label    string
	Selected bool
}

// page é o que os templates recebem.
type page struct {
	Tab        tab
	Tabs       []tab
	Q          Query
	D          app.Dashboard
	Now        time.Time
	Loc        *time.Location
	Months     []option
	Accounts   []option
	Categories []option
	File       bool // o arquivo do /painel arquivo (abas por JS, CSS e JS dentro)
	Summary    bool // arquivo resumido: sem descrições e contas
	CSS        template.CSS
	JS         template.JS
	// Aba Lançamentos:
	Txs  []app.TxView
	More bool
	// Comentários da IA (Visão geral):
	CanComment bool
	CSRF       string
	Comments   *comments
}

// TxPage é o tamanho da página da aba Lançamentos.
const TxPage = 50

// TxLink é a aba Lançamentos com outro filtro (key/val), mantendo os demais.
func (p page) TxLink(key string, val any) string {
	v := p.Q.base().values()
	if p.Tab.Path == "/lancamentos" {
		v = p.Q.values()
		v.Del("pag")
	}
	if s := fmt.Sprint(val); s == "" || s == "0" {
		v.Del(key)
	} else {
		v.Set(key, s)
	}
	return Prefix + "/lancamentos?" + v.Encode()
}

// PageLink é a página n (a partir de 0) da aba Lançamentos.
func (p page) PageLink(n int) string {
	q := p.Q
	q.Page = n
	return Prefix + "/lancamentos?" + q.values().Encode()
}

// Link é o endereço de uma aba com os filtros atuais.
func (p page) Link(path string) string {
	if p.File {
		return "#" + tabID(path)
	}
	return Prefix + path + "?" + p.Q.base().values().Encode()
}

// With é o endereço de uma aba com um filtro trocado (key = mes, conta ou cat).
func (p page) With(path, key string, val any) string {
	v := p.Q.base().values()
	if path == p.Tab.Path {
		v = p.Q.values()
		v.Del("pag")
	}
	s := fmt.Sprint(val)
	if s == "" || s == "0" {
		v.Del(key)
	} else {
		v.Set(key, s)
	}
	return Prefix + path + "?" + v.Encode()
}

// Clear é a aba atual só com o mês (sem conta nem categoria).
func (p page) Clear() string {
	return Prefix + p.Tab.Path + "?" + Query{Month: p.Q.Month}.values().Encode()
}

// MonthLabel é "novembro de 2026".
func (p page) MonthLabel() string { return monthLabel(p.Q.Month) }

func tabID(path string) string {
	if path == "" {
		return "geral"
	}
	return strings.TrimPrefix(path, "/")
}

var monthNames = [...]string{"janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto", "setembro", "outubro", "novembro", "dezembro"}

func monthLabel(t time.Time) string {
	return fmt.Sprintf("%s de %d", monthNames[t.Month()-1], t.Year())
}

func monthShort(t time.Time) string {
	return fmt.Sprintf("%s/%02d", monthNames[t.Month()-1][:3], t.Year()%100)
}

// change é a variação mostrada ao lado de um KPI.
type change struct {
	Text  string // "▲ 12%"
	Class string // good, bad ou flat
	Title string // "vs. R$ 1.000,00"
}

// changeOf compara cur com ref. upGood diz se subir é bom (receita) ou ruim (despesa).
func changeOf(cur, ref int64, upGood bool, label string) change {
	pct, ok := app.PercentChange(cur, ref)
	if !ok {
		return change{}
	}
	c := change{Title: label + " " + money.Format(ref)}
	switch {
	case pct > 0:
		c.Text = fmt.Sprintf("▲ %d%%", pct)
		c.Class = map[bool]string{true: "good", false: "bad"}[upGood]
	case pct < 0:
		c.Text = fmt.Sprintf("▼ %d%%", -pct)
		c.Class = map[bool]string{true: "bad", false: "good"}[upGood]
	default:
		c.Text, c.Class = "= 0%", "flat"
	}
	return c
}

type attnArgs struct {
	Page  page
	Items []app.Attention
}

// deltas são as duas comparações de um KPI.
type deltas struct{ Prev, Avg change }

func deltaPair(cur, prev, avg int64, upGood, history bool) deltas {
	out := deltas{Prev: changeOf(cur, prev, upGood, "mês anterior:")}
	if history {
		out.Avg = changeOf(cur, avg, upGood, "média de 3 meses:")
	}
	return out
}

func accountType(t app.AccountType) string {
	switch t {
	case app.AccountCard:
		return "Cartão"
	case app.AccountSavings:
		return "Poupança"
	case app.AccountWallet:
		return "Carteira"
	default:
		return "Conta"
	}
}

func tenths(n int64) string {
	return fmt.Sprintf("%d,%d", n/10, n%10)
}

var funcs = template.FuncMap{
	"brl":         money.Format,
	"month":       monthLabel,
	"monthShort":  monthShort,
	"day":         func(t time.Time) string { return t.Format("02/01") },
	"change":      changeOf,
	"tenths":      tenths,
	"neg":         func(n int64) bool { return n < 0 },
	"abs":         func(n int64) int64 { return max(n, -n) },
	"add":         func(a, b int) int { return a + b },
	"tabID":       tabID,
	"deltaPair":   deltaPair,
	"rateOK":      func(d app.Dashboard) bool { _, ok := d.SavingsRate(); return ok },
	"rate":        func(d app.Dashboard) int64 { v, _ := d.SavingsRate(); return v },
	"reserveOK":   func(d app.Dashboard) bool { _, ok := d.ReserveTenths(); return ok },
	"reserve":     func(d app.Dashboard) int64 { v, _ := d.ReserveTenths(); return v },
	"committedOK": func(d app.Dashboard) bool { _, ok := d.CommittedPct(); return ok },
	"committed":   func(d app.Dashboard) int64 { v, _ := d.CommittedPct(); return v },
	"accountType": accountType,
	"heat":        heatClass,
	"severity":    severity,
	"attnArgs":    func(p page, items []app.Attention) attnArgs { return attnArgs{Page: p, Items: items} },
	"sub":         func(a, b int64) int64 { return a - b },
	"weekday":     func(i int) string { return [...]string{"seg", "ter", "qua", "qui", "sex", "sáb", "dom"}[i] },
	"pctOf":       pctOf,
	"lastFixed":   lastFixed,
}

func pctOf(part, total int64) int64 {
	if total <= 0 {
		return 0
	}
	return (part*100 + total/2) / total
}

func lastFixed(d app.Dashboard) int64 {
	if len(d.Months) == 0 {
		return 0
	}
	return d.Months[len(d.Months)-1].Fixed
}

func parseTemplates() (*template.Template, error) {
	t, err := template.New("painel").Funcs(funcs).ParseFS(files, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("dashboard: templates: %w", err)
	}
	return t, nil
}

// build monta a página da aba com os dados.
func (h *Handler) build(ctx context.Context, t tab, q Query) (page, error) {
	now, loc := h.src.Now(), h.src.Location()
	d, err := h.src.Dashboard(ctx, app.DashboardQuery{
		Month: app.MonthPeriod(q.Month, now, loc), AccountID: q.Account, CategoryID: q.Category,
	})
	if errors.Is(err, app.ErrNotFound) {
		// filtro de conta ou categoria que não existe (mais): sem ele
		q.Account, q.Category = 0, 0
		d, err = h.src.Dashboard(ctx, app.DashboardQuery{Month: app.MonthPeriod(q.Month, now, loc)})
	}
	if err != nil {
		return page{}, err
	}
	p := page{Tab: t, Tabs: tabs, Q: q, D: d, Now: now, Loc: loc, CanComment: h.ai != nil, CSRF: h.csrf}
	if c, ok := h.monthComments(q.Month); ok {
		p.Comments = &c
	}
	if t.tmpl == "transactions" {
		f := app.Filter{Period: d.Query.Month, Kind: q.Kind, CategoryID: d.Query.CategoryID, AccountID: d.Query.AccountID, Text: q.Text}
		if p.Txs, p.More, err = h.src.Find(ctx, f, q.Page, TxPage); err != nil {
			return page{}, err
		}
	}
	cur := firstDay(now, loc)
	for i := range MaxMonthsBack + 1 {
		m := cur.AddDate(0, -i, 0)
		p.Months = append(p.Months, option{Value: m.Format("2006-01"), Label: monthLabel(m), Selected: m.Equal(q.Month)})
	}
	accs, err := h.src.Accounts(ctx)
	if err != nil {
		return page{}, err
	}
	for _, a := range accs {
		p.Accounts = append(p.Accounts, option{Value: strconv.FormatInt(a.ID, 10), Label: a.Name, Selected: a.ID == q.Account})
	}
	cats, err := h.src.Categories(ctx, app.KindExpense)
	if err != nil {
		return page{}, err
	}
	for _, c := range cats {
		label := c.Name
		if c.Parent != "" {
			label = c.Parent + " › " + c.Name
		}
		p.Categories = append(p.Categories, option{Value: strconv.FormatInt(c.ID, 10), Label: label, Selected: c.ID == q.Category})
	}
	return p, nil
}

func (h *Handler) page(t tab) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != Prefix+t.Path {
			notFound(w)
			return
		}
		q := parseQuery(r.URL.Query(), h.src.Now(), h.src.Location())
		p, err := h.build(r.Context(), t, q)
		if err != nil {
			h.fail(w, err)
			return
		}
		h.render(w, t.tmpl, p)
	}
}

func (h *Handler) render(w http.ResponseWriter, name string, p page) {
	var buf bytes.Buffer
	if err := h.tmpl.ExecuteTemplate(&buf, name, p); err != nil {
		h.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = buf.WriteTo(w)
}

func (h *Handler) fail(w http.ResponseWriter, err error) {
	h.log.Error("painel falhou", "route", "painel", "err", err)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusInternalServerError)
	_, _ = w.Write([]byte("Não consegui montar o painel agora. Tente de novo em instantes.\n"))
}
