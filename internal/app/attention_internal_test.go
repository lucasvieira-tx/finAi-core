package app

import (
	"strings"
	"testing"
	"time"
)

func TestAttentionRules(t *testing.T) {
	loc, _ := time.LoadLocation("America/Sao_Paulo")
	nov := Period{From: time.Date(2026, 11, 1, 0, 0, 0, 0, loc), To: time.Date(2026, 12, 1, 0, 0, 0, 0, loc)}
	at := func(m, d int) time.Time { return time.Date(2026, time.Month(m), d, 12, 0, 0, 0, loc) }
	exp := func(id int64, cents int64, desc string, root int64, when time.Time) DashboardTx {
		return DashboardTx{ID: id, Kind: KindExpense, Cents: cents, Description: desc, RootID: root, Root: "Cat", CategoryID: root, OccurredAt: when}
	}
	base := func() Dashboard {
		return Dashboard{Query: DashboardQuery{Month: nov}, Income: 1000000, Expense: 500000, AvgIncome: 1000000, AvgExpense: 500000, Liquid: 3000000}
	}
	has := func(as []Attention, rule string) *Attention {
		for i := range as {
			if as[i].Rule == rule {
				return &as[i]
			}
		}
		return nil
	}

	cases := []struct {
		name  string
		setup func(d *Dashboard) ([]BudgetStatus, []Recurrence)
		rule  string
		want  string // trecho do título ("" = a regra não pode aparecer)
		sev   Severity
	}{
		{"categoria acima", func(d *Dashboard) ([]BudgetStatus, []Recurrence) {
			d.Categories = []DashCategory{{ID: 7, Name: "Alimentação", Cents: 124000, AvgCents: 90000}}
			return nil, nil
		}, "categoria", "Alimentação 38% acima da média", SevWarning},
		{"categoria muito acima", func(d *Dashboard) ([]BudgetStatus, []Recurrence) {
			d.Categories = []DashCategory{{ID: 7, Name: "Lazer", Cents: 200000, AvgCents: 100000}}
			return nil, nil
		}, "categoria", "Lazer 100% acima", SevSerious},
		{"categoria pouco em reais", func(d *Dashboard) ([]BudgetStatus, []Recurrence) {
			d.Categories = []DashCategory{{ID: 7, Name: "Café", Cents: 6000, AvgCents: 2000}}
			return nil, nil
		}, "categoria", "", 0},
		{"orçamento estourado", func(*Dashboard) ([]BudgetStatus, []Recurrence) {
			return []BudgetStatus{{Budget: Budget{CategoryID: 7, Category: "Mercado", LimitCents: 100000}, Spent: Totals{Cents: 120000}, Pct: 120}}, nil
		}, "orcamento", "Orçamento de Mercado estourado", SevSerious},
		{"orçamento 85%", func(*Dashboard) ([]BudgetStatus, []Recurrence) {
			return []BudgetStatus{{Budget: Budget{CategoryID: 7, Category: "Mercado", LimitCents: 100000}, Spent: Totals{Cents: 85000}, Pct: 85}}, nil
		}, "orcamento", "em 85%", SevWarning},
		{"orçamento no ritmo", func(*Dashboard) ([]BudgetStatus, []Recurrence) {
			return []BudgetStatus{{Budget: Budget{CategoryID: 7, Category: "Mercado", LimitCents: 100000}, Spent: Totals{Cents: 50000}, Pct: 50, PaceCents: 150000}}, nil
		}, "orcamento", "no ritmo de passar", SevWarning},
		{"sobra negativa", func(d *Dashboard) ([]BudgetStatus, []Recurrence) {
			d.Expense = 1200000
			return nil, nil
		}, "sobra", "Gastou mais do que recebeu em novembro", SevSerious},
		{"reserva baixa", func(d *Dashboard) ([]BudgetStatus, []Recurrence) {
			d.Liquid = 1000000
			return nil, nil
		}, "reserva", "Reserva de 2,0 meses", SevWarning},
		{"reserva crítica", func(d *Dashboard) ([]BudgetStatus, []Recurrence) {
			d.Liquid = 200000
			return nil, nil
		}, "reserva", "Reserva de 0,4 mês", SevCritical},
		{"reserva com filtro não conta", func(d *Dashboard) ([]BudgetStatus, []Recurrence) {
			d.Liquid, d.Query.AccountID = 200000, 3
			return nil, nil
		}, "reserva", "", 0},
		{"comprometido", func(d *Dashboard) ([]BudgetStatus, []Recurrence) {
			d.Commitments = Commitments{BillsCents: 400000}
			return nil, nil
		}, "comprometido", "40% da renda", SevWarning},
		{"recorrência mais cara", func(d *Dashboard) ([]BudgetStatus, []Recurrence) {
			a, b := exp(1, 2190, "Spotify", 9, at(10, 15)), exp(2, 2490, "Spotify", 9, at(11, 15))
			a.RecurrenceID, b.RecurrenceID = 5, 5
			d.rows = []DashboardTx{a, b}
			return nil, nil
		}, "recorrencia", "Spotify ficou 14% mais cara", SevWarning},
		{"fora do padrão", func(d *Dashboard) ([]BudgetStatus, []Recurrence) {
			for i := range 6 {
				d.rows = append(d.rows, exp(int64(i), 10000, "mercado", 7, at(6+i, 3)))
			}
			d.rows = append(d.rows, exp(99, 50000, "Churrasco", 7, at(11, 20)))
			return nil, nil
		}, "fora-do-padrao", "Gasto fora do padrão em Cat", SevInfo},
		{"assinatura", func(d *Dashboard) ([]BudgetStatus, []Recurrence) {
			d.rows = []DashboardTx{exp(1, 3990, "NETFLIX.COM 123", 9, at(9, 5)), exp(2, 3990, "Netflix.com 456", 9, at(10, 5)), exp(3, 4100, "netflix com", 9, at(11, 5))}
			return nil, nil
		}, "assinatura", "netflix com parece uma conta fixa", SevInfo},
		{"assinatura já cadastrada", func(d *Dashboard) ([]BudgetStatus, []Recurrence) {
			d.rows = []DashboardTx{exp(1, 3990, "Netflix", 9, at(9, 5)), exp(2, 3990, "Netflix", 9, at(10, 5)), exp(3, 3990, "Netflix", 9, at(11, 5))}
			return nil, []Recurrence{{Description: "netflix"}}
		}, "assinatura", "", 0},
		{"valores diferentes não são assinatura", func(d *Dashboard) ([]BudgetStatus, []Recurrence) {
			d.rows = []DashboardTx{exp(1, 3000, "Padaria", 9, at(9, 5)), exp(2, 6000, "Padaria", 9, at(10, 5)), exp(3, 3000, "Padaria", 9, at(11, 5))}
			return nil, nil
		}, "assinatura", "", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := base()
			budgets, recs := c.setup(&d)
			as := attentionFor(d, budgets, recs, loc)
			a := has(as, c.rule)
			if c.want == "" {
				if a != nil {
					t.Fatalf("não devia aparecer: %+v", a)
				}
				return
			}
			if a == nil {
				t.Fatalf("faltou a regra %s: %+v", c.rule, as)
			}
			if !strings.Contains(a.Title, c.want) || a.Severity != c.sev || a.Detail == "" {
				t.Errorf("%+v", *a)
			}
		})
	}

	// ordem: crítico antes de aviso antes de informação
	d := base()
	d.Liquid = 200000
	d.Categories = []DashCategory{{ID: 7, Name: "Alimentação", Cents: 124000, AvgCents: 90000}}
	d.rows = []DashboardTx{exp(1, 3990, "Netflix", 9, at(9, 5)), exp(2, 3990, "Netflix", 9, at(10, 5)), exp(3, 3990, "Netflix", 9, at(11, 5))}
	as := attentionFor(d, nil, nil, loc)
	if len(as) != 3 || as[0].Rule != "reserva" || as[1].Rule != "categoria" || as[2].Rule != "assinatura" {
		t.Errorf("ordem: %+v", as)
	}
	if as[2].Text != "netflix" || as[1].CategoryID != 7 {
		t.Errorf("links: %+v", as)
	}
}
