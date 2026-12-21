package telegram

import (
	"context"
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
	"github.com/lucasvieira-tx/finAi-core/internal/domain/money"
)

// Consultas da Fase 6 (ADR 0013): /gastos, /receitas e /extrato com filtros.

const (
	usageExpenses = "/gastos [período] [#categoria] [@conta] [texto]"
	usageIncomes  = "/receitas [período] [#categoria] [@conta] [texto]"
	usageStmt     = "/extrato [período] [#categoria] [@conta] [texto]"
	periodHelp    = "Períodos: <code>hoje</code>, <code>ontem</code>, <code>semana</code>, <code>mês passado</code>, " +
		"<code>dezembro</code>, <code>2026</code>, <code>30d</code>, <code>01/12 a 15/12</code>."
	topCategories = 5
)

// maxEncoded é o espaço para o filtro no CallbackData: "extrato:999:" e "ed:pick:999:" usam 12
// dos 64 bytes.
const maxEncoded = 64 - 12

// encodeFilter grava o filtro no botão: "k~aammdd~aammdd~cat~conta~texto" (ids em base 36, o
// segundo dia é o último incluído). Se não couber, guarda em memória e devolve "@n": o botão
// deixa de funcionar quando o app reinicia (o bot pede para repetir o comando).
func (d *Dispatcher) encodeFilter(f app.Filter) string {
	k := "x"
	switch f.Kind {
	case app.KindExpense:
		k = "e"
	case app.KindIncome:
		k = "i"
	}
	enc := strings.Join([]string{
		k, f.Period.From.Format("060102"), f.Period.To.AddDate(0, 0, -1).Format("060102"),
		strconv.FormatInt(f.CategoryID, 36), strconv.FormatInt(f.AccountID, 36), f.Text,
	}, "~")
	if len(enc) <= maxEncoded && !strings.ContainsAny(f.Text, ":~") {
		return enc
	}
	return "@" + strconv.Itoa(d.filters.put(f))
}

// decodeFilter faz o caminho inverso. Os nomes (Category, Account) não voltam: o cabeçalho
// usa os ids.
func (d *Dispatcher) decodeFilter(s string, loc *time.Location) (app.Filter, bool) {
	if n, ok := strings.CutPrefix(s, "@"); ok {
		i, err := strconv.Atoi(n)
		if err != nil {
			return app.Filter{}, false
		}
		return d.filters.get(i)
	}
	p := strings.SplitN(s, "~", 6)
	if len(p) != 6 {
		return app.Filter{}, false
	}
	var f app.Filter
	switch p[0] {
	case "e":
		f.Kind = app.KindExpense
	case "i":
		f.Kind = app.KindIncome
	case "x":
	default:
		return app.Filter{}, false
	}
	from, err1 := time.ParseInLocation("060102", p[1], loc)
	last, err2 := time.ParseInLocation("060102", p[2], loc)
	cat, err3 := strconv.ParseInt(p[3], 36, 64)
	acc, err4 := strconv.ParseInt(p[4], 36, 64)
	if err := errors.Join(err1, err2, err3, err4); err != nil || last.Before(from) {
		return app.Filter{}, false
	}
	f.Period = app.Period{From: from, To: last.AddDate(0, 0, 1)}
	f.CategoryID, f.AccountID, f.Text = cat, acc, p[5]
	return f, true
}

// filterCache guarda os filtros que não cabem no botão (os últimos 200).
type filterCache struct {
	mu   sync.Mutex
	next int
	m    map[int]app.Filter
}

const filterCacheSize = 200

func (c *filterCache) put(f app.Filter) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[int]app.Filter{}
	}
	c.next++
	c.m[c.next] = f
	delete(c.m, c.next-filterCacheSize)
	return c.next
}

func (c *filterCache) get(i int) (app.Filter, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f, ok := c.m[i]
	return f, ok
}

// ---- /gastos e /receitas ----

func (h *ledgerHandlers) summary(kind app.Kind) HandlerFunc {
	return func(ctx context.Context, c *Ctx) error {
		f, err := h.l.ParseFilter(ctx, kind, c.Args)
		if err != nil {
			return queryError(err)
		}
		s, err := h.l.Summarize(ctx, f)
		if err != nil {
			return err
		}
		return c.Reply(ctx, h.summaryReply(c.d, s))
	}
}

func (h *ledgerHandlers) summaryReply(d *Dispatcher, s app.Summary) Reply {
	now := h.now()
	f := s.Filter
	icon, title, none := "💸", "Gastos", "Nenhum gasto"
	if f.Kind == app.KindIncome {
		icon, title, none = "💰", "Receitas", "Nenhuma receita"
	}
	label := f.Period.Label(now, h.loc)
	var b strings.Builder
	fmt.Fprintf(&b, "%s <b>%s · %s</b>", icon, title, html.EscapeString(label))
	if fl := filterLine(f); fl != "" {
		b.WriteString("\n" + fl)
	}
	if s.Total.Count == 0 {
		fmt.Fprintf(&b, "\n\n%s em %s.", none, html.EscapeString(label))
		return Reply{Text: b.String()}
	}
	fmt.Fprintf(&b, "\n<b>%s</b> em %d %s", money.Format(s.Total.Cents), s.Total.Count, plural(s.Total.Count, "lançamento", "lançamentos"))
	if c := comparison(s.Total.Cents, s.Previous.Cents); c != "" {
		fmt.Fprintf(&b, "\n%s vs. %s (%s)", c, html.EscapeString(s.PrevPeriod.Label(now, h.loc)), money.Format(s.Previous.Cents))
	}
	if len(s.Categories) > 1 || (len(s.Categories) == 1 && f.CategoryID == 0) {
		b.WriteString("\n")
		for i, ct := range s.Categories {
			if i == topCategories {
				var rest int64
				for _, r := range s.Categories[i:] {
					rest += r.Cents
				}
				n := len(s.Categories) - i
				fmt.Fprintf(&b, "\n… e mais %d %s: %s", n, plural(int64(n), "categoria", "categorias"), money.Format(rest))
				break
			}
			fmt.Fprintf(&b, "\n%d. %s — %s · %d%%", i+1, html.EscapeString(ct.Name), money.Format(ct.Cents), percent(ct.Cents, s.Total.Cents))
		}
	}
	row := []Button{{Text: "📋 Lançamentos", Data: "extrato:0:" + d.encodeFilter(f)}}
	if _, ok := d.callbacks["rel"]; ok && f.CategoryID == 0 && f.AccountID == 0 && f.Text == "" && f.Period.IsMonth(now, h.loc) {
		row = append(row, Button{Text: "📊 Relatório", Data: reportData(f.Period, h.loc)})
	}
	return Reply{Text: b.String(), Buttons: [][]Button{row}}
}

// filterLine: "🏷️ Alimentação · 🏦 Nubank · 🔎 “uber”" (vazio sem filtros).
func filterLine(f app.Filter) string {
	var parts []string
	if f.CategoryID != 0 {
		name := f.Category
		if name == "" {
			name = "categoria filtrada"
		}
		parts = append(parts, "🏷️ "+html.EscapeString(name))
	}
	if f.AccountID != 0 {
		name := f.Account
		if name == "" {
			name = "conta filtrada"
		}
		parts = append(parts, "🏦 "+html.EscapeString(name))
	}
	if f.Text != "" {
		parts = append(parts, "🔎 “"+html.EscapeString(f.Text)+"”")
	}
	return strings.Join(parts, " · ")
}

// comparison: "▲ 12%", "▼ 5%", "= igual", ou "" sem base para comparar.
func comparison(cur, prev int64) string {
	switch {
	case prev == 0:
		return ""
	case cur == prev:
		return "= igual"
	case cur > prev:
		return fmt.Sprintf("▲ %d%%", percent(cur-prev, prev))
	default:
		return fmt.Sprintf("▼ %d%%", percent(prev-cur, prev))
	}
}

// percent arredonda part/total para o inteiro mais próximo.
func percent(part, total int64) int64 {
	if total == 0 {
		return 0
	}
	return (part*200 + total) / (2 * total)
}

func queryError(err error) error {
	switch {
	case errors.Is(err, app.ErrPeriodTooLong):
		return Userf("Período longo demais: até 2 anos.")
	case errors.Is(err, app.ErrPeriodFuture):
		return Userf("Esse período ainda não começou.")
	case errors.Is(err, app.ErrPeriodReversed):
		return Userf("O fim do período está antes do início. Ex.: <code>01/12 a 15/12</code>.")
	case errors.Is(err, app.ErrQueryText):
		return Userf("O texto de busca pode ter até %d caracteres. %s", app.MaxQueryText, periodHelp)
	}
	return ledgerError(err)
}
