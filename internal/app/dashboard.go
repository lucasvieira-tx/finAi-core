package app

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// Limites do painel (ADR 0018 §3).
const (
	DashboardMonths  = 12 // histórico nos gráficos
	DashboardLargest = 10 // maiores gastos do mês
	DashboardPlaces  = 10 // onde você mais gasta
	ProjectionDays   = 30 // projeção do saldo
	ParcelMonths     = 3  // parcelas que entram no "comprometido"
	dashAvgMonths    = 3  // médias (meses inteiros anteriores)
	parcelHorizon    = 12 // meses de parcelas futuras na aba Compromissos
)

// DashboardStore são as queries do painel.
type DashboardStore interface {
	DashboardRows(ctx context.Context, arg sqlcgen.DashboardRowsParams) ([]sqlcgen.DashboardRowsRow, error)
	AccountMonthlyFlows(ctx context.Context, tz string) ([]sqlcgen.AccountMonthlyFlowsRow, error)
	FutureInstallments(ctx context.Context, arg sqlcgen.FutureInstallmentsParams) ([]sqlcgen.FutureInstallmentsRow, error)
}

// DashboardQuery é o que o painel mostra: um mês (de ParseMonth/MonthPeriod) e filtros opcionais.
type DashboardQuery struct {
	Month      Period
	AccountID  int64 // 0 = todas
	CategoryID int64 // 0 = todas; a categoria e as subcategorias
}

// DashboardTx é um lançamento usado nas contas do painel.
type DashboardTx struct {
	ID           int64
	Kind         Kind
	Cents        int64
	Description  string
	OccurredAt   time.Time
	AccountID    int64
	CategoryID   int64  // a categoria do lançamento (0 = sem)
	Category     string // o nome dela
	RootID       int64  // a categoria raiz (0 = sem)
	Root         string
	RecurrenceID int64 // 0 = não veio de recorrência
	Installment  bool
}

// Fixed indica gasto fixo: recorrência ou parcelamento (ADR 0018 §3).
func (t DashboardTx) Fixed() bool { return t.RecurrenceID != 0 || t.Installment }

// DashMonth é um mês do histórico.
type DashMonth struct {
	Month           time.Time // dia 1, no fuso
	Income, Expense int64
	Fixed           int64 // parte das despesas que é fixa
	NetWorth        int64 // patrimônio no fim do mês (ou agora, no mês atual)
}

// DashCategory é uma categoria de despesa do mês.
type DashCategory struct {
	ID        int64
	Name      string
	Cents     int64
	Count     int64
	PrevCents int64   // no período anterior (o mesmo trecho, se o mês não acabou)
	AvgCents  int64   // média dos 3 meses inteiros anteriores
	Trend     []int64 // DashboardMonths, do mais antigo ao do painel
}

// AccountBalance é o saldo de uma conta no fim do mês do painel.
type AccountBalance struct {
	Account
	Cents int64
}

// Place é uma descrição onde você gasta (onde você mais gasta).
type Place struct {
	Description string
	Cents       int64
	Count       int64
}

// HeatDay é um dia do calendário do mês (mapa de calor dos gastos).
type HeatDay struct {
	Day     time.Time
	Cents   int64
	Count   int64
	InMonth bool // fora do mês: só completa a semana
	Future  bool
}

// BillDue é uma fatura que ainda vai ser paga.
type BillDue struct {
	AccountID int64
	Account   string
	Closing   time.Time
	Due       time.Time
	Cents     int64
	Open      bool // ainda recebendo compras
}

// MonthParcels são as parcelas futuras de um mês.
type MonthParcels struct {
	Month time.Time
	Cents int64
	Count int64
}

// RecurrenceDue é uma ocorrência de recorrência nos próximos dias.
type RecurrenceDue struct {
	Recurrence
	On   time.Time
	Card bool // a conta é um cartão (entra na fatura, não no saldo)
}

// ProjectionDay é o saldo estimado no fim de um dia.
type ProjectionDay struct {
	Day   time.Time
	Cents int64
}

// Commitments é o que já está comprometido daqui para a frente (todas as contas).
type Commitments struct {
	Bills      []BillDue
	Parcels    []MonthParcels // parcelHorizon meses a partir do atual
	Recurring  []RecurrenceDue
	Projection []ProjectionDay // ProjectionDays + 1 pontos, de hoje em diante
	// Para o KPI "comprometido": faturas (fechadas a pagar + abertas até agora), parcelas dos
	// próximos ParcelMonths meses e recorrências de despesa dos próximos 30 dias.
	BillsCents, ParcelCents, RecurringCents int64
}

// Total é a soma do que entra no "comprometido".
func (c Commitments) Total() int64 { return c.BillsCents + c.ParcelCents + c.RecurringCents }

// Dashboard é o conteúdo do painel.
type Dashboard struct {
	Query    DashboardQuery
	Now      time.Time
	Partial  bool // o mês ainda não acabou
	Prev     Period
	Account  Account // o filtro (zero = todas)
	Category string  // o filtro ("" = todas)

	Income, Expense         int64
	PrevIncome, PrevExpense int64
	AvgIncome, AvgExpense   int64 // média dos 3 meses inteiros anteriores
	HasHistory              bool  // há pelo menos um mês inteiro anterior com lançamentos

	NetWorth int64 // soma dos saldos
	Liquid   int64 // só contas que não são cartão
	Accounts []AccountBalance

	Months     []DashMonth
	Categories []DashCategory
	Largest    []DashboardTx
	Places     []Place
	Calendar   [][7]HeatDay // semanas, segunda a domingo

	Commitments Commitments
	Attention   []Attention // do mais ao menos importante

	rows []DashboardTx // 12 meses, já filtrados
}

// Savings é a sobra do mês.
func (d Dashboard) Savings() int64 { return d.Income - d.Expense }

// SavingsRate é a sobra em % da receita (ok = há receita).
func (d Dashboard) SavingsRate() (pct int64, ok bool) {
	if d.Income <= 0 {
		return 0, false
	}
	return roundDiv(d.Savings()*100, d.Income), true
}

// ReserveTenths é a reserva em décimos de mês: saldo das contas ÷ média das despesas
// (ok = há média de despesas).
func (d Dashboard) ReserveTenths() (tenths int64, ok bool) {
	if d.AvgExpense <= 0 {
		return 0, false
	}
	return roundDiv(max(d.Liquid, 0)*10, d.AvgExpense), true
}

// CommittedPct é o comprometido em % da receita média (ok = há receita média).
func (d Dashboard) CommittedPct() (pct int64, ok bool) {
	if d.AvgIncome <= 0 {
		return 0, false
	}
	return roundDiv(d.Commitments.Total()*100, d.AvgIncome), true
}

// Rows são os lançamentos dos 12 meses do painel, com os filtros (para as regras de atenção).
func (d Dashboard) Rows() []DashboardTx { return d.rows }

func roundDiv(a, b int64) int64 {
	if b == 0 {
		return 0
	}
	if (a < 0) != (b < 0) {
		return (a - b/2) / b
	}
	return (a + b/2) / b
}

// Dashboard monta o painel do mês q.Month com os filtros (ADR 0018).
func (l *Ledger) Dashboard(ctx context.Context, q DashboardQuery) (Dashboard, error) {
	now := l.now()
	p := q.Month
	d := Dashboard{Query: q, Now: now, Prev: p.Previous(l.loc), Partial: p.To.Before(p.From.AddDate(0, 1, 0))}

	accs, err := l.Accounts(ctx)
	if err != nil {
		return Dashboard{}, err
	}
	if q.AccountID != 0 {
		for _, a := range accs {
			if a.ID == q.AccountID {
				d.Account = a
			}
		}
		if d.Account.ID == 0 {
			return Dashboard{}, ErrNotFound
		}
	}
	if q.CategoryID != 0 {
		c, err := l.store.GetCategory(ctx, q.CategoryID)
		if err != nil {
			return Dashboard{}, ErrNotFound
		}
		d.Category = c.Name
	}

	from := p.From.AddDate(0, -(DashboardMonths - 1), 0)
	raw, err := l.store.DashboardRows(ctx, sqlcgen.DashboardRowsParams{PeriodFrom: from.UTC(), PeriodTo: p.To.UTC()})
	if err != nil {
		return Dashboard{}, fmt.Errorf("app: painel: %w", err)
	}
	for _, r := range raw {
		t := dashTx(r)
		if (q.AccountID == 0 || t.AccountID == q.AccountID) && (q.CategoryID == 0 || t.RootID == q.CategoryID || t.CategoryID == q.CategoryID) {
			t.OccurredAt = t.OccurredAt.In(l.loc)
			d.rows = append(d.rows, t)
		}
	}

	d.Months = make([]DashMonth, DashboardMonths)
	for i := range d.Months {
		d.Months[i].Month = from.AddDate(0, i, 0)
	}
	if err := l.dashBalances(ctx, &d, accs, from); err != nil {
		return Dashboard{}, err
	}
	d.totals(l.loc)
	d.categories(l.loc)
	d.largestAndPlaces(p)
	d.Calendar = calendar(d.rows, p, now, l.loc)
	if d.Commitments, err = l.commitments(ctx, accs, now); err != nil {
		return Dashboard{}, err
	}
	if d.Attention, err = l.Attention(ctx, d); err != nil {
		return Dashboard{}, err
	}
	return d, nil
}

func dashTx(r sqlcgen.DashboardRowsRow) DashboardTx {
	t := DashboardTx{
		ID: r.ID, Kind: Kind(r.Kind), Cents: r.AmountCents, Description: r.Description, OccurredAt: r.OccurredAt,
		AccountID: r.AccountID, RootID: r.RootID, Root: r.RootName, Installment: r.Installment,
	}
	if r.CategoryID != nil {
		t.CategoryID, t.Category = *r.CategoryID, deref(r.CategoryName)
	}
	if r.RecurrenceID != nil {
		t.RecurrenceID = *r.RecurrenceID
	}
	return t
}

// monthIndex é a posição de t nos meses do painel (-1 fora).
func (d *Dashboard) monthIndex(t time.Time, loc *time.Location) int {
	t = t.In(loc)
	f := d.Months[0].Month
	i := (t.Year()-f.Year())*12 + int(t.Month()-f.Month())
	if i < 0 || i >= len(d.Months) {
		return -1
	}
	return i
}

// dashBalances calcula os saldos no fim do mês do painel e o patrimônio de cada mês.
func (l *Ledger) dashBalances(ctx context.Context, d *Dashboard, accs []Account, from time.Time) error {
	flows, err := l.store.AccountMonthlyFlows(ctx, l.loc.String())
	if err != nil {
		return fmt.Errorf("app: saldos por mês: %w", err)
	}
	byAcc := map[int64]*AccountBalance{}
	var keep []*AccountBalance
	for _, a := range accs {
		if d.Query.AccountID != 0 && a.ID != d.Query.AccountID {
			continue
		}
		b := &AccountBalance{Account: a, Cents: a.InitialCents}
		byAcc[a.ID] = b
		keep = append(keep, b)
	}
	// saldo inicial + fluxo de cada mês até o fim do mês i
	worth := make([]int64, len(d.Months))
	var base int64
	for _, b := range keep {
		base += b.Cents
	}
	last := d.Months[len(d.Months)-1].Month
	for _, f := range flows {
		b, ok := byAcc[f.AccountID]
		if !ok {
			continue
		}
		m := l.fromPgDate(f.Month)
		if m.After(last) {
			continue // depois do mês do painel
		}
		b.Cents += f.Cents
		if m.Before(from) {
			base += f.Cents
			continue
		}
		worth[d.monthIndex(m, l.loc)] += f.Cents
	}
	run := base
	for i := range d.Months {
		run += worth[i]
		d.Months[i].NetWorth = run
	}
	for _, b := range keep {
		d.Accounts = append(d.Accounts, *b)
		d.NetWorth += b.Cents
		if !b.IsCard() {
			d.Liquid += b.Cents
		}
	}
	sort.SliceStable(d.Accounts, func(i, j int) bool { return d.Accounts[i].Cents > d.Accounts[j].Cents })
	return nil
}

func (d *Dashboard) totals(loc *time.Location) {
	p := d.Query.Month
	for _, t := range d.rows {
		i := d.monthIndex(t.OccurredAt, loc)
		switch t.Kind {
		case KindIncome:
			d.Months[i].Income += t.Cents
		case KindExpense:
			d.Months[i].Expense += t.Cents
			if t.Fixed() {
				d.Months[i].Fixed += t.Cents
			}
		}
		if p.Contains(t.OccurredAt) {
			d.add(&d.Income, &d.Expense, t)
		}
		if d.Prev.Contains(t.OccurredAt) {
			d.add(&d.PrevIncome, &d.PrevExpense, t)
		}
	}
	n := len(d.Months)
	var months int64
	for i := n - 1 - dashAvgMonths; i < n-1; i++ {
		d.AvgIncome += d.Months[i].Income
		d.AvgExpense += d.Months[i].Expense
		if d.Months[i].Income != 0 || d.Months[i].Expense != 0 {
			d.HasHistory = true
		}
		months++
	}
	d.AvgIncome = roundDiv(d.AvgIncome, months)
	d.AvgExpense = roundDiv(d.AvgExpense, months)
}

func (d *Dashboard) add(income, expense *int64, t DashboardTx) {
	switch t.Kind {
	case KindIncome:
		*income += t.Cents
	case KindExpense:
		*expense += t.Cents
	}
}

// categories agrupa as despesas por categoria raiz (por subcategoria se filtrou categoria).
func (d *Dashboard) categories(loc *time.Location) {
	byID := map[int64]*DashCategory{}
	var out []*DashCategory
	n := len(d.Months)
	for _, t := range d.rows {
		if t.Kind != KindExpense {
			continue
		}
		id, name := t.RootID, t.Root
		if d.Query.CategoryID != 0 {
			id, name = t.CategoryID, t.Category
		}
		c, ok := byID[id]
		if !ok {
			c = &DashCategory{ID: id, Name: name, Trend: make([]int64, n)}
			byID[id] = c
			out = append(out, c)
		}
		i := d.monthIndex(t.OccurredAt, loc)
		c.Trend[i] += t.Cents
		if d.Query.Month.Contains(t.OccurredAt) {
			c.Cents += t.Cents
			c.Count++
		}
		if d.Prev.Contains(t.OccurredAt) {
			c.PrevCents += t.Cents
		}
	}
	for _, c := range out {
		var s int64
		for i := n - 1 - dashAvgMonths; i < n-1; i++ {
			s += c.Trend[i]
		}
		c.AvgCents = roundDiv(s, dashAvgMonths)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Cents != out[j].Cents {
			return out[i].Cents > out[j].Cents
		}
		return out[i].AvgCents > out[j].AvgCents
	})
	for _, c := range out {
		if c.Cents > 0 || c.AvgCents > 0 || c.PrevCents > 0 {
			d.Categories = append(d.Categories, *c)
		}
	}
}

// placeKey normaliza uma descrição para agrupar: minúsculas, sem acentos, sem números nem
// pontuação ("UBER *TRIP 1234" e "Uber trip" viram "uber trip").
func placeKey(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(s) {
		r = unaccent(r)
		if unicode.IsLetter(r) {
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteRune(r)
			space = false
			continue
		}
		space = true
	}
	return b.String()
}

func (d *Dashboard) largestAndPlaces(p Period) {
	var month []DashboardTx
	byKey := map[string]*Place{}
	var places []*Place
	for _, t := range d.rows {
		if t.Kind != KindExpense || !p.Contains(t.OccurredAt) {
			continue
		}
		month = append(month, t)
		k := placeKey(t.Description)
		if k == "" {
			continue
		}
		pl, ok := byKey[k]
		if !ok {
			pl = &Place{Description: t.Description}
			byKey[k] = pl
			places = append(places, pl)
		}
		pl.Cents += t.Cents
		pl.Count++
	}
	sort.SliceStable(month, func(i, j int) bool {
		if month[i].Cents != month[j].Cents {
			return month[i].Cents > month[j].Cents
		}
		return month[i].OccurredAt.After(month[j].OccurredAt)
	})
	d.Largest = month[:min(len(month), DashboardLargest)]
	sort.SliceStable(places, func(i, j int) bool { return places[i].Cents > places[j].Cents })
	for _, pl := range places[:min(len(places), DashboardPlaces)] {
		d.Places = append(d.Places, *pl)
	}
}

// calendar monta as semanas (segunda a domingo) do mês com o gasto de cada dia.
func calendar(rows []DashboardTx, p Period, now time.Time, loc *time.Location) [][7]HeatDay {
	first := p.From.In(loc)
	end := first.AddDate(0, 1, 0)
	byDay := map[time.Time]*HeatDay{}
	for _, t := range rows {
		if t.Kind != KindExpense || !p.Contains(t.OccurredAt) {
			continue
		}
		day := midnight(t.OccurredAt, loc)
		h, ok := byDay[day]
		if !ok {
			h = &HeatDay{}
			byDay[day] = h
		}
		h.Cents += t.Cents
		h.Count++
	}
	offset := (int(first.Weekday()) + 6) % 7 // segunda = 0
	start := first.AddDate(0, 0, -offset)
	today := midnight(now, loc)
	var weeks [][7]HeatDay
	for day := start; day.Before(end); {
		var w [7]HeatDay
		for i := range w {
			h := HeatDay{Day: day, InMonth: !day.Before(first) && day.Before(end), Future: day.After(today)}
			if v, ok := byDay[day]; ok && h.InMonth {
				h.Cents, h.Count = v.Cents, v.Count
			}
			w[i] = h
			day = day.AddDate(0, 0, 1)
		}
		weeks = append(weeks, w)
	}
	return weeks
}

// commitments calcula faturas, parcelas, recorrências e a projeção de todas as contas a partir
// de agora.
func (l *Ledger) commitments(ctx context.Context, accs []Account, now time.Time) (Commitments, error) {
	var c Commitments
	today := midnight(now, l.loc)
	horizon := today.AddDate(0, 0, ProjectionDays)
	card := map[int64]bool{}
	for _, a := range accs {
		if !a.IsCard() {
			continue
		}
		card[a.ID] = true
		b, err := l.Bills(ctx, a.ID)
		if err != nil {
			return Commitments{}, err
		}
		if b.PayableCents > 0 {
			c.Bills = append(c.Bills, BillDue{AccountID: a.ID, Account: a.Name, Closing: b.Closed.Closing, Due: b.Closed.Due, Cents: b.PayableCents})
			c.BillsCents += b.PayableCents
		}
		soFar := now.Add(time.Second)
		if soFar.After(b.Open.End) {
			soFar = b.Open.End
		}
		open, err := l.periodTotal(ctx, a.ID, b.Open.Start, soFar)
		if err != nil {
			return Commitments{}, err
		}
		if b.Open.TotalCents > 0 {
			c.Bills = append(c.Bills, BillDue{AccountID: a.ID, Account: a.Name, Closing: b.Open.Closing, Due: b.Open.Due, Cents: b.Open.TotalCents, Open: true})
		}
		c.BillsCents += max(0, open)
	}

	firstMonth := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, l.loc)
	parcels, err := l.store.FutureInstallments(ctx, sqlcgen.FutureInstallmentsParams{
		Tz: l.loc.String(), Until: firstMonth.AddDate(0, parcelHorizon, 0).UTC(),
	})
	if err != nil {
		return Commitments{}, fmt.Errorf("app: parcelas futuras: %w", err)
	}
	c.Parcels = make([]MonthParcels, parcelHorizon)
	for i := range c.Parcels {
		c.Parcels[i].Month = firstMonth.AddDate(0, i, 0)
	}
	for _, r := range parcels {
		m := l.fromPgDate(r.Month)
		i := (m.Year()-firstMonth.Year())*12 + int(m.Month()-firstMonth.Month())
		if i < 0 || i >= parcelHorizon {
			continue
		}
		c.Parcels[i].Cents += r.Cents
		c.Parcels[i].Count += r.Count
		if i < ParcelMonths {
			c.ParcelCents += r.Cents
		}
	}

	recs, err := l.Recurrences(ctx)
	if err != nil {
		return Commitments{}, err
	}
	for _, r := range recs {
		if r.Paused {
			continue
		}
		for on := r.NextOn; on.Before(horizon); on = r.Schedule.OnOrAfter(on.AddDate(0, 0, 1)) {
			if on.Before(today) {
				continue
			}
			c.Recurring = append(c.Recurring, RecurrenceDue{Recurrence: r, On: on, Card: card[r.AccountID]})
			if r.Kind == KindExpense {
				c.RecurringCents += r.AmountCents
			}
		}
	}
	sort.SliceStable(c.Recurring, func(i, j int) bool { return c.Recurring[i].On.Before(c.Recurring[j].On) })

	bals, err := l.store.AccountBalances(ctx)
	if err != nil {
		return Commitments{}, fmt.Errorf("app: saldos: %w", err)
	}
	var liquid int64
	for _, b := range bals {
		if b.Type != string(AccountCard) {
			liquid += b.BalanceCents
		}
	}
	c.Projection = projection(liquid, c, today)
	return c, nil
}

// projection é o saldo das contas que não são cartão no fim de cada dia, de hoje a
// ProjectionDays dias: recorrências fora de cartão e faturas que vencem no período (ADR 0018
// §3). Fatura vencida e não paga sai hoje. É uma estimativa.
func projection(start int64, c Commitments, today time.Time) []ProjectionDay {
	delta := make([]int64, ProjectionDays+1)
	at := func(t time.Time) int {
		i := daysBetween(today, t)
		if i < 0 {
			return 0
		}
		return i
	}
	for _, r := range c.Recurring {
		if r.Card {
			continue
		}
		if i := at(r.On); i <= ProjectionDays {
			if r.Kind == KindIncome {
				delta[i] += r.AmountCents
			} else {
				delta[i] -= r.AmountCents
			}
		}
	}
	for _, b := range c.Bills {
		if i := at(b.Due); i <= ProjectionDays {
			delta[i] -= b.Cents
		}
	}
	out := make([]ProjectionDay, ProjectionDays+1)
	run := start
	for i := range out {
		run += delta[i]
		out[i] = ProjectionDay{Day: today.AddDate(0, 0, i), Cents: run}
	}
	return out
}
