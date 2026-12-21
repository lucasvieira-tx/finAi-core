package telegram

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
)

type fakeUsage struct{ u ai.Usage }

func (f fakeUsage) MonthUsage(context.Context) (ai.Usage, error) { return f.u, nil }

func TestUsageCommand(t *testing.T) {
	dec := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		u    ai.Usage
		want []string
		not  []string
	}{
		{ai.Usage{Enabled: true, Calls: 37, CostMicro: 40_000, BudgetMicro: 5_000_000, MonthStart: dec},
			[]string{"IA em dezembro", "37 chamadas", "US$ 0,04 de US$ 5,00", "(0%)"}, []string{"desligada", "Teto"}},
		{ai.Usage{Enabled: true, Calls: 1, CostMicro: 5_000_000, BudgetMicro: 5_000_000, MonthStart: dec},
			[]string{"1 chamada ", "(100%)", "Teto atingido", "1º de janeiro"}, nil},
		{ai.Usage{Enabled: false, BudgetMicro: 5_000_000, MonthStart: dec},
			[]string{"0 chamadas", "desligada", "OPENAI_API_KEY"}, nil},
	}
	for _, tc := range cases {
		d, c, _ := newTestDispatcher()
		RegisterUsage(d, fakeUsage{tc.u})
		d.Dispatch(t.Context(), msg(1, "/uso"))
		out := c.all()
		if len(out) != 1 {
			t.Fatalf("saída: %+v", out)
		}
		for _, w := range tc.want {
			if !strings.Contains(out[0].Reply.Text, w) {
				t.Errorf("faltou %q em %q", w, out[0].Reply.Text)
			}
		}
		for _, n := range tc.not {
			if strings.Contains(out[0].Reply.Text, n) {
				t.Errorf("não deveria ter %q em %q", n, out[0].Reply.Text)
			}
		}
	}
}
