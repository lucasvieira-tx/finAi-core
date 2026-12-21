package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
	"github.com/lucasvieira-tx/finAi-core/internal/domain/money"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// Limites do relatório (ADR 0013 §5).
const (
	ReportMonths      = 6   // meses no gráfico de receitas × despesas
	ReportLargest     = 3   // maiores gastos no texto
	MaxInsights       = 5   // frases
	MaxInsightLen     = 160 // caracteres por frase
	reportAvgMonths   = 3   // média das categorias
	maxInsightsTokens = 500
)

// CategoryReport é uma categoria de despesa no relatório.
type CategoryReport struct {
	CategoryTotal
	PrevCents int64 // no período anterior (o mesmo trecho, se o mês não acabou)
	AvgCents  int64 // média dos 3 meses inteiros anteriores
}

// LargeExpense é um dos maiores gastos do mês.
type LargeExpense struct {
	ID          int64
	Cents       int64
	Description string
	Category    string
	OccurredAt  time.Time
}

// MonthTotals são as receitas e despesas de um mês (gráfico de evolução).
type MonthTotals struct {
	Month           time.Time // dia 1, no fuso
	Income, Expense int64
}

// ClosedBill é uma fatura de cartão que fechou no mês do relatório.
type ClosedBill struct {
	Account    string
	Closing    time.Time
	Due        time.Time
	TotalCents int64
}

// Report é o conteúdo do /relatorio de um mês. Só traz agregados e os maiores gastos.
type Report struct {
	Period, PrevPeriod      Period
	Partial                 bool // o mês ainda não acabou
	Income, Expense         Totals
	PrevIncome, PrevExpense Totals
	Categories              []CategoryReport // despesas, maior primeiro
	Largest                 []LargeExpense
	Months                  []MonthTotals // ReportMonths, do mais antigo ao do relatório
	Bills                   []ClosedBill
}

// Balance é receitas − despesas do mês.
func (r Report) Balance() int64 { return r.Income.Cents - r.Expense.Cents }

// PrevBalance é o saldo do período anterior.
func (r Report) PrevBalance() int64 { return r.PrevIncome.Cents - r.PrevExpense.Cents }

// Report monta o relatório do mês p (um período de ParseMonth).
func (l *Ledger) Report(ctx context.Context, p Period) (Report, error) {
	r := Report{Period: p, PrevPeriod: p.Previous(l.loc), Partial: p.To.Before(p.From.AddDate(0, 1, 0))}
	var err error
	sum := func(k Kind, per Period) Totals {
		if err != nil {
			return Totals{}
		}
		var t Totals
		t, err = l.Sum(ctx, Filter{Kind: k}, per)
		return t
	}
	r.Income, r.Expense = sum(KindIncome, p), sum(KindExpense, p)
	r.PrevIncome, r.PrevExpense = sum(KindIncome, r.PrevPeriod), sum(KindExpense, r.PrevPeriod)
	if err != nil {
		return Report{}, err
	}
	if r.Categories, err = l.reportCategories(ctx, p, r.PrevPeriod); err != nil {
		return Report{}, err
	}
	if r.Largest, err = l.largest(ctx, p); err != nil {
		return Report{}, err
	}
	if r.Months, err = l.monthTotals(ctx, p); err != nil {
		return Report{}, err
	}
	if r.Bills, err = l.closedBills(ctx, p); err != nil {
		return Report{}, err
	}
	return r, nil
}

func (l *Ledger) reportCategories(ctx context.Context, p, prev Period) ([]CategoryReport, error) {
	f := Filter{Kind: KindExpense}
	cur, err := l.ByCategory(ctx, f, p)
	if err != nil {
		return nil, err
	}
	prevCats, err := l.ByCategory(ctx, f, prev)
	if err != nil {
		return nil, err
	}
	avgFrom := p.From.AddDate(0, -reportAvgMonths, 0)
	avgCats, err := l.ByCategory(ctx, f, Period{From: avgFrom, To: p.From})
	if err != nil {
		return nil, err
	}
	index := func(cs []CategoryTotal) map[int64]int64 {
		m := make(map[int64]int64, len(cs))
		for _, c := range cs {
			m[c.ID] = c.Cents
		}
		return m
	}
	prevBy, avgBy := index(prevCats), index(avgCats)
	out := make([]CategoryReport, len(cur))
	for i, c := range cur {
		out[i] = CategoryReport{CategoryTotal: c, PrevCents: prevBy[c.ID], AvgCents: avgBy[c.ID] / reportAvgMonths}
	}
	return out, nil
}

func (l *Ledger) largest(ctx context.Context, p Period) ([]LargeExpense, error) {
	rows, err := l.store.ListLargestExpenses(ctx, sqlcgen.ListLargestExpensesParams{PeriodFrom: p.From.UTC(), PeriodTo: p.To.UTC(), Lim: ReportLargest})
	if err != nil {
		return nil, fmt.Errorf("app: maiores gastos: %w", err)
	}
	out := make([]LargeExpense, len(rows))
	for i, r := range rows {
		cat := deref(r.CategoryName)
		if r.ParentCategoryName != nil {
			cat = *r.ParentCategoryName + " › " + cat
		}
		out[i] = LargeExpense{ID: r.ID, Cents: r.AmountCents, Description: r.Description, Category: cat, OccurredAt: r.OccurredAt}
	}
	return out, nil
}

func (l *Ledger) monthTotals(ctx context.Context, p Period) ([]MonthTotals, error) {
	from := p.From.AddDate(0, -(ReportMonths - 1), 0)
	rows, err := l.store.SumByMonth(ctx, sqlcgen.SumByMonthParams{Tz: l.loc.String(), PeriodFrom: from.UTC(), PeriodTo: p.To.UTC()})
	if err != nil {
		return nil, fmt.Errorf("app: totais por mês: %w", err)
	}
	out := make([]MonthTotals, ReportMonths)
	for i := range out {
		out[i].Month = from.AddDate(0, i, 0)
	}
	for _, r := range rows {
		y, m, _ := r.Month.Time.Date()
		i := (y-from.Year())*12 + int(m-from.Month())
		if i < 0 || i >= len(out) {
			continue
		}
		switch Kind(r.Kind) {
		case KindIncome:
			out[i].Income += r.Cents
		case KindExpense:
			out[i].Expense += r.Cents
		}
	}
	return out, nil
}

// closedBills são as faturas dos cartões que fecharam dentro do mês (até hoje).
func (l *Ledger) closedBills(ctx context.Context, p Period) ([]ClosedBill, error) {
	accs, err := l.Accounts(ctx)
	if err != nil {
		return nil, err
	}
	var out []ClosedBill
	for _, a := range accs {
		if !a.IsCard() {
			continue
		}
		b := a.billWindow(p.From.Year(), p.From.Month(), l.loc)
		if !p.Contains(b.Closing) {
			continue
		}
		total, err := l.periodTotal(ctx, a.ID, b.Start, b.End)
		if err != nil {
			return nil, err
		}
		out = append(out, ClosedBill{Account: a.Name, Closing: b.Closing, Due: b.Due, TotalCents: total})
	}
	return out, nil
}

// PercentChange é a variação percentual de prev para cur, arredondada; ok = false sem base (prev = 0).
func PercentChange(cur, prev int64) (pct int64, ok bool) {
	if prev == 0 {
		return 0, false
	}
	d := (cur - prev) * 100
	if d >= 0 {
		return (d + prev/2) / prev, true
	}
	return -((-d + prev/2) / prev), true
}

// ErrNoInsights: a IA respondeu, mas nenhuma frase passou na validação.
var ErrNoInsights = errors.New("nenhum insight válido")

// Insights pede à IA de 3 a 5 frases sobre o relatório. A IA recebe só agregados: nomes de
// categoria, totais, a média dos 3 meses anteriores e a variação (ADR 0013 §5). Nunca
// descrições, contas ou lançamentos.
func Insights(ctx context.Context, client StructuredAI, r Report, now time.Time, loc *time.Location) ([]string, error) {
	var out struct {
		Insights []string `json:"insights"`
	}
	err := client.Structured(ctx, ai.Request{
		Purpose: ai.PurposeInsights, System: insightsPrompt, User: insightsInput(r, now, loc),
		SchemaName: "insights", Schema: insightsSchema, MaxOutputTokens: maxInsightsTokens,
	}, &out)
	if err != nil {
		return nil, err
	}
	return validInsights(out.Insights)
}

const insightsPrompt = `Você é um assistente financeiro pessoal. Escreva de 3 a 5 observações curtas, em português do Brasil, sobre o mês do usuário, usando só os números recebidos.
Regras:
- Cada observação é uma frase de no máximo 140 caracteres, sem emoji, sem markdown, sem HTML.
- Destaque mudanças relevantes (categorias acima ou abaixo da média dos 3 meses anteriores), o saldo do mês e o peso das maiores categorias.
- Se o mês ainda não acabou, compare com cuidado (os dados são parciais).
- Valores em reais no formato R$ 1.234,56. Não invente números nem categorias.
- Pode dar uma sugestão prática curta, sem julgar.`

var insightsSchema = map[string]any{
	"type":                 "object",
	"additionalProperties": false,
	"required":             []string{"insights"},
	"properties": map[string]any{
		"insights": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
	},
}

// insightsInput é o texto com os agregados enviado à IA.
func insightsInput(r Report, now time.Time, loc *time.Location) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Mês: %s", r.Period.Label(now, loc))
	if r.Partial {
		fmt.Fprintf(&b, " (parcial: %d dias de %d)", r.Period.Days(), daysBetween(r.Period.From, r.Period.From.AddDate(0, 1, 0)))
	}
	fmt.Fprintf(&b, "\nReceitas: %s (anterior: %s)\n", money.Format(r.Income.Cents), money.Format(r.PrevIncome.Cents))
	fmt.Fprintf(&b, "Despesas: %s em %d lançamentos (anterior: %s)\n", money.Format(r.Expense.Cents), r.Expense.Count, money.Format(r.PrevExpense.Cents))
	fmt.Fprintf(&b, "Saldo do mês: %s\n", money.Format(r.Balance()))
	b.WriteString("Despesas por categoria (total do mês; média dos 3 meses anteriores; variação):\n")
	for i, c := range r.Categories {
		if i == 12 {
			break
		}
		fmt.Fprintf(&b, "- %s: %s; média %s", c.Name, money.Format(c.Cents), money.Format(c.AvgCents))
		if pct, ok := PercentChange(c.Cents, c.AvgCents); ok {
			fmt.Fprintf(&b, "; %+d%%", pct)
		} else {
			b.WriteString("; sem histórico")
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// validInsights limpa as frases: tira quebras e caracteres de controle, descarta vazias, corta
// as longas numa palavra e fica com até MaxInsights.
func validInsights(in []string) ([]string, error) {
	var out []string
	for _, s := range in {
		s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
		if s == "" {
			continue
		}
		if r := []rune(s); len(r) > MaxInsightLen {
			cut := string(r[:MaxInsightLen-1])
			if i := strings.LastIndexByte(cut, ' '); i > MaxInsightLen/2 {
				cut = cut[:i]
			}
			s = strings.TrimRight(cut, " ,;:.") + "…"
		}
		out = append(out, s)
		if len(out) == MaxInsights {
			break
		}
	}
	if len(out) == 0 {
		return nil, ErrNoInsights
	}
	return out, nil
}
