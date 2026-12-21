package scheduler

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

var sp, _ = time.LoadLocation("America/Sao_Paulo")

type fakeRuns struct {
	mu   sync.Mutex
	seen map[string]bool
	err  error
}

func (f *fakeRuns) ClaimJobRun(_ context.Context, p sqlcgen.ClaimJobRunParams) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return 0, f.err
	}
	k := p.Job + "/" + p.Period
	if f.seen[k] {
		return 0, nil
	}
	f.seen[k] = true
	return 1, nil
}

func at(y int, m time.Month, d, h, min int) time.Time { return time.Date(y, m, d, h, min, 0, 0, sp) }

func TestTick(t *testing.T) {
	now := at(2026, 12, 20, 20, 5) // domingo
	runs := &fakeRuns{seen: map[string]bool{}}
	s := New(runs, slog.New(slog.NewTextHandler(io.Discard, nil)), func() time.Time { return now })
	var weekly, always, failing, after int
	s.Add(Job{Name: "weekly", Due: Weekly(time.Sunday, Clock{20, 0}, 16*time.Hour, sp), Run: func(context.Context, time.Time) error { weekly++; return nil }})
	s.Add(Job{Name: "always", Unclaimed: true, Due: Daily(Clock{8, 0}, sp), Run: func(context.Context, time.Time) error { always++; return nil }})
	s.Add(Job{Name: "fail", Due: Daily(Clock{}, sp), Run: func(context.Context, time.Time) error { failing++; panic("x") }})
	s.Add(Job{Name: "after", Due: Daily(Clock{}, sp), Run: func(context.Context, time.Time) error { after++; return nil }})

	s.Tick(t.Context())
	s.Tick(t.Context()) // reinício no mesmo período: não repete
	if weekly != 1 || always != 2 || failing != 1 || after != 1 {
		t.Errorf("weekly=%d always=%d fail=%d after=%d", weekly, always, failing, after)
	}
	now = now.AddDate(0, 0, 7)
	s.Tick(t.Context())
	if weekly != 2 {
		t.Errorf("semana seguinte: %d", weekly)
	}

	runs.err = errors.New("banco fora")
	now = now.AddDate(0, 0, 7)
	s.Tick(t.Context())
	if weekly != 2 || always != 4 {
		t.Errorf("com o banco fora, só o job sem registro roda: weekly=%d always=%d", weekly, always)
	}
}

func TestDue(t *testing.T) {
	weekly := Weekly(time.Sunday, Clock{20, 0}, 16*time.Hour, sp)
	monthly := Monthly(Clock{9, 0}, 72*time.Hour, sp)
	daily := Daily(Clock{8, 0}, sp)
	for _, tc := range []struct {
		name string
		due  func(time.Time) string
		now  time.Time
		want string
	}{
		{"semanal antes", weekly, at(2026, 12, 20, 19, 59), ""},
		{"semanal na hora", weekly, at(2026, 12, 20, 20, 0), "2026-W51"},
		{"semanal atrasado na segunda", weekly, at(2026, 12, 21, 11, 0), "2026-W51"},
		{"semanal fora da janela", weekly, at(2026, 12, 21, 12, 30), ""},
		{"semanal no meio da semana", weekly, at(2026, 12, 23, 20, 0), ""},
		{"semanal na virada do ano", weekly, at(2027, 1, 3, 21, 0), "2026-W53"},
		{"mensal antes", monthly, at(2026, 12, 1, 8, 0), ""},
		{"mensal na hora", monthly, at(2027, 1, 1, 9, 0), "2027-01"},
		{"mensal no dia 3", monthly, at(2027, 1, 3, 23, 0), "2027-01"},
		{"mensal no dia 5", monthly, at(2027, 1, 5, 9, 0), ""},
		{"diário antes", daily, at(2026, 12, 21, 7, 59), ""},
		{"diário depois", daily, at(2026, 12, 21, 8, 0), "2026-12-21"},
		{"diário em UTC", daily, time.Date(2026, 12, 22, 2, 0, 0, 0, time.UTC), "2026-12-21"},
	} {
		if got := tc.due(tc.now); got != tc.want {
			t.Errorf("%s: %q, quer %q", tc.name, got, tc.want)
		}
	}
}

func TestClock(t *testing.T) {
	var c Clock
	if err := c.UnmarshalText([]byte("08:30")); err != nil || c != (Clock{8, 30}) || c.String() != "08:30" {
		t.Errorf("%v %v", c, err)
	}
	for _, bad := range []string{"8", "24:00", "08:60", "8:5", "aa:bb", ""} {
		if err := c.UnmarshalText([]byte(bad)); err == nil {
			t.Errorf("%q deveria falhar", bad)
		}
	}
}

func TestCheck(t *testing.T) {
	now := at(2026, 12, 21, 10, 0)
	s := New(&fakeRuns{seen: map[string]bool{}}, slog.New(slog.NewTextHandler(io.Discard, nil)), func() time.Time { return now })
	if s.Name() != "scheduler" {
		t.Errorf("Name = %q", s.Name())
	}
	if err := s.Check(t.Context()); err == nil {
		t.Error("antes da primeira volta deveria falhar")
	}
	s.Tick(t.Context())
	if !s.LastTick().Equal(now) {
		t.Errorf("LastTick = %v", s.LastTick())
	}
	now = now.Add(StaleAfter)
	if err := s.Check(t.Context()); err != nil {
		t.Errorf("no limite: %v", err)
	}
	now = now.Add(time.Second)
	if err := s.Check(t.Context()); err == nil {
		t.Error("parado há mais de 3 min deveria falhar")
	}
}
