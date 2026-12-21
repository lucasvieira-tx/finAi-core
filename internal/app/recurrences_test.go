package app_test

import (
	"errors"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, sp) }

func TestScheduleOnOrAfter(t *testing.T) {
	cases := []struct {
		s    app.Schedule
		from time.Time
		want time.Time
	}{
		{app.Schedule{Freq: app.FreqMonthly, Day: 5}, day(2026, 12, 5), day(2026, 12, 5)},
		{app.Schedule{Freq: app.FreqMonthly, Day: 5}, day(2026, 12, 6), day(2027, 1, 5)},
		{app.Schedule{Freq: app.FreqMonthly, Day: 31}, day(2027, 2, 1), day(2027, 2, 28)},
		{app.Schedule{Freq: app.FreqMonthly, Day: 31}, day(2027, 3, 1), day(2027, 3, 31)},
		{app.Schedule{Freq: app.FreqWeekly, Day: 1}, day(2026, 12, 20), day(2026, 12, 21)}, // domingo → segunda
		{app.Schedule{Freq: app.FreqWeekly, Day: 7}, day(2026, 12, 20), day(2026, 12, 20)},
		{app.Schedule{Freq: app.FreqWeekly, Day: 7}, day(2026, 12, 21), day(2026, 12, 27)},
		{app.Schedule{Freq: app.FreqYearly, Day: 15, Month: 3}, day(2026, 12, 21), day(2027, 3, 15)},
		{app.Schedule{Freq: app.FreqYearly, Day: 29, Month: 2}, day(2027, 1, 1), day(2027, 2, 28)},
		{app.Schedule{Freq: app.FreqYearly, Day: 29, Month: 2}, day(2027, 3, 1), day(2028, 2, 29)},
	}
	for _, c := range cases {
		if got := c.s.OnOrAfter(c.from); !got.Equal(c.want) {
			t.Errorf("%+v a partir de %s = %s, quero %s", c.s, c.from.Format(time.DateOnly), got.Format(time.DateOnly), c.want.Format(time.DateOnly))
		}
	}
}

func TestParseSchedule(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, sp) // segunda, dia 21
	cases := []struct {
		in, rest, label string
	}{
		{"aluguel #moradia todo dia 5", "aluguel #moradia", "todo dia 5"},
		{"aluguel dia 10", "aluguel", "todo dia 10"},
		{"netflix todo mês", "netflix", "todo dia 21"},
		{"netflix mensal", "netflix", "todo dia 21"},
		{"faxina toda sexta-feira", "faxina", "toda sexta"},
		{"feira todo sábado", "feira", "todo sábado"},
		{"mesada toda semana", "mesada", "toda segunda"},
		{"ipva todo ano 15/03", "ipva", "todo ano em 15/03"},
		{"seguro anual", "seguro", "todo ano em 21/12"},
		{"academia @nubank", "academia @nubank", "todo dia 21"},
		{"aniversário 29/02 todo ano em 29/02", "aniversário 29/02", "todo ano em 29/02"},
	}
	for _, c := range cases {
		s, rest, err := app.ParseSchedule(c.in, now, sp)
		if err != nil || rest != c.rest || s.Label() != c.label {
			t.Errorf("%q → %q %q %v", c.in, rest, s.Label(), err)
		}
	}
	for _, in := range []string{"x todo dia 32", "x todo ano 31/02", "x dia 0"} {
		if _, _, err := app.ParseSchedule(in, now, sp); !errors.Is(err, app.ErrSchedule) {
			t.Errorf("%q: %v", in, err)
		}
	}
}

func TestRecurrences(t *testing.T) {
	now := time.Date(2026, 12, 21, 8, 0, 0, 0, sp)
	l := ledgerAt(t, &now)
	ctx := t.Context()

	if _, err := l.CreateRecurrence(ctx, app.NewRecurrence{Kind: app.KindExpense, AmountCents: 100, Description: " ",
		Schedule: app.Schedule{Freq: app.FreqMonthly, Day: 5}}); !errors.Is(err, app.ErrRecurrenceNoDesc) {
		t.Errorf("sem descrição: %v", err)
	}
	rent, err := l.CreateRecurrence(ctx, app.NewRecurrence{Kind: app.KindExpense, AmountCents: 150000, Description: "Aluguel",
		CategoryTag: "aluguel", Schedule: app.Schedule{Freq: app.FreqMonthly, Day: 21}})
	if err != nil {
		t.Fatal(err)
	}
	// cadastrada hoje (dia 21): a primeira é no mês que vem
	if rent.Category != "Moradia › Aluguel" || !rent.NextOn.Equal(day(2027, 1, 21)) || rent.Paused {
		t.Fatalf("%+v", rent)
	}
	salary, err := l.CreateRecurrence(ctx, app.NewRecurrence{Kind: app.KindIncome, AmountCents: 500000, Description: "Salário",
		CategoryTag: "salario", Schedule: app.Schedule{Freq: app.FreqWeekly, Day: 2}})
	if err != nil || !salary.NextOn.Equal(day(2026, 12, 22)) {
		t.Fatalf("%+v %v", salary, err)
	}

	// amanhã (terça), às 8h: só o salário vence
	now = time.Date(2026, 12, 22, 8, 0, 0, 0, sp)
	runs, err := l.RunRecurrences(ctx)
	if err != nil || len(runs) != 1 || runs[0].ID != salary.ID || len(runs[0].Txs) != 1 || runs[0].Skipped != 0 {
		t.Fatalf("%+v %v", runs, err)
	}
	tx := runs[0].Txs[0]
	if !tx.Pending() || tx.Source != app.SourceRecurring || tx.Kind != app.KindIncome || tx.AmountCents != 500000 ||
		!tx.OccurredAt.Equal(now) || tx.Category != "Salário" || !runs[0].NextOn.Equal(day(2026, 12, 29)) {
		t.Errorf("%+v %+v", tx, runs[0].Recurrence)
	}
	// rodar de novo no mesmo dia não duplica
	if runs, err := l.RunRecurrences(ctx); err != nil || len(runs) != 0 {
		t.Errorf("segunda vez: %+v %v", runs, err)
	}

	// pausada não gera; retomada volta a partir de amanhã, sem o que venceu na pausa
	if r, err := l.PauseRecurrence(ctx, salary.ID); err != nil || !r.Paused {
		t.Fatalf("%+v %v", r, err)
	}
	now = time.Date(2027, 1, 6, 9, 0, 0, 0, sp)
	if runs, err := l.RunRecurrences(ctx); err != nil || len(runs) != 0 {
		t.Errorf("pausada: %+v %v", runs, err)
	}
	if r, err := l.ResumeRecurrence(ctx, salary.ID); err != nil || r.Paused || !r.NextOn.Equal(day(2027, 1, 12)) {
		t.Errorf("retomar: %+v %v", r, err)
	}
	if err := l.DeleteRecurrence(ctx, salary.ID); err != nil {
		t.Fatal(err)
	}
	if err := l.DeleteRecurrence(ctx, salary.ID); !errors.Is(err, app.ErrNotFound) {
		t.Errorf("excluir de novo: %v", err)
	}
	if _, err := l.Recurrence(ctx, salary.ID); !errors.Is(err, app.ErrNotFound) {
		t.Errorf("excluída: %v", err)
	}

	// bot parado 5 meses: só as 3 mais recentes, as outras 2 contam como puladas; a categoria
	// arquivada vira a regra/Outros
	cats, _ := l.Categories(ctx, app.KindExpense)
	for _, c := range cats {
		if c.Name == "Aluguel" {
			if _, err := l.ArchiveCategory(ctx, c.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	now = time.Date(2027, 5, 21, 15, 0, 0, 0, sp)
	runs, err = l.RunRecurrences(ctx)
	if err != nil || len(runs) != 1 || len(runs[0].Txs) != 3 || runs[0].Skipped != 2 {
		t.Fatalf("%+v %v", runs, err)
	}
	wantDays := []time.Time{day(2027, 3, 21), day(2027, 4, 21), day(2027, 5, 21)}
	for i, v := range runs[0].Txs {
		if !v.OccurredAt.Equal(wantDays[i].Add(12*time.Hour)) || v.Category != "Outros" {
			t.Errorf("ocorrência %d: %s %q", i, v.OccurredAt.In(sp), v.Category)
		}
	}
	if !runs[0].NextOn.Equal(day(2027, 6, 21)) {
		t.Errorf("próxima: %s", runs[0].NextOn)
	}
	up, err := l.Upcoming(ctx, day(2027, 6, 22))
	if err != nil || len(up) != 1 || up[0].ID != rent.ID {
		t.Errorf("próximas: %+v %v", up, err)
	}
	if up, _ := l.Upcoming(ctx, day(2027, 6, 21)); len(up) != 0 {
		t.Errorf("fora da janela: %+v", up)
	}
}
