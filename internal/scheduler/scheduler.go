// Package scheduler roda os jobs do bot em horários definidos (ADR 0015 §1). Um ticker chama
// cada job; o job diz se está na hora e de qual período. Os jobs periódicos gravam o período em
// job_runs antes de rodar: só roda quem gravou, então um reinício não repete um resumo e um
// período perdido com o bot parado roda quando ele volta (dentro da janela do job).
package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// Interval é de quanto em quanto tempo os jobs são verificados.
const Interval = time.Minute

// Runs grava os períodos já rodados (implementado por sqlcgen.Queries).
type Runs interface {
	ClaimJobRun(ctx context.Context, arg sqlcgen.ClaimJobRunParams) (int64, error)
}

// Job é uma tarefa agendada.
type Job struct {
	Name string
	// Due devolve a chave do período que deve rodar agora (ex.: "2026-W51"), ou "" se não é hora.
	Due func(now time.Time) string
	// Unclaimed: roda a cada verificação em que Due != "", sem gravar em job_runs. Para jobs
	// que guardam o próprio estado no banco (recorrências).
	Unclaimed bool
	Run       func(ctx context.Context, now time.Time) error
}

// Scheduler verifica os jobs a cada Interval.
type Scheduler struct {
	runs Runs
	log  *slog.Logger
	now  func() time.Time
	jobs []Job

	lastTick atomic.Int64 // unix nano da última volta (para o /healthz)
}

// New cria o Scheduler. now pode ser nil (time.Now).
func New(runs Runs, log *slog.Logger, now func() time.Time) *Scheduler {
	if now == nil {
		now = time.Now
	}
	return &Scheduler{runs: runs, log: log, now: now}
}

// Add registra um job.
func (s *Scheduler) Add(j Job) {
	if j.Name == "" || j.Due == nil || j.Run == nil {
		panic("scheduler: job incompleto")
	}
	s.jobs = append(s.jobs, j)
}

// Run verifica os jobs agora e depois a cada Interval, até ctx acabar.
func (s *Scheduler) Run(ctx context.Context) error {
	t := time.NewTicker(Interval)
	defer t.Stop()
	for {
		s.Tick(ctx)
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// Tick verifica cada job uma vez. Um job que falha não impede os outros; o erro vai para o log
// (sem dados financeiros: os jobs devolvem erros sem valores).
func (s *Scheduler) Tick(ctx context.Context) {
	now := s.now()
	defer func() { s.lastTick.Store(s.now().UnixNano()) }()
	for _, j := range s.jobs {
		if ctx.Err() != nil {
			return
		}
		period := j.Due(now)
		if period == "" {
			continue
		}
		if !j.Unclaimed {
			n, err := s.runs.ClaimJobRun(ctx, sqlcgen.ClaimJobRunParams{Job: j.Name, Period: period})
			if err != nil {
				s.log.Error("agendador: falha ao registrar o job", "job", j.Name, "err", err)
				continue
			}
			if n == 0 {
				continue // já rodou neste período
			}
		}
		start := time.Now()
		if err := s.safeRun(ctx, j, now); err != nil {
			s.log.Error("agendador: job falhou", "job", j.Name, "period", period, "err", err)
			continue
		}
		if !j.Unclaimed {
			s.log.Info("agendador: job rodou", "job", j.Name, "period", period, "ms", time.Since(start).Milliseconds())
		}
	}
}

// StaleAfter é quanto tempo sem volta faz o /healthz acusar o agendador.
const StaleAfter = 3 * Interval

// Name implementa httpserver.HealthChecker.
func (s *Scheduler) Name() string { return "scheduler" }

// Check falha se o agendador não deu uma volta nos últimos StaleAfter (travado ou parado).
// Um job longo (ex.: o resumo mensal) atrasa a volta seguinte, mas não por minutos.
func (s *Scheduler) Check(context.Context) error {
	last := s.lastTick.Load()
	if last == 0 {
		return fmt.Errorf("agendador ainda não rodou")
	}
	if age := s.now().Sub(time.Unix(0, last)); age > StaleAfter {
		return fmt.Errorf("agendador parado há %s", age.Round(time.Second))
	}
	return nil
}

// LastTick é a hora da última volta (zero se ainda não rodou).
func (s *Scheduler) LastTick() time.Time {
	if v := s.lastTick.Load(); v != 0 {
		return time.Unix(0, v)
	}
	return time.Time{}
}

func (s *Scheduler) safeRun(ctx context.Context, j Job, now time.Time) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return j.Run(ctx, now)
}

// Clock é um horário do dia (HH:MM), lido de variáveis como RECURRING_AT.
type Clock struct{ Hour, Minute int }

// UnmarshalText lê "HH:MM".
func (c *Clock) UnmarshalText(b []byte) error {
	h, m, ok := strings.Cut(strings.TrimSpace(string(b)), ":")
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	if !ok || err1 != nil || err2 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 || len(m) != 2 {
		return fmt.Errorf("horário inválido %q: use HH:MM, ex.: 08:00", string(b))
	}
	*c = Clock{hh, mm}
	return nil
}

func (c Clock) String() string { return fmt.Sprintf("%02d:%02d", c.Hour, c.Minute) }

// on é o instante deste horário no dia de t (no fuso de t).
func (c Clock) on(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), c.Hour, c.Minute, 0, 0, t.Location())
}

// Daily: a partir do horário at, uma vez por dia. Chave: "2006-01-02".
func Daily(at Clock, loc *time.Location) func(time.Time) string {
	return func(now time.Time) string {
		now = now.In(loc)
		if now.Before(at.on(now)) {
			return ""
		}
		return now.Format("2006-01-02")
	}
}

// Weekly: no dia da semana day a partir de at, até window depois (o atraso tolerado com o bot
// parado). Chave: a semana ISO, "2026-W51".
func Weekly(day time.Weekday, at Clock, window time.Duration, loc *time.Location) func(time.Time) string {
	return func(now time.Time) string {
		now = now.In(loc)
		back := (int(now.Weekday()) - int(day) + 7) % 7
		start := at.on(now.AddDate(0, 0, -back))
		if now.Before(start) {
			start = start.AddDate(0, 0, -7)
		}
		if now.Sub(start) > window {
			return ""
		}
		y, w := start.ISOWeek()
		return fmt.Sprintf("%d-W%02d", y, w)
	}
}

// Monthly: no dia 1 a partir de at, até window depois. Chave: o mês, "2026-12".
func Monthly(at Clock, window time.Duration, loc *time.Location) func(time.Time) string {
	return func(now time.Time) string {
		now = now.In(loc)
		start := at.on(time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc))
		if now.Before(start) || now.Sub(start) > window {
			return ""
		}
		return start.Format("2006-01")
	}
}
