package app

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// MaxPeriodDays limita o tamanho de um período (ADR 0013 §1): 2 anos.
const MaxPeriodDays = 731

// Erros do período.
var (
	ErrPeriod         = errors.New("período não reconhecido")
	ErrPeriodTooLong  = errors.New("período longo demais")
	ErrPeriodFuture   = errors.New("período no futuro")
	ErrPeriodReversed = errors.New("período com o fim antes do início")
	ErrNotAMonth      = errors.New("o período não é um mês")
)

// ParseMonth lê um mês ("", "mes passado", "novembro", "11/2026"): ParsePeriod, mas só aceita
// um mês inteiro (ou o atual até hoje).
func ParseMonth(s string, now time.Time, loc *time.Location) (Period, error) {
	p, err := ParsePeriod(s, now, loc)
	if err != nil {
		return Period{}, err
	}
	if !p.IsMonth(now, loc) {
		return Period{}, ErrNotAMonth
	}
	return p, nil
}

// IsMonth indica se o período é um mês (inteiro, ou o atual até hoje).
func (p Period) IsMonth(now time.Time, loc *time.Location) bool {
	m := MonthPeriod(p.From, now, loc)
	return p.From.Equal(m.From) && p.To.Equal(m.To)
}

// MonthsPT são os nomes dos meses.
var MonthsPT = [...]string{"janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho",
	"agosto", "setembro", "outubro", "novembro", "dezembro"}

// Period é um intervalo de dias inteiros no fuso do app: [From, To), com From e To à
// meia-noite. To nunca passa de amanhã (o futuro é cortado).
type Period struct {
	From, To time.Time
}

// Contains indica se t está no período.
func (p Period) Contains(t time.Time) bool { return !t.Before(p.From) && t.Before(p.To) }

// Days é o número de dias do período.
func (p Period) Days() int { return daysBetween(p.From, p.To) }

func daysBetween(a, b time.Time) int {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return int(time.Date(by, bm, bd, 0, 0, 0, 0, time.UTC).Sub(time.Date(ay, am, ad, 0, 0, 0, 0, time.UTC)).Hours() / 24)
}

func midnight(t time.Time, loc *time.Location) time.Time {
	t = t.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
}

func firstOfMonth(t time.Time) bool { return t.Day() == 1 }

// MonthPeriod é o mês de t (cortado em amanhã, se for o mês atual).
func MonthPeriod(t, now time.Time, loc *time.Location) Period {
	t = t.In(loc)
	from := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
	return cut(Period{From: from, To: from.AddDate(0, 1, 0)}, now, loc)
}

func cut(p Period, now time.Time, loc *time.Location) Period {
	if tomorrow := midnight(now, loc).AddDate(0, 0, 1); p.To.After(tomorrow) {
		p.To = tomorrow
	}
	return p
}

// Label descreve o período: "hoje", "ontem", "15/12", "dezembro", "novembro de 2025", "2026",
// "01/12 a 15/12" (o ano aparece quando não é o atual).
func (p Period) Label(now time.Time, loc *time.Location) string {
	today := midnight(now, loc)
	from, to := p.From.In(loc), p.To.In(loc)
	tomorrow := today.AddDate(0, 0, 1)
	year := func(t time.Time) string {
		if t.Year() != today.Year() {
			return " de " + strconv.Itoa(t.Year())
		}
		return ""
	}
	day := func(t time.Time) string {
		if t.Year() != today.Year() {
			return t.Format("02/01/2006")
		}
		return t.Format("02/01")
	}
	switch {
	case p.Days() == 1 && from.Equal(today):
		return "hoje"
	case p.Days() == 1 && from.Equal(today.AddDate(0, 0, -1)):
		return "ontem"
	case p.Days() == 1:
		return day(from)
	case from.Month() == time.January && firstOfMonth(from) && (to.Equal(from.AddDate(1, 0, 0)) || (to.Equal(tomorrow) && from.Year() == today.Year())):
		return strconv.Itoa(from.Year())
	case firstOfMonth(from) && (to.Equal(from.AddDate(0, 1, 0)) || (to.Equal(tomorrow) && from.Year() == today.Year() && from.Month() == today.Month())):
		return MonthsPT[from.Month()-1] + year(from)
	}
	return day(from) + " a " + day(to.AddDate(0, 0, -1))
}

// Previous é o período anterior de mesmo tamanho, para comparar: o mês anterior (ou o mesmo
// trecho dele, se o mês atual ainda não acabou), o ano anterior, ou os N dias antes.
func (p Period) Previous(loc *time.Location) Period {
	from, to := p.From.In(loc), p.To.In(loc)
	if firstOfMonth(from) {
		if firstOfMonth(to) {
			n := (to.Year()-from.Year())*12 + int(to.Month()-from.Month())
			return Period{From: from.AddDate(0, -n, 0), To: from}
		}
		unit := from.AddDate(0, -1, 0)
		if from.Month() == time.January && p.Days() > 31 {
			unit = from.AddDate(-1, 0, 0)
		}
		end := unit.AddDate(0, 0, p.Days())
		if end.After(from) {
			end = from
		}
		return Period{From: unit, To: end}
	}
	return Period{From: from.AddDate(0, 0, -p.Days()), To: from}
}

var (
	reDays  = regexp.MustCompile(`^(?:ultimos )?(\d{1,3}) ?(?:d|dias)$`)
	reDate  = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})(?:/(\d{4}))?$`)
	reMonth = regexp.MustCompile(`^(\d{1,2})/(\d{4})$`)
	reYear  = regexp.MustCompile(`^(\d{4})$`)
	reRange = regexp.MustCompile(`^(\S+) (?:a|ate|-) (\S+)$`)
)

var monthAbbrev = map[string]time.Month{}

func init() {
	for i, m := range MonthsPT {
		n := RulePattern(m)
		monthAbbrev[n] = time.Month(i + 1)
		monthAbbrev[n[:3]] = time.Month(i + 1)
	}
}

// ParsePeriod lê um período escrito em português (ADR 0013 §1). Vazio = o mês atual.
func ParsePeriod(s string, now time.Time, loc *time.Location) (Period, error) {
	s = normalizePeriod(s)
	for _, pre := range []string{"em ", "no ", "na ", "neste ", "nesse ", "nesta ", "nessa ", "este ", "esse ", "esta ", "essa ", "desde "} {
		s = strings.TrimPrefix(s, pre)
	}
	today := midnight(now, loc)
	p, err := parsePeriod(s, today, loc)
	if err != nil {
		return Period{}, err
	}
	if !p.From.Before(today.AddDate(0, 0, 1)) {
		return Period{}, ErrPeriodFuture
	}
	p = cut(p, now, loc)
	if p.Days() > MaxPeriodDays {
		return Period{}, ErrPeriodTooLong
	}
	return p, nil
}

func parsePeriod(s string, today time.Time, loc *time.Location) (Period, error) {
	day := func(t time.Time) Period { return Period{From: t, To: t.AddDate(0, 0, 1)} }
	month := func(y int, m time.Month) Period {
		f := time.Date(y, m, 1, 0, 0, 0, 0, loc)
		return Period{From: f, To: f.AddDate(0, 1, 0)}
	}
	year := func(y int) Period {
		f := time.Date(y, 1, 1, 0, 0, 0, 0, loc)
		return Period{From: f, To: f.AddDate(1, 0, 0)}
	}
	switch s {
	case "", "mes", "mes atual":
		return month(today.Year(), today.Month()), nil
	case "hoje":
		return day(today), nil
	case "ontem":
		return day(today.AddDate(0, 0, -1)), nil
	case "anteontem":
		return day(today.AddDate(0, 0, -2)), nil
	case "semana", "semana atual":
		monday := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
		return Period{From: monday, To: today.AddDate(0, 0, 1)}, nil
	case "semana passada", "ultima semana":
		monday := today.AddDate(0, 0, -((int(today.Weekday())+6)%7)-7)
		return Period{From: monday, To: monday.AddDate(0, 0, 7)}, nil
	case "mes passado", "ultimo mes":
		prev := today.AddDate(0, 0, -today.Day()+1).AddDate(0, -1, 0)
		return month(prev.Year(), prev.Month()), nil
	case "ano", "ano atual":
		return year(today.Year()), nil
	case "ano passado":
		return year(today.Year() - 1), nil
	}
	if m := reDays.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[1])
		if n < 1 {
			return Period{}, ErrPeriod
		}
		if n > MaxPeriodDays {
			return Period{}, ErrPeriodTooLong
		}
		return Period{From: today.AddDate(0, 0, 1-n), To: today.AddDate(0, 0, 1)}, nil
	}
	if m := reRange.FindStringSubmatch(s); m != nil {
		a, errA := parseDay(m[1], today, loc)
		b, errB := parseDay(m[2], today, loc)
		if errA != nil || errB != nil {
			return Period{}, ErrPeriod
		}
		// fim sem ano: no ano do início, ou no seguinte se virar o ano sem ir para o futuro
		// ("25/12 a 05/01", "10/12 a 31/12")
		if dm := reDate.FindStringSubmatch(m[2]); dm[3] == "" {
			b = time.Date(a.Year(), b.Month(), b.Day(), 0, 0, 0, 0, loc)
			if b.Before(a) && !b.AddDate(1, 0, 0).After(today) {
				b = b.AddDate(1, 0, 0)
			}
		}
		if b.Before(a) {
			return Period{}, ErrPeriodReversed
		}
		return Period{From: a, To: b.AddDate(0, 0, 1)}, nil
	}
	if m := reMonth.FindStringSubmatch(s); m != nil {
		mo, _ := strconv.Atoi(m[1])
		y, _ := strconv.Atoi(m[2])
		if mo < 1 || mo > 12 {
			return Period{}, ErrPeriod
		}
		return month(y, time.Month(mo)), nil
	}
	if reDate.MatchString(s) {
		d, err := parseDay(s, today, loc)
		if err != nil {
			return Period{}, err
		}
		return day(d), nil
	}
	if m := reYear.FindStringSubmatch(s); m != nil {
		y, _ := strconv.Atoi(m[1])
		if y < 2000 {
			return Period{}, ErrPeriod
		}
		return year(y), nil
	}
	// "dezembro", "dez", "dezembro 2025", "dezembro de 2025", "dez/2025"
	words := strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '/' })
	if len(words) == 3 && words[1] == "de" {
		words = []string{words[0], words[2]}
	}
	if len(words) >= 1 && len(words) <= 2 {
		mo, ok := monthAbbrev[words[0]]
		if !ok {
			return Period{}, ErrPeriod
		}
		y := today.Year()
		if len(words) == 2 {
			var err error
			if y, err = strconv.Atoi(words[1]); err != nil || y < 2000 {
				return Period{}, ErrPeriod
			}
		} else if mo > today.Month() {
			y-- // o último que já começou
		}
		return month(y, mo), nil
	}
	return Period{}, ErrPeriod
}

// normalizePeriod: minúsculas, sem acento, só letras, dígitos, "/" e "-", um espaço entre as palavras.
func normalizePeriod(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		r = unaccent(r)
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '/' || r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// parseDay: "15/12" (o último 15/12 até hoje) ou "15/12/2025".
func parseDay(s string, today time.Time, loc *time.Location) (time.Time, error) {
	m := reDate.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, ErrPeriod
	}
	d, _ := strconv.Atoi(m[1])
	mo, _ := strconv.Atoi(m[2])
	y := today.Year()
	if m[3] != "" {
		y, _ = strconv.Atoi(m[3])
	}
	t := time.Date(y, time.Month(mo), d, 0, 0, 0, 0, loc)
	if mo < 1 || mo > 12 || t.Day() != d || y < 2000 {
		return time.Time{}, fmt.Errorf("%w: data inválida %q", ErrPeriod, s)
	}
	if m[3] == "" && t.After(today) {
		t = t.AddDate(-1, 0, 0)
	}
	return t, nil
}
