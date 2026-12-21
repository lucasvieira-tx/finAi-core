// Package report desenha os gráficos (PNG) e o PDF dos relatórios (ADR 0014). Ele só recebe
// dados já calculados pelo app: não acessa o banco nem a IA.
package report

import (
	"bytes"
	"errors"
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"

	"gonum.org/v1/plot"
	"gonum.org/v1/plot/plotter"
	"gonum.org/v1/plot/vg"
	"gonum.org/v1/plot/vg/draw"
	"gonum.org/v1/plot/vg/vgimg"

	"github.com/lucasvieira-tx/finAi-core/internal/domain/money"
)

// Estilo dos gráficos, num só lugar.
const (
	width        = 8 * vg.Inch // 1200 px a 150 DPI
	height       = 5 * vg.Inch // 750 px
	dpi          = 150
	maxBars      = 8 // categorias; o resto vira "Outras"
	maxLabelRune = 22
)

var (
	colorExpense = color.RGBA{R: 0xd6, G: 0x45, B: 0x45, A: 0xff}
	colorIncome  = color.RGBA{R: 0x2a, G: 0x9d, B: 0x6f, A: 0xff}
	colorBar     = color.RGBA{R: 0x3b, G: 0x6e, B: 0xa8, A: 0xff}
	colorGrid    = color.Gray{Y: 0xe0}
)

// ErrNoData: não há o que desenhar (tudo zero).
var ErrNoData = errors.New("report: sem dados para o gráfico")

// Slice é uma barra do gráfico de categorias.
type Slice struct {
	Label string
	Cents int64
}

// Month é um grupo do gráfico de evolução.
type Month struct {
	Label           string // "jul", "ago"…
	Income, Expense int64
}

// CategoryChart desenha as despesas por categoria em barras horizontais, a maior em cima. Com
// mais de 8 categorias, as menores somam "Outras". slices vem do maior para o menor.
func CategoryChart(title string, slices []Slice) ([]byte, error) {
	var kept []Slice
	var rest int64
	for _, s := range slices {
		switch {
		case s.Cents <= 0:
		case len(kept) < maxBars-1 || (len(kept) == maxBars-1 && len(slices) == maxBars):
			kept = append(kept, s)
		default:
			rest += s.Cents
		}
	}
	if rest > 0 {
		kept = append(kept, Slice{Label: "Outras", Cents: rest})
	}
	if len(kept) == 0 {
		return nil, ErrNoData
	}

	p := newPlot(title)
	n := len(kept)
	vals := make(plotter.Values, n)
	names := make([]string, n)
	labels := plotter.XYLabels{XYs: make(plotter.XYs, n), Labels: make([]string, n)}
	var maxV float64
	for i, s := range kept { // de baixo para cima: a maior fica no topo
		j := n - 1 - i
		v := reais(s.Cents)
		vals[j], names[j] = v, shorten(s.Label)
		labels.XYs[j] = plotter.XY{X: v, Y: float64(j)}
		labels.Labels[j] = "  " + money.Format(s.Cents)
		maxV = math.Max(maxV, v)
	}
	bars, err := plotter.NewBarChart(vals, vg.Points(min(40, 260/float64(n))))
	if err != nil {
		return nil, fmt.Errorf("report: barras: %w", err)
	}
	bars.Horizontal = true
	bars.Color = colorBar
	bars.LineStyle.Width = 0
	p.Add(grid())
	p.Add(bars)
	lbl, err := plotter.NewLabels(labels)
	if err != nil {
		return nil, fmt.Errorf("report: rótulos: %w", err)
	}
	for i := range lbl.TextStyle {
		lbl.TextStyle[i].Font.Size = vg.Points(10)
		lbl.TextStyle[i].YAlign = draw.YCenter
	}
	p.Add(lbl)
	p.NominalY(names...)
	p.X.Min, p.X.Max = 0, maxV*1.3 // espaço para o rótulo do valor
	p.X.Tick.Marker = brlTicks{}
	p.Y.Tick.Label.Font.Size = vg.Points(11)
	return encodePNG(p)
}

// MonthsChart desenha receitas × despesas por mês, em barras agrupadas.
func MonthsChart(title string, months []Month) ([]byte, error) {
	if len(months) == 0 {
		return nil, ErrNoData
	}
	inc := make(plotter.Values, len(months))
	exp := make(plotter.Values, len(months))
	names := make([]string, len(months))
	var hasData bool
	for i, m := range months {
		inc[i], exp[i], names[i] = reais(m.Income), reais(m.Expense), m.Label
		hasData = hasData || m.Income > 0 || m.Expense > 0
	}
	if !hasData {
		return nil, ErrNoData
	}
	p := newPlot(title)
	w := vg.Points(28)
	bi, err := plotter.NewBarChart(inc, w)
	if err != nil {
		return nil, fmt.Errorf("report: barras: %w", err)
	}
	be, err := plotter.NewBarChart(exp, w)
	if err != nil {
		return nil, fmt.Errorf("report: barras: %w", err)
	}
	bi.Color, be.Color = colorIncome, colorExpense
	bi.LineStyle.Width, be.LineStyle.Width = 0, 0
	bi.Offset, be.Offset = -w/2, w/2
	p.Add(grid(), bi, be)
	p.Legend.Add("Receitas", bi)
	p.Legend.Add("Despesas", be)
	p.Legend.Top = true
	p.Legend.TextStyle.Font.Size = vg.Points(11)
	p.NominalX(names...)
	p.X.Min, p.X.Max = -0.6, float64(len(months))-0.4 // as barras das pontas não encostam na borda
	p.Legend.XOffs = -vg.Points(12)
	p.Y.Min = 0
	p.Y.Max *= 1.15 // espaço para a legenda
	p.Y.Tick.Marker = brlTicks{}
	p.X.Tick.Label.Font.Size = vg.Points(11)
	return encodePNG(p)
}

func newPlot(title string) *plot.Plot {
	p := plot.New()
	p.Title.Text = title
	p.Title.TextStyle.Font.Size = vg.Points(15)
	p.Title.Padding = vg.Points(8)
	p.X.Tick.Label.Font.Size = vg.Points(10)
	p.Y.Tick.Label.Font.Size = vg.Points(10)
	return p
}

func grid() *plotter.Grid {
	g := plotter.NewGrid()
	g.Vertical.Color, g.Horizontal.Color = colorGrid, colorGrid
	return g
}

func encodePNG(p *plot.Plot) ([]byte, error) {
	c := vgimg.PngCanvas{Canvas: vgimg.NewWith(vgimg.UseWH(width, height), vgimg.UseDPI(dpi))}
	p.Draw(draw.New(c))
	var buf bytes.Buffer
	if _, err := c.WriteTo(&buf); err != nil {
		return nil, fmt.Errorf("report: png: %w", err)
	}
	return buf.Bytes(), nil
}

// reais converte para o eixo do gráfico. Só para desenhar: as contas são todas em centavos.
func reais(cents int64) float64 { return float64(cents) / 100 }

func shorten(s string) string {
	if r := []rune(s); len(r) > maxLabelRune {
		return string(r[:maxLabelRune-1]) + "…"
	}
	return s
}

// brlTicks são as marcas do eixo em reais: "R$ 500", "R$ 1,5 mil".
type brlTicks struct{}

func (brlTicks) Ticks(lo, hi float64) []plot.Tick {
	ticks := plot.DefaultTicks{}.Ticks(lo, hi)
	for i := range ticks {
		if ticks[i].Label != "" {
			ticks[i].Label = shortBRL(ticks[i].Value)
		}
	}
	return ticks
}

func shortBRL(v float64) string {
	switch {
	case v >= 1_000_000:
		return "R$ " + decimal(v/1_000_000) + " mi"
	case v >= 1000:
		return "R$ " + decimal(v/1000) + " mil"
	}
	return "R$ " + decimal(v)
}

func decimal(v float64) string {
	s := strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64)
	return strings.Replace(s, ".", ",", 1)
}
