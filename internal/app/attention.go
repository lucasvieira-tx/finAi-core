package app

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/domain/money"
)

// Limiares dos pontos de atenção (ADR 0018 §4). Mudar um número aqui muda a regra.
const (
	AttnCategoryPct      = 30     // categoria acima da média de 3 meses, em %
	AttnCategoryMinCents = 50_00  // … e pelo menos isto a mais
	AttnCategoryHighPct  = 60     // a partir daqui, mais sério
	AttnBudgetPct        = 80     // orçamento usado
	AttnReserveTenths    = 30     // reserva abaixo de 3,0 meses
	AttnReserveLowTenths = 10     // abaixo de 1,0 mês, crítico
	AttnCommittedPct     = 30     // comprometido acima de 30% da renda
	AttnCommittedHighPct = 50     // a partir daqui, mais sério
	AttnRecurrencePct    = 10     // recorrência mais cara que a anterior, em %
	AttnOutlierTimes     = 3      // gasto ≥ 3× a mediana da categoria…
	AttnOutlierMinCount  = 5      // … com pelo menos 5 gastos na categoria em 6 meses
	AttnOutlierMinCents  = 100_00 // e de pelo menos R$ 100
	AttnSubscriptionPct  = 5      // assinatura: valor até 5% diferente…
	AttnSubscriptionRuns = 3      // … em 3 meses seguidos
	attnOutlierMonths    = 6      // janela da mediana
	attnSubscriptionMin  = 5_00   // assinatura de pelo menos R$ 5
	attnMaxSubscriptions = 5      // no máximo 5 sugestões de assinatura
	attnMaxOutliers      = 5      // e de gastos fora do padrão
)

// Gravidade de um ponto de atenção (a ordem na página).
type Severity int

// Gravidades.
const (
	SevInfo Severity = iota
	SevWarning
	SevSerious
	SevCritical
)

// Attention é um ponto de atenção: o que aconteceu, o número que explica e para onde olhar.
type Attention struct {
	Rule     string // categoria, orcamento, sobra, reserva, comprometido, recorrencia, fora-do-padrao, assinatura
	Severity Severity
	Title    string // "Alimentação 38% acima da média"
	Detail   string // "R$ 1.240,00 em novembro; a média de 3 meses é R$ 900,00."
	// Para os lançamentos que explicam (zero = sem link):
	CategoryID int64
	Text       string // trecho da descrição
	Tab        string // "" = lançamentos; "compromissos"
	weight     int64  // desempate: maior primeiro
}

// attentionFor calcula os pontos de atenção do painel d (regras puras, sem banco).
func attentionFor(d Dashboard, budgets []BudgetStatus, recs []Recurrence, loc *time.Location) []Attention {
	var out []Attention
	p := d.Query.Month
	month := monthNamePT(p.From.In(loc))
	filtered := d.Query.AccountID != 0 || d.Query.CategoryID != 0

	// 1. categoria acima da média
	for _, c := range d.Categories {
		if c.AvgCents <= 0 || c.ID == 0 {
			continue
		}
		pct, _ := PercentChange(c.Cents, c.AvgCents)
		if pct < AttnCategoryPct || c.Cents-c.AvgCents < AttnCategoryMinCents {
			continue
		}
		sev := SevWarning
		if pct >= AttnCategoryHighPct {
			sev = SevSerious
		}
		out = append(out, Attention{
			Rule: "categoria", Severity: sev, CategoryID: c.ID, weight: c.Cents - c.AvgCents,
			Title:  fmt.Sprintf("%s %d%% acima da média", c.Name, pct),
			Detail: fmt.Sprintf("%s em %s; a média dos 3 meses anteriores é %s.", money.Format(c.Cents), month, money.Format(c.AvgCents)),
		})
	}

	// 2. orçamentos
	for _, b := range budgets {
		var a Attention
		switch {
		case b.Pct >= 100:
			a = Attention{Severity: SevSerious, Title: fmt.Sprintf("Orçamento de %s estourado", b.Category),
				Detail: fmt.Sprintf("%s de %s (%d%%): passou %s.", money.Format(b.Spent.Cents), money.Format(b.LimitCents), b.Pct, money.Format(b.Over()))}
		case b.Pct >= AttnBudgetPct:
			a = Attention{Severity: SevWarning, Title: fmt.Sprintf("Orçamento de %s em %d%%", b.Category, b.Pct),
				Detail: fmt.Sprintf("%s de %s; faltam %s.", money.Format(b.Spent.Cents), money.Format(b.LimitCents), money.Format(b.Left()))}
		case b.PaceCents > b.LimitCents:
			a = Attention{Severity: SevWarning, Title: fmt.Sprintf("%s no ritmo de passar do orçamento", b.Category),
				Detail: fmt.Sprintf("%s até agora; no ritmo atual, %s no mês, para um limite de %s.", money.Format(b.Spent.Cents), money.Format(b.PaceCents), money.Format(b.LimitCents))}
		default:
			continue
		}
		a.Rule, a.CategoryID, a.weight = "orcamento", b.CategoryID, b.Pct
		out = append(out, a)
	}

	// 3. sobra negativa
	if d.Savings() < 0 && d.Income+d.Expense > 0 {
		out = append(out, Attention{
			Rule: "sobra", Severity: SevSerious, weight: -d.Savings(),
			Title:  fmt.Sprintf("Gastou mais do que recebeu em %s", month),
			Detail: fmt.Sprintf("Receitas %s, despesas %s: faltaram %s.", money.Format(d.Income), money.Format(d.Expense), money.Format(-d.Savings())),
		})
	}

	if !filtered {
		// 4. reserva
		if t, ok := d.ReserveTenths(); ok && t < AttnReserveTenths {
			sev := SevWarning
			if t < AttnReserveLowTenths {
				sev = SevCritical
			}
			out = append(out, Attention{
				Rule: "reserva", Severity: sev, weight: AttnReserveTenths - t,
				Title:  fmt.Sprintf("Reserva de %d,%d %s", t/10, t%10, map[bool]string{true: "mês", false: "meses"}[t < 20]),
				Detail: fmt.Sprintf("O saldo das contas (%s) cobre %d,%d meses da despesa média (%s). O comum é ter de 3 a 6.", money.Format(max(d.Liquid, 0)), t/10, t%10, money.Format(d.AvgExpense)),
			})
		}
		// 5. comprometido
		if pct, ok := d.CommittedPct(); ok && pct > AttnCommittedPct {
			sev := SevWarning
			if pct > AttnCommittedHighPct {
				sev = SevSerious
			}
			out = append(out, Attention{
				Rule: "comprometido", Severity: sev, Tab: "compromissos", weight: pct,
				Title:  fmt.Sprintf("%d%% da renda já comprometida", pct),
				Detail: fmt.Sprintf("Faturas %s, parcelas %s e contas fixas %s, para uma receita média de %s.", money.Format(d.Commitments.BillsCents), money.Format(d.Commitments.ParcelCents), money.Format(d.Commitments.RecurringCents), money.Format(d.AvgIncome)),
			})
		}
	}

	out = append(out, recurrenceIncreases(d.rows, p)...)
	out = append(out, outliers(d.rows, p, loc)...)
	out = append(out, subscriptions(d.rows, recs, p, loc)...)

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Severity != out[j].Severity {
			return out[i].Severity > out[j].Severity
		}
		return out[i].weight > out[j].weight
	})
	return out
}

// 6. recorrência mais cara que a ocorrência anterior (a mais nova no mês do painel).
func recurrenceIncreases(rows []DashboardTx, p Period) []Attention {
	last := map[int64][]DashboardTx{}
	var ids []int64
	for _, t := range rows { // em ordem de data
		if t.Kind != KindExpense || t.RecurrenceID == 0 {
			continue
		}
		if _, ok := last[t.RecurrenceID]; !ok {
			ids = append(ids, t.RecurrenceID)
		}
		last[t.RecurrenceID] = append(last[t.RecurrenceID], t)
	}
	var out []Attention
	for _, id := range ids {
		ts := last[id]
		if len(ts) < 2 {
			continue
		}
		cur, prev := ts[len(ts)-1], ts[len(ts)-2]
		if !p.Contains(cur.OccurredAt) || prev.Cents <= 0 {
			continue
		}
		pct, _ := PercentChange(cur.Cents, prev.Cents)
		if pct < AttnRecurrencePct {
			continue
		}
		out = append(out, Attention{
			Rule: "recorrencia", Severity: SevWarning, CategoryID: cur.CategoryID, Text: searchText(cur.Description), weight: cur.Cents - prev.Cents,
			Title:  fmt.Sprintf("%s ficou %d%% mais cara", cur.Description, pct),
			Detail: fmt.Sprintf("%s em %s; antes, %s em %s.", money.Format(cur.Cents), cur.OccurredAt.Format("02/01"), money.Format(prev.Cents), prev.OccurredAt.Format("02/01")),
		})
	}
	return out
}

// 7. gasto fora do padrão: ≥ 3× a mediana da categoria (a do lançamento, subcategoria se houver)
// nos 6 meses até o do painel.
func outliers(rows []DashboardTx, p Period, loc *time.Location) []Attention {
	from := p.From.In(loc).AddDate(0, -(attnOutlierMonths - 1), 0)
	byCat := map[int64][]int64{}
	for _, t := range rows {
		if t.Kind == KindExpense && !t.OccurredAt.Before(from) && t.OccurredAt.Before(p.To) {
			byCat[t.CategoryID] = append(byCat[t.CategoryID], t.Cents)
		}
	}
	var out []Attention
	for _, t := range rows {
		vals := byCat[t.CategoryID] // a categoria do lançamento (subcategoria, se houver)
		if t.Kind != KindExpense || !p.Contains(t.OccurredAt) || t.Fixed() || len(vals) < AttnOutlierMinCount || t.Cents < AttnOutlierMinCents {
			continue
		}
		med := median(vals)
		if med <= 0 || t.Cents < AttnOutlierTimes*med {
			continue
		}
		out = append(out, Attention{
			Rule: "fora-do-padrao", Severity: SevInfo, CategoryID: t.CategoryID, Text: searchText(t.Description), weight: t.Cents / med,
			Title:  fmt.Sprintf("Gasto fora do padrão em %s", catName(t)),
			Detail: fmt.Sprintf("%s em %s (%s), %d vezes o gasto típico da categoria (%s).", t.Description, t.OccurredAt.Format("02/01"), money.Format(t.Cents), t.Cents/med, money.Format(med)),
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].weight > out[j].weight })
	return out[:min(len(out), attnMaxOutliers)]
}

func catName(t DashboardTx) string {
	if t.Category != "" {
		return t.Category
	}
	return t.Root
}

func median(v []int64) int64 {
	s := append([]int64(nil), v...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	n := len(s)
	if n == 0 {
		return 0
	}
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

// 8. possível assinatura não cadastrada: a mesma descrição, com valor parecido, em 3 meses
// seguidos terminando no mês do painel (ou no anterior), sem vir de /recorrente.
func subscriptions(rows []DashboardTx, recs []Recurrence, p Period, loc *time.Location) []Attention {
	known := map[string]bool{}
	for _, r := range recs {
		known[placeKey(r.Description)] = true
	}
	type hit struct {
		month time.Time
		t     DashboardTx
	}
	byKey := map[string][]hit{}
	var keys []string
	for _, t := range rows {
		if t.Kind != KindExpense || t.RecurrenceID != 0 || t.Installment || t.Cents < attnSubscriptionMin || !t.OccurredAt.Before(p.To) {
			continue
		}
		k := placeKey(t.Description)
		if k == "" || known[k] {
			continue
		}
		if _, ok := byKey[k]; !ok {
			keys = append(keys, k)
		}
		byKey[k] = append(byKey[k], hit{month: firstOfMonthIn(t.OccurredAt, loc), t: t})
	}
	end := firstOfMonthIn(p.From, loc)
	var out []Attention
	for _, k := range keys {
		hs := byKey[k]
		// um lançamento por mês (o último), e só mês que tem exatamente um
		perMonth := map[time.Time][]DashboardTx{}
		for _, h := range hs {
			perMonth[h.month] = append(perMonth[h.month], h.t)
		}
		for _, last := range []time.Time{end, end.AddDate(0, -1, 0)} {
			var run []DashboardTx
			for i := range AttnSubscriptionRuns {
				ts := perMonth[last.AddDate(0, -i, 0)]
				if len(ts) != 1 {
					break
				}
				run = append(run, ts[0])
			}
			if len(run) < AttnSubscriptionRuns || !similarAmounts(run) {
				continue
			}
			t := run[0]
			out = append(out, Attention{
				Rule: "assinatura", Severity: SevInfo, CategoryID: t.CategoryID, Text: searchText(t.Description), weight: t.Cents,
				Title:  fmt.Sprintf("%s parece uma conta fixa", t.Description),
				Detail: fmt.Sprintf("%s todo mês nos últimos %d meses. Cadastre com /recorrente para ela entrar nos compromissos.", money.Format(t.Cents), AttnSubscriptionRuns),
			})
			break
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].weight > out[j].weight })
	return out[:min(len(out), attnMaxSubscriptions)]
}

func similarAmounts(ts []DashboardTx) bool {
	lo, hi := ts[0].Cents, ts[0].Cents
	for _, t := range ts {
		lo, hi = min(lo, t.Cents), max(hi, t.Cents)
	}
	return (hi-lo)*100 <= lo*AttnSubscriptionPct
}

func firstOfMonthIn(t time.Time, loc *time.Location) time.Time {
	t = t.In(loc)
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
}

// searchText é o trecho de busca de uma descrição para a aba Lançamentos: a primeira palavra
// com 3 letras ou mais, sem acentos ("NETFLIX.COM 123" → "netflix").
func searchText(desc string) string {
	for _, w := range strings.Fields(placeKey(desc)) {
		if r := []rune(w); len(r) >= 3 {
			return string(r[:min(len(r), MaxQueryText)])
		}
	}
	return ""
}

var monthsPT = [...]string{"janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto", "setembro", "outubro", "novembro", "dezembro"}

func monthNamePT(t time.Time) string { return monthsPT[t.Month()-1] }

// MonthName devolve "novembro de 2026".
func MonthName(t time.Time) string { return fmt.Sprintf("%s de %d", monthNamePT(t), t.Year()) }

// Attention calcula os pontos de atenção do painel (ADR 0018 §4).
func (l *Ledger) Attention(ctx context.Context, d Dashboard) ([]Attention, error) {
	var budgets []BudgetStatus
	if d.Query.AccountID == 0 {
		all, err := l.Budgets(ctx, d.Query.Month)
		if err != nil {
			return nil, err
		}
		for _, b := range all {
			if d.Query.CategoryID == 0 || b.CategoryID == d.Query.CategoryID || b.ParentID == d.Query.CategoryID {
				budgets = append(budgets, b)
			}
		}
	}
	recs, err := l.Recurrences(ctx)
	if err != nil {
		return nil, err
	}
	return attentionFor(d, budgets, recs, l.loc), nil
}
