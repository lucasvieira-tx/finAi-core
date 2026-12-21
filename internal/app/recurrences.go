package app

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// Frequências de uma recorrência (ADR 0015 §3).
type Frequency string

// Frequências.
const (
	FreqMonthly Frequency = "monthly"
	FreqWeekly  Frequency = "weekly"
	FreqYearly  Frequency = "yearly"
)

// MaxCatchUp é quantas ocorrências perdidas (bot parado) uma recorrência recupera de uma vez.
const MaxCatchUp = 3

// Erros das recorrências.
var (
	ErrSchedule          = errors.New("regra de repetição inválida")
	ErrRecurrenceKind    = errors.New("recorrência só de despesa ou receita")
	ErrRecurrenceNoCateg = errors.New("sem categoria para a recorrência")
	ErrRecurrenceNoDesc  = errors.New("recorrência sem descrição")
)

// RecurrenceStore são as queries das recorrências.
type RecurrenceStore interface {
	CreateRecurrence(ctx context.Context, arg sqlcgen.CreateRecurrenceParams) (int64, error)
	ListRecurrences(ctx context.Context, arg sqlcgen.ListRecurrencesParams) ([]sqlcgen.ListRecurrencesRow, error)
	PauseRecurrence(ctx context.Context, id int64) (int64, error)
	ResumeRecurrence(ctx context.Context, arg sqlcgen.ResumeRecurrenceParams) (int64, error)
	DeleteRecurrence(ctx context.Context, id int64) (int64, error)
	RunRecurrence(ctx context.Context, id int64, from, next pgtype.Date, rows []sqlcgen.CreateRecurringTransactionParams) ([]int64, bool, error)
}

// Schedule é a regra de repetição. Day é o dia do mês (1–31), o dia da semana (1 = segunda …
// 7 = domingo) ou o dia do ano (com Month).
type Schedule struct {
	Freq  Frequency
	Day   int
	Month int // só anual
}

var scheduleWeekdays = [...]string{"segunda", "terca", "quarta", "quinta", "sexta", "sabado", "domingo"}

var weekdayLabels = [...]string{"toda segunda", "toda terça", "toda quarta", "toda quinta", "toda sexta", "todo sábado", "todo domingo"}

// Label: "todo dia 5", "toda segunda", "todo ano em 15/03".
func (s Schedule) Label() string {
	switch s.Freq {
	case FreqWeekly:
		return weekdayLabels[s.Day-1]
	case FreqYearly:
		return fmt.Sprintf("todo ano em %02d/%02d", s.Day, s.Month)
	}
	return fmt.Sprintf("todo dia %d", s.Day)
}

func (s Schedule) valid() bool {
	switch s.Freq {
	case FreqMonthly:
		return s.Day >= 1 && s.Day <= 31 && s.Month == 0
	case FreqWeekly:
		return s.Day >= 1 && s.Day <= 7 && s.Month == 0
	case FreqYearly:
		if s.Month < 1 || s.Month > 12 || s.Day < 1 {
			return false
		}
		last := time.Date(2024, time.Month(s.Month)+1, 0, 0, 0, 0, 0, time.UTC).Day() // 2024: 29/02 vale
		return s.Day <= last
	}
	return false
}

// clampDay é o dia day do mês (y, m), ou o último dia, se o mês for mais curto.
func clampDay(y int, m time.Month, day int, loc *time.Location) time.Time {
	last := time.Date(y, m+1, 0, 0, 0, 0, 0, loc).Day()
	return time.Date(y, m, min(day, last), 0, 0, 0, 0, loc)
}

// OnOrAfter é a primeira ocorrência no dia d ou depois (d à meia-noite no fuso).
func (s Schedule) OnOrAfter(d time.Time) time.Time {
	loc := d.Location()
	switch s.Freq {
	case FreqWeekly:
		wd := (int(d.Weekday())+6)%7 + 1 // segunda = 1 … domingo = 7
		return d.AddDate(0, 0, (s.Day-wd+7)%7)
	case FreqYearly:
		c := clampDay(d.Year(), time.Month(s.Month), s.Day, loc)
		if c.Before(d) {
			c = clampDay(d.Year()+1, time.Month(s.Month), s.Day, loc)
		}
		return c
	}
	c := clampDay(d.Year(), d.Month(), s.Day, loc)
	if c.Before(d) {
		c = clampDay(d.Year(), d.Month()+1, s.Day, loc)
	}
	return c
}

var (
	reMonthlyDay = regexp.MustCompile(`^(?:todo |toda )?(?:mes |mensal |mensalmente )?(?:no |em )?dia (\d{1,2})$`)
	reMonthly    = regexp.MustCompile(`^(?:todo mes|todos os meses|mensal|mensalmente)$`)
	reWeekday    = regexp.MustCompile(`^(?:toda |todo |as |aos |todas as |todos os )?(segunda|terca|quarta|quinta|sexta|sabado|domingo)s?(?:-feiras?| feiras?)?$`)
	reWeekly     = regexp.MustCompile(`^(?:toda semana|todas as semanas|semanal|semanalmente)$`)
	reYearlyDay  = regexp.MustCompile(`^(?:todo ano|todos os anos|anual|anualmente)(?: em| no dia| dia)? (\d{1,2})/(\d{1,2})$`)
	reYearly     = regexp.MustCompile(`^(?:todo ano|todos os anos|anual|anualmente)$`)
)

// ParseSchedule acha a regra no fim do texto ("aluguel #moradia todo dia 5") e devolve o resto.
// Sem regra, vale todo mês no dia de hoje. Uma regra reconhecida mas inválida ("todo dia 40")
// dá ErrSchedule.
func ParseSchedule(text string, now time.Time, loc *time.Location) (Schedule, string, error) {
	words := strings.Fields(text)
	today := now.In(loc)
	for k := min(len(words), 5); k >= 1; k-- {
		phrase := normalizePeriod(strings.Join(words[len(words)-k:], " "))
		s, matched := schedulePhrase(phrase, today)
		if !matched {
			continue
		}
		if !s.valid() {
			return Schedule{}, "", ErrSchedule
		}
		return s, strings.Join(words[:len(words)-k], " "), nil
	}
	return Schedule{Freq: FreqMonthly, Day: today.Day()}, text, nil
}

func schedulePhrase(p string, today time.Time) (Schedule, bool) {
	atoi := func(s string) int { n, _ := strconv.Atoi(s); return n }
	switch {
	case reMonthlyDay.MatchString(p):
		return Schedule{Freq: FreqMonthly, Day: atoi(reMonthlyDay.FindStringSubmatch(p)[1])}, true
	case reMonthly.MatchString(p):
		return Schedule{Freq: FreqMonthly, Day: today.Day()}, true
	case reWeekday.MatchString(p):
		name := reWeekday.FindStringSubmatch(p)[1]
		for i, w := range scheduleWeekdays {
			if w == name {
				return Schedule{Freq: FreqWeekly, Day: i + 1}, true
			}
		}
	case reWeekly.MatchString(p):
		return Schedule{Freq: FreqWeekly, Day: (int(today.Weekday())+6)%7 + 1}, true
	case reYearlyDay.MatchString(p):
		m := reYearlyDay.FindStringSubmatch(p)
		return Schedule{Freq: FreqYearly, Day: atoi(m[1]), Month: atoi(m[2])}, true
	case reYearly.MatchString(p):
		return Schedule{Freq: FreqYearly, Day: today.Day(), Month: int(today.Month())}, true
	}
	return Schedule{}, false
}

// NewRecurrence são os dados de uma recorrência nova.
type NewRecurrence struct {
	Kind        Kind
	AmountCents int64
	Description string
	CategoryTag string // sem "#"; vazio = regra aprendida ou Outros
	AccountRef  string // sem "@"; vazio = conta padrão
	Schedule    Schedule
}

// Recurrence é uma recorrência cadastrada.
type Recurrence struct {
	ID          int64
	Kind        Kind
	AmountCents int64
	Description string
	CategoryID  int64
	Category    string // "Alimentação › Mercado"
	AccountID   int64
	Account     string
	Schedule    Schedule
	NextOn      time.Time // à meia-noite no fuso
	Paused      bool
}

// CreateRecurrence cadastra a recorrência. A primeira ocorrência é a partir de amanhã: quem
// cadastra hoje uma conta que vence hoje normalmente já a pagou (ou lança à parte).
func (l *Ledger) CreateRecurrence(ctx context.Context, in NewRecurrence) (Recurrence, error) {
	if in.Kind != KindExpense && in.Kind != KindIncome {
		return Recurrence{}, ErrRecurrenceKind
	}
	desc := strings.Join(strings.Fields(in.Description), " ")
	switch {
	case desc == "":
		return Recurrence{}, ErrRecurrenceNoDesc
	case len([]rune(desc)) > MaxDescriptionLen:
		return Recurrence{}, ErrDescTooLong
	case in.AmountCents <= 0:
		return Recurrence{}, errors.New("app: valor deve ser positivo")
	case !in.Schedule.valid():
		return Recurrence{}, ErrSchedule
	}
	acc, err := l.accountFor(ctx, in.AccountRef, "")
	if err != nil {
		return Recurrence{}, err
	}
	cat, err := l.categoryFor(ctx, in.Kind, desc, in.CategoryTag, "")
	if err != nil {
		return Recurrence{}, err
	}
	if cat == nil {
		return Recurrence{}, ErrRecurrenceNoCateg
	}
	next := in.Schedule.OnOrAfter(midnight(l.now(), l.loc).AddDate(0, 0, 1))
	p := sqlcgen.CreateRecurrenceParams{
		Kind: string(in.Kind), AmountCents: in.AmountCents, Description: desc, CategoryID: *cat, AccountID: acc.ID,
		Frequency: string(in.Schedule.Freq), Day: int16(in.Schedule.Day), NextOn: pgDate(next), //nolint:gosec // validado
	}
	if in.Schedule.Freq == FreqYearly {
		m := int16(in.Schedule.Month) //nolint:gosec // validado
		p.Month = &m
	}
	id, err := l.store.CreateRecurrence(ctx, p)
	if err != nil {
		return Recurrence{}, fmt.Errorf("app: gravando recorrência: %w", err)
	}
	return l.Recurrence(ctx, id)
}

func pgDate(t time.Time) pgtype.Date {
	y, m, d := t.Date()
	return pgtype.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Valid: true}
}

func (l *Ledger) fromPgDate(d pgtype.Date) time.Time {
	y, m, dd := d.Time.Date()
	return time.Date(y, m, dd, 0, 0, 0, 0, l.loc)
}

func (l *Ledger) toRecurrence(r sqlcgen.ListRecurrencesRow) Recurrence {
	s := Schedule{Freq: Frequency(r.Frequency), Day: int(r.Day)}
	if r.Month != nil {
		s.Month = int(*r.Month)
	}
	return Recurrence{
		ID: r.ID, Kind: Kind(r.Kind), AmountCents: r.AmountCents, Description: r.Description,
		CategoryID: r.CategoryID, Category: categoryLabel(r.CategoryName, deref(r.ParentCategoryName)),
		AccountID: r.AccountID, Account: r.AccountName, Schedule: s, NextOn: l.fromPgDate(r.NextOn), Paused: r.PausedAt != nil,
	}
}

// Recurrences lista as recorrências (pausadas também), da próxima a vencer em diante.
func (l *Ledger) Recurrences(ctx context.Context) ([]Recurrence, error) {
	rows, err := l.store.ListRecurrences(ctx, sqlcgen.ListRecurrencesParams{})
	if err != nil {
		return nil, fmt.Errorf("app: recorrências: %w", err)
	}
	out := make([]Recurrence, len(rows))
	for i, r := range rows {
		out[i] = l.toRecurrence(r)
	}
	return out, nil
}

// Recurrence devolve uma recorrência. ErrNotFound se foi excluída.
func (l *Ledger) Recurrence(ctx context.Context, id int64) (Recurrence, error) {
	rows, err := l.store.ListRecurrences(ctx, sqlcgen.ListRecurrencesParams{ID: &id})
	if err != nil {
		return Recurrence{}, fmt.Errorf("app: recorrência: %w", err)
	}
	if len(rows) == 0 {
		return Recurrence{}, ErrNotFound
	}
	return l.toRecurrence(rows[0]), nil
}

// PauseRecurrence pausa: o agendador deixa de gerar lançamentos.
func (l *Ledger) PauseRecurrence(ctx context.Context, id int64) (Recurrence, error) {
	if _, err := l.store.PauseRecurrence(ctx, id); err != nil {
		return Recurrence{}, fmt.Errorf("app: pausando recorrência: %w", err)
	}
	return l.Recurrence(ctx, id)
}

// ResumeRecurrence retoma a partir de amanhã (o que venceu durante a pausa não é gerado).
func (l *Ledger) ResumeRecurrence(ctx context.Context, id int64) (Recurrence, error) {
	r, err := l.Recurrence(ctx, id)
	if err != nil {
		return Recurrence{}, err
	}
	next := r.Schedule.OnOrAfter(midnight(l.now(), l.loc).AddDate(0, 0, 1))
	if _, err := l.store.ResumeRecurrence(ctx, sqlcgen.ResumeRecurrenceParams{ID: id, NextOn: pgDate(next)}); err != nil {
		return Recurrence{}, fmt.Errorf("app: retomando recorrência: %w", err)
	}
	return l.Recurrence(ctx, id)
}

// DeleteRecurrence exclui a recorrência. Os lançamentos que ela já gerou ficam.
func (l *Ledger) DeleteRecurrence(ctx context.Context, id int64) error {
	n, err := l.store.DeleteRecurrence(ctx, id)
	if err != nil {
		return fmt.Errorf("app: excluindo recorrência: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// RecurringRun é o que uma recorrência gerou numa execução.
type RecurringRun struct {
	Recurrence
	Txs     []TxView // pendentes, do mais antigo ao mais novo
	Skipped int      // ocorrências perdidas além de MaxCatchUp
}

// RunRecurrences gera os lançamentos pendentes das recorrências que venceram até hoje (job
// "recurrences" do agendador). Cada ocorrência vira um pendente com a própria data (12:00, ou
// agora se for hoje e ainda não for meio-dia); com o bot parado por muito tempo, só as
// MaxCatchUp mais recentes. Uma recorrência com erro não impede as outras.
func (l *Ledger) RunRecurrences(ctx context.Context) ([]RecurringRun, error) {
	now := l.now()
	today := midnight(now, l.loc)
	rows, err := l.store.ListRecurrences(ctx, sqlcgen.ListRecurrencesParams{DueOn: pgDate(today)})
	if err != nil {
		return nil, fmt.Errorf("app: recorrências vencidas: %w", err)
	}
	var out []RecurringRun
	var errs []error
	for _, row := range rows {
		run, ok, err := l.runRecurrence(ctx, l.toRecurrence(row), now, today)
		if err != nil {
			errs = append(errs, fmt.Errorf("recorrência %d: %w", row.ID, err))
			continue
		}
		if ok {
			out = append(out, run)
		}
	}
	return out, errors.Join(errs...)
}

func (l *Ledger) runRecurrence(ctx context.Context, r Recurrence, now, today time.Time) (RecurringRun, bool, error) {
	var days []time.Time
	for d := r.NextOn; !d.After(today); d = r.Schedule.OnOrAfter(d.AddDate(0, 0, 1)) {
		days = append(days, d)
	}
	if len(days) == 0 {
		return RecurringRun{}, false, nil
	}
	next := r.Schedule.OnOrAfter(days[len(days)-1].AddDate(0, 0, 1))
	run := RecurringRun{Recurrence: r}
	if len(days) > MaxCatchUp {
		run.Skipped = len(days) - MaxCatchUp
		days = days[run.Skipped:]
	}

	// categoria arquivada → a de sempre (regra ou Outros); conta arquivada → a padrão
	catID := &r.CategoryID
	if _, err := l.activeCategory(ctx, r.CategoryID); errors.Is(err, ErrNotFound) {
		if catID, err = l.categoryFor(ctx, r.Kind, r.Description, "", ""); err != nil {
			return RecurringRun{}, false, err
		}
	} else if err != nil {
		return RecurringRun{}, false, err
	}
	accID := r.AccountID
	if _, err := l.Account(ctx, r.AccountID); errors.Is(err, ErrNotFound) {
		acc, err := l.accountFor(ctx, "", "")
		if err != nil {
			return RecurringRun{}, false, err
		}
		accID = acc.ID
	} else if err != nil {
		return RecurringRun{}, false, err
	}

	params := make([]sqlcgen.CreateRecurringTransactionParams, len(days))
	for i, d := range days {
		at := d.Add(12 * time.Hour)
		if at.After(now) {
			at = now
		}
		params[i] = sqlcgen.CreateRecurringTransactionParams{
			Kind: string(r.Kind), AmountCents: r.AmountCents, Description: r.Description, OccurredAt: at.UTC(),
			AccountID: accID, CategoryID: catID, RecurrenceID: &r.ID,
		}
	}
	ids, ok, err := l.store.RunRecurrence(ctx, r.ID, pgDate(r.NextOn), pgDate(next), params)
	if err != nil || !ok {
		return RecurringRun{}, false, err
	}
	for _, id := range ids {
		v, err := l.Get(ctx, id)
		if err != nil {
			return RecurringRun{}, false, err
		}
		run.Txs = append(run.Txs, v)
	}
	run.NextOn = next
	return run, true, nil
}

// Upcoming são as próximas ocorrências das recorrências ativas até o dia to (exclusive), para o
// resumo semanal.
func (l *Ledger) Upcoming(ctx context.Context, to time.Time) ([]Recurrence, error) {
	all, err := l.Recurrences(ctx)
	if err != nil {
		return nil, err
	}
	var out []Recurrence
	for _, r := range all {
		if !r.Paused && r.NextOn.Before(to) {
			out = append(out, r)
		}
	}
	return out, nil
}
