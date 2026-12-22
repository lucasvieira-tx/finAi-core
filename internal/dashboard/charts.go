package dashboard

import (
	"fmt"
	"html/template"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
	"github.com/lucasvieira-tx/finAi-core/internal/dashboard/chart"
	"github.com/lucasvieira-tx/finAi-core/internal/domain/money"
)

// Os gráficos de cada aba, montados a partir do app.Dashboard.

func (p page) monthAxis() (short, long, links []string) {
	for _, m := range p.D.Months {
		short = append(short, monthShort(m.Month))
		long = append(long, monthLabel(m.Month))
		if !p.File {
			links = append(links, p.With(p.Tab.Path, "mes", m.Month.Format("2006-01")))
		}
	}
	return short, long, links
}

// FlowChart: receitas × despesas nos 12 meses.
func (p page) FlowChart() template.HTML {
	x, long, links := p.monthAxis()
	var inc, exp []int64
	for _, m := range p.D.Months {
		inc, exp = append(inc, m.Income), append(exp, m.Expense)
	}
	return chart.Columns{
		Label: "Receitas e despesas nos últimos 12 meses", X: x, XLong: long, Links: links,
		Series: []chart.Series{{Name: "Receitas", Slot: 1, Values: inc}, {Name: "Despesas", Slot: 2, Values: exp}},
	}.SVG()
}

// WorthChart: patrimônio no fim de cada mês.
func (p page) WorthChart() template.HTML {
	x, long, _ := p.monthAxis()
	var v []int64
	for _, m := range p.D.Months {
		v = append(v, m.NetWorth)
	}
	return chart.Line{Label: "Patrimônio no fim de cada mês", X: x, XLong: long, Values: v, Slot: 1, Every: 2}.SVG()
}

// FixedChart: despesas fixas (recorrências e parcelas) e variáveis, empilhadas.
func (p page) FixedChart() template.HTML {
	x, long, links := p.monthAxis()
	var fixed, variable []int64
	for _, m := range p.D.Months {
		fixed, variable = append(fixed, m.Fixed), append(variable, m.Expense-m.Fixed)
	}
	return chart.Columns{
		Label: "Despesas fixas e variáveis nos últimos 12 meses", X: x, XLong: long, Links: links, Stacked: true,
		Series: []chart.Series{{Name: "Fixas", Slot: 1, Values: fixed}, {Name: "Variáveis", Slot: 2, Values: variable}},
	}.SVG()
}

// CategoryChart: as categorias do mês com a média de 3 meses como referência. Clicar filtra a
// categoria.
func (p page) CategoryChart() template.HTML {
	var bars []chart.Bar
	for _, c := range p.D.Categories {
		if c.Cents == 0 && c.AvgCents == 0 {
			continue
		}
		b := chart.Bar{Label: c.Name, Value: c.Cents, Ref: c.AvgCents,
			Title: fmt.Sprintf("%s: %s no mês · média de 3 meses %s", c.Name, money.Format(c.Cents), money.Format(c.AvgCents))}
		if !p.File && c.ID != 0 {
			b.Link = p.TxLink("cat", c.ID)
		}
		bars = append(bars, b)
	}
	if len(bars) == 0 {
		return ""
	}
	return chart.HBars{Label: "Despesas por categoria no mês", Bars: bars, Slot: 1, RefLabel: "média de 3 meses"}.SVG()
}

// Spark é a tendência de uma categoria.
func (p page) Spark(c app.DashCategory) template.HTML {
	return chart.Sparkline("Tendência de "+c.Name+" em 12 meses", c.Trend)
}

// heatClass é a faixa de um dia no mapa de calor: q0 sem gasto, q1…q5 em quintos do maior dia.
func heatClass(cents, top int64) string {
	if cents <= 0 || top <= 0 {
		return "q0"
	}
	return fmt.Sprintf("q%d", min(5, 1+(cents*5-1)/top))
}

// HeatTop é o maior gasto de um dia no mês.
func (p page) HeatTop() int64 {
	var top int64
	for _, w := range p.D.Calendar {
		for _, d := range w {
			if d.InMonth {
				top = max(top, d.Cents)
			}
		}
	}
	return top
}

// ParcelChart: parcelas futuras por mês.
func (p page) ParcelChart() template.HTML {
	var x, long []string
	var v []int64
	for _, m := range p.D.Commitments.Parcels {
		x, long, v = append(x, monthShort(m.Month)), append(long, monthLabel(m.Month)), append(v, m.Cents)
	}
	return chart.Columns{Label: "Parcelas que ainda vão cair, por mês", X: x, XLong: long,
		Series: []chart.Series{{Name: "Parcelas", Slot: 1, Values: v}}, Width: 1100, Height: 260}.SVG()
}

// ProjectionChart: saldo previsto das contas (sem cartões) nos próximos 30 dias.
func (p page) ProjectionChart() template.HTML {
	var x, long []string
	var v []int64
	for _, d := range p.D.Commitments.Projection {
		x, long, v = append(x, d.Day.Format("02/01")), append(long, d.Day.Format("02/01/2006")), append(v, d.Cents)
	}
	return chart.Line{Label: "Saldo previsto nos próximos 30 dias", X: x, XLong: long, Values: v, Slot: 1, Every: 5, Width: 1100, Height: 260}.SVG()
}

// LowestProjection é o dia de menor saldo previsto.
func (p page) LowestProjection() app.ProjectionDay {
	var low app.ProjectionDay
	for i, d := range p.D.Commitments.Projection {
		if i == 0 || d.Cents < low.Cents {
			low = d
		}
	}
	return low
}

// ParcelTotal é a soma das parcelas futuras mostradas.
func (p page) ParcelTotal() app.MonthParcels {
	var t app.MonthParcels
	for _, m := range p.D.Commitments.Parcels {
		t.Cents, t.Count = t.Cents+m.Cents, t.Count+m.Count
	}
	return t
}

// sevInfo é como cada gravidade aparece: ícone + rótulo (a cor nunca vai sozinha).
type sevInfo struct{ Class, Icon, Label string }

func severity(s app.Severity) sevInfo {
	switch s {
	case app.SevCritical:
		return sevInfo{"critical", "‼", "Crítico"}
	case app.SevSerious:
		return sevInfo{"serious", "▲", "Importante"}
	case app.SevWarning:
		return sevInfo{"warning", "!", "Atenção"}
	default:
		return sevInfo{"info", "i", "Dica"}
	}
}

// AttnLink é para onde um ponto de atenção leva ("" = nenhum; no arquivo, nenhum).
func (p page) AttnLink(a app.Attention) string {
	if p.File {
		return ""
	}
	switch {
	case a.Tab == "compromissos":
		return p.Link("/compromissos")
	case a.Rule == "categoria" && a.CategoryID != 0:
		return p.With("/gastos", "cat", a.CategoryID)
	case a.CategoryID != 0 || a.Text != "":
		v := p.Q.base().values()
		if a.CategoryID != 0 {
			v.Set("cat", fmt.Sprint(a.CategoryID))
		}
		if a.Text != "" {
			v.Set("q", a.Text)
		}
		return Prefix + "/lancamentos?" + v.Encode()
	}
	return ""
}

// TopAttention são os 3 primeiros pontos (para a Visão geral).
func (p page) TopAttention() []app.Attention { return p.D.Attention[:min(3, len(p.D.Attention))] }
