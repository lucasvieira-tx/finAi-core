package app_test

import (
	"errors"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

func TestParsePeriod(t *testing.T) {
	now := time.Date(2026, 12, 21, 15, 0, 0, 0, sp) // segunda-feira
	d := func(y int, m time.Month, day int) time.Time { return time.Date(y, m, day, 0, 0, 0, 0, sp) }
	cases := []struct {
		in       string
		from, to time.Time
		label    string
	}{
		{"", d(2026, 12, 1), d(2026, 12, 22), "dezembro"},
		{"mês", d(2026, 12, 1), d(2026, 12, 22), "dezembro"},
		{"Hoje", d(2026, 12, 21), d(2026, 12, 22), "hoje"},
		{"ontem", d(2026, 12, 20), d(2026, 12, 21), "ontem"},
		{"semana", d(2026, 12, 21), d(2026, 12, 22), "hoje"},
		{"semana passada", d(2026, 12, 14), d(2026, 12, 21), "14/12 a 20/12"},
		{"mês passado", d(2026, 11, 1), d(2026, 12, 1), "novembro"},
		{"em novembro", d(2026, 11, 1), d(2026, 12, 1), "novembro"},
		{"dez", d(2026, 12, 1), d(2026, 12, 22), "dezembro"},
		{"março", d(2026, 3, 1), d(2026, 4, 1), "março"},
		{"dezembro de 2025", d(2025, 12, 1), d(2026, 1, 1), "dezembro de 2025"},
		{"dez/2025", d(2025, 12, 1), d(2026, 1, 1), "dezembro de 2025"},
		{"11/2026", d(2026, 11, 1), d(2026, 12, 1), "novembro"},
		{"30d", d(2026, 11, 22), d(2026, 12, 22), "22/11 a 21/12"},
		{"últimos 7 dias", d(2026, 12, 15), d(2026, 12, 22), "15/12 a 21/12"},
		{"2026", d(2026, 1, 1), d(2026, 12, 22), "2026"},
		{"ano passado", d(2025, 1, 1), d(2026, 1, 1), "2025"},
		{"01/12 a 15/12", d(2026, 12, 1), d(2026, 12, 16), "01/12 a 15/12"},
		{"25/12 até 05/01", d(2025, 12, 25), d(2026, 1, 6), "25/12/2025 a 05/01"},
		{"15/12", d(2026, 12, 15), d(2026, 12, 16), "15/12"},
		{"01/12/2025 a 15/01/2026", d(2025, 12, 1), d(2026, 1, 16), "01/12/2025 a 15/01"},
		{"10/12 a 31/12", d(2026, 12, 10), d(2026, 12, 22), "10/12 a 21/12"},
	}
	for _, tc := range cases {
		p, err := app.ParsePeriod(tc.in, now, sp)
		if err != nil {
			t.Errorf("%q: %v", tc.in, err)
			continue
		}
		if !p.From.Equal(tc.from) || !p.To.Equal(tc.to) {
			t.Errorf("%q = %s..%s, quer %s..%s", tc.in, p.From, p.To, tc.from, tc.to)
		}
		if l := p.Label(now, sp); l != tc.label {
			t.Errorf("%q rótulo = %q, quer %q", tc.in, l, tc.label)
		}
	}
	for in, want := range map[string]error{
		"uber": app.ErrPeriod, "32/12": app.ErrPeriod, "13/2026": app.ErrPeriod, "15/12 a 01/12": app.ErrPeriodReversed,
		"2020 ": nil, "2023": nil, "01/01/2024 a 21/12/2026": app.ErrPeriodTooLong, "900d": app.ErrPeriodTooLong,
		"01/2027": app.ErrPeriodFuture,
	} {
		_, err := app.ParsePeriod(in, now, sp)
		if want == nil {
			continue
		}
		if !errors.Is(err, want) {
			t.Errorf("%q: err = %v, quer %v", in, err, want)
		}
	}
}

func TestPeriodPrevious(t *testing.T) {
	now := time.Date(2026, 12, 21, 15, 0, 0, 0, sp)
	cases := map[string]string{
		"":              "01/11 a 21/11", // mês corrente: o mesmo trecho do anterior
		"mês passado":   "outubro",
		"2025":          "2024",
		"30d":           "23/10 a 21/11",
		"hoje":          "ontem",
		"01/12 a 10/12": "01/11 a 10/11", // começa no dia 1: o mesmo trecho do mês anterior
		"05/12 a 14/12": "25/11 a 04/12",
		"2026":          "01/01/2025 a 21/12/2025",
	}
	for in, want := range cases {
		p, err := app.ParsePeriod(in, now, sp)
		if err != nil {
			t.Fatal(err)
		}
		if got := p.Previous(sp).Label(now, sp); got != want {
			t.Errorf("anterior de %q = %q, quer %q", in, got, want)
		}
	}
}
