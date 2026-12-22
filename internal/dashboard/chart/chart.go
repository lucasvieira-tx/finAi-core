// Package chart desenha os gráficos do painel em SVG (ADR 0018 §7): colunas (agrupadas ou
// empilhadas), linha, barras horizontais e sparkline. Só recebe números prontos; as cores vêm
// de classes CSS (s1…s8), então o SVG funciona igual no claro e no escuro, e nada é inline
// (a CSP do painel proíbe style). Cada marca tem <title> com o valor e pode ser um link.
package chart

import (
	"fmt"
	"html/template"
	"math"
	"strconv"
	"strings"

	"github.com/lucasvieira-tx/finAi-core/internal/domain/money"
)

// Medidas fixas (dataviz: barras até 24px, ponta arredondada de 4px, linhas de 2px, marcadores
// de 8px, 2px de espaço entre barras que se tocam).
const (
	maxBar   = 24
	radius   = 4
	gap      = 2
	padLeft  = 64
	padRight = 16
	padTop   = 16
	padBot   = 28
)

// Series é uma série de valores em centavos. Slot é a cor (1…8, em ordem fixa).
type Series struct {
	Name   string
	Slot   int
	Values []int64
}

// Columns são colunas por categoria do eixo X (meses, em geral).
type Columns struct {
	Label   string   // nome acessível do gráfico
	X       []string // rótulos do eixo
	XLong   []string // rótulos completos para as dicas (opcional)
	Series  []Series
	Stacked bool
	Links   []string // um por posição do eixo (opcional)
	Width   int      // padrão 640
	Height  int      // padrão 240
}

// Line é uma série ao longo do eixo X (patrimônio, projeção).
type Line struct {
	Label  string
	X      []string
	XLong  []string
	Values []int64
	Slot   int
	Width  int
	Height int
	Every  int // mostra 1 rótulo do eixo a cada Every (padrão: todos)
}

// Bar é uma linha das barras horizontais. Ref (opcional, > 0) é uma marca de referência
// (ex.: a média).
type Bar struct {
	Label string
	Value int64
	Ref   int64
	Title string // dica (padrão: rótulo e valor)
	Link  string
}

// HBars são barras horizontais com o rótulo à esquerda e o valor na ponta.
type HBars struct {
	Label    string
	Bars     []Bar
	Slot     int
	RefLabel string // nome da referência (ex.: "média de 3 meses")
	Width    int
}

func esc(s string) string { return template.HTMLEscapeString(s) }

func f(v float64) string { return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64) }

// Compact é o valor curto do eixo: "R$ 0", "R$ 950", "R$ 1,2 mil", "R$ 15 mil", "R$ 1,3 mi".
func Compact(cents int64) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	r := float64(cents) / 100
	switch {
	case r >= 1e6:
		return sign + "R$ " + decimal(r/1e6) + " mi"
	case r >= 1e3:
		return sign + "R$ " + decimal(r/1e3) + " mil"
	default:
		return sign + "R$ " + strconv.FormatFloat(math.Round(r), 'f', 0, 64)
	}
}

func decimal(v float64) string {
	if v >= 10 {
		return strconv.FormatFloat(math.Round(v), 'f', 0, 64)
	}
	return strings.Replace(strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64), ".", ",", 1)
}

// nice devolve o topo do eixo e o passo: 4 divisões com passos de 1, 2, 2,5 ou 5 × 10^k.
func nice(maxV int64) (top, step int64) {
	if maxV <= 0 {
		return 100_00, 25_00
	}
	raw := float64(maxV) / 4
	p := math.Pow(10, math.Floor(math.Log10(raw)))
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if m*p >= raw {
			step = int64(math.Ceil(m * p))
			break
		}
	}
	step = max(step, 1)
	top = step * ((maxV + step - 1) / step)
	return top, step
}

// niceRange é o eixo para valores que podem ser negativos (sempre inclui o zero).
func niceRange(minV, maxV int64) (lo, hi, step int64) {
	minV, maxV = min(minV, 0), max(maxV, 0)
	span := maxV - minV
	if span == 0 {
		span = 100_00
	}
	_, step = nice(span)
	lo = -step * ((-minV + step - 1) / step)
	hi = step * ((maxV + step - 1) / step)
	if hi == lo {
		hi = lo + step
	}
	return lo, hi, step
}

// column é o caminho de uma coluna de x a x+w, da base até y (y < base), com a ponta de cima
// arredondada; round = false deixa a ponta reta (segmento do meio de uma pilha).
func column(x, y, w, base float64, round bool) string {
	h := base - y
	if h <= 0 {
		return ""
	}
	r := math.Min(radius, math.Min(w/2, h))
	if !round {
		r = 0
	}
	return fmt.Sprintf("M%s %sV%sQ%s %s %s %sH%sQ%s %s %s %sV%sZ",
		f(x), f(base), f(y+r), f(x), f(y), f(x+r), f(y), f(x+w-r), f(x+w), f(y), f(x+w), f(y+r), f(base))
}

// bar é uma barra horizontal de x0 até x1 (x1 > x0) com a ponta da direita arredondada.
func bar(x0, x1, y, h float64) string {
	w := x1 - x0
	if w <= 0 {
		return ""
	}
	r := math.Min(radius, math.Min(h/2, w))
	return fmt.Sprintf("M%s %sH%sQ%s %s %s %sV%sQ%s %s %s %sH%sZ",
		f(x0), f(y), f(x1-r), f(x1), f(y), f(x1), f(y+r), f(y+h-r), f(x1), f(y+h), f(x1-r), f(y+h), f(x0))
}

type svg struct{ strings.Builder }

func (s *svg) open(w, h int, label string, class ...string) {
	s.pf(`<svg class="chart%s" viewBox="0 0 %d %d" role="img" aria-label="%s" xmlns="http://www.w3.org/2000/svg">`, classes(class), w, h, esc(label))
}

func (s *svg) close() template.HTML {
	s.put("</svg>")
	return template.HTML(s.String()) //nolint:gosec // montado aqui, com todo texto escapado
}

// yAxis desenha as linhas de grade e os rótulos de lo a hi.
func (s *svg) yAxis(lo, hi, step int64, y func(int64) float64, width int) {
	for v := lo; v <= hi; v += step {
		cls := "grid"
		if v == 0 {
			cls = "axis"
		}
		s.pf(`<line class="%s" x1="%d" x2="%d" y1="%s" y2="%s"/>`, cls, padLeft, width-padRight, f(y(v)), f(y(v)))
		s.pf(`<text class="tick" x="%d" y="%s" text-anchor="end" dy="0.32em">%s</text>`, padLeft-8, f(y(v)), esc(Compact(v)))
	}
}

func (s *svg) xLabel(x float64, height int, label string) {
	s.pf(`<text class="tick" x="%s" y="%d" text-anchor="middle">%s</text>`, f(x), height-8, esc(label))
}

func pick(long []string, short []string, i int) string {
	if i < len(long) && long[i] != "" {
		return long[i]
	}
	return short[i]
}

// SVG desenha as colunas.
func (c Columns) SVG() template.HTML {
	w, h := c.Width, c.Height
	if w == 0 {
		w = 640
	}
	if h == 0 {
		h = 240
	}
	n := len(c.X)
	var top int64
	for i := range n {
		var stack int64
		for _, s := range c.Series {
			if i < len(s.Values) {
				if c.Stacked {
					stack += max(s.Values[i], 0)
				} else {
					top = max(top, s.Values[i])
				}
			}
		}
		top = max(top, stack)
	}
	hi, step := nice(top)
	base := float64(h - padBot)
	y := func(v int64) float64 { return base - float64(v)/float64(hi)*(base-padTop) }

	var s svg
	s.open(w, h, c.Label, wide(w))
	s.yAxis(0, hi, step, y, w)
	band := float64(w-padLeft-padRight) / float64(max(n, 1))
	groups := len(c.Series)
	if c.Stacked {
		groups = 1
	}
	bw := math.Min(maxBar, (band*0.7-float64(groups-1)*gap)/float64(groups))
	for i := range n {
		x0 := float64(padLeft) + band*float64(i) + (band-(bw*float64(groups)+gap*float64(groups-1)))/2
		var tip []string
		for _, sr := range c.Series {
			if i < len(sr.Values) {
				tip = append(tip, sr.Name+": "+money.Format(sr.Values[i]))
			}
		}
		title := pick(c.XLong, c.X, i) + " — " + strings.Join(tip, " · ")
		if i < len(c.Links) && c.Links[i] != "" {
			s.pf(`<a href="%s">`, esc(c.Links[i]))
		}
		s.pf(`<g class="mark"><title>%s</title><rect class="hit" x="%s" y="%d" width="%s" height="%s"/>`,
			esc(title), f(float64(padLeft)+band*float64(i)), padTop, f(band), f(base-padTop))
		var acc int64
		last := -1
		for k, sr := range c.Series {
			if i < len(sr.Values) && sr.Values[i] > 0 {
				last = k
			}
		}
		for k, sr := range c.Series {
			if i >= len(sr.Values) || sr.Values[i] <= 0 {
				continue
			}
			v := sr.Values[i]
			if c.Stacked {
				bottom := base
				if acc > 0 {
					bottom = y(acc) - gap
				}
				s.pf(`<path class="f%d" d="%s"/>`, sr.Slot, column(x0, y(acc+v), bw, bottom, k == last))
				acc += v
				continue
			}
			x := x0 + float64(k)*(bw+gap)
			s.pf(`<path class="f%d" d="%s"/>`, sr.Slot, column(x, y(v), bw, base, true))
		}
		s.put("</g>")
		if i < len(c.Links) && c.Links[i] != "" {
			s.put("</a>")
		}
		s.xLabel(float64(padLeft)+band*(float64(i)+0.5), h, c.X[i])
	}
	return s.close()
}

// SVG desenha a linha, com a área clara embaixo e o último ponto rotulado.
func (l Line) SVG() template.HTML {
	w, h := l.Width, l.Height
	if w == 0 {
		w = 640
	}
	if h == 0 {
		h = 220
	}
	n := len(l.Values)
	if n == 0 {
		return ""
	}
	minV, maxV := l.Values[0], l.Values[0]
	for _, v := range l.Values {
		minV, maxV = min(minV, v), max(maxV, v)
	}
	lo, hi, step := niceRange(minV, maxV)
	base := float64(h - padBot)
	y := func(v int64) float64 { return base - float64(v-lo)/float64(hi-lo)*(base-padTop) }
	band := float64(w-padLeft-padRight-40) / float64(max(n-1, 1))
	x := func(i int) float64 { return float64(padLeft) + 8 + band*float64(i) }
	if n == 1 {
		x = func(int) float64 { return float64(padLeft) + float64(w-padLeft-padRight)/2 }
	}
	slot := max(l.Slot, 1)

	var s svg
	s.open(w, h, l.Label, wide(w))
	s.yAxis(lo, hi, step, y, w)
	var pts strings.Builder
	for i, v := range l.Values {
		if i > 0 {
			pts.WriteByte(' ')
		}
		fmt.Fprintf(&pts, "%s,%s", f(x(i)), f(y(v)))
	}
	zero := y(max(lo, 0))
	s.pf(`<path class="a%d" d="M%s %s L%s L%s %sZ"/>`, slot, f(x(0)), f(zero), strings.ReplaceAll(pts.String(), " ", " L"), f(x(n-1)), f(zero))
	s.pf(`<polyline class="l%d" points="%s"/>`, slot, pts.String())
	every := max(l.Every, 1)
	for i, v := range l.Values {
		hx0 := math.Max(float64(padLeft), x(i)-band/2)
		hx1 := math.Min(float64(w-padRight), x(i)+band/2)
		s.pf(`<g class="mark"><title>%s — %s</title><rect class="hit" x="%s" y="%d" width="%s" height="%s"/>`,
			esc(pick(l.XLong, l.X, i)), esc(money.Format(v)), f(hx0), padTop, f(hx1-hx0), f(base-padTop))
		r := 0.0
		if i == n-1 {
			r = 4
		}
		s.pf(`<circle class="dot f%d" cx="%s" cy="%s" r="%s"/></g>`, slot, f(x(i)), f(y(v)), f(math.Max(r, 0.01)))
		if i%every == 0 || i == n-1 {
			s.xLabel(x(i), h, l.X[i])
		}
	}
	last := l.Values[n-1]
	s.pf(`<text class="value" x="%s" y="%s" text-anchor="end" dy="-0.6em">%s</text>`, f(x(n-1)), f(y(last)), esc(Compact(last)))
	return s.close()
}

// SVG desenha as barras horizontais (até a maior; a referência como um traço tracejado).
func (b HBars) SVG() template.HTML {
	w := b.Width
	if w == 0 {
		w = 640
	}
	const row, thick, labelW, valueW = 34, 16, 170, 92
	h := padTop + row*len(b.Bars) + 4
	if b.RefLabel != "" {
		h += 18
	}
	var top int64
	for _, r := range b.Bars {
		top = max(top, r.Value, r.Ref)
	}
	top = max(top, 1)
	x0 := float64(labelW)
	x := func(v int64) float64 { return x0 + float64(v)/float64(top)*float64(w-labelW-valueW) }
	slot := max(b.Slot, 1)

	var s svg
	s.open(w, h, b.Label, "hbars")
	for i, r := range b.Bars {
		yy := float64(padTop + i*row)
		title := r.Title
		if title == "" {
			title = r.Label + ": " + money.Format(r.Value)
		}
		if r.Link != "" {
			s.pf(`<a href="%s">`, esc(r.Link))
		}
		s.pf(`<g class="mark"><title>%s</title><rect class="hit" x="0" y="%s" width="%d" height="%d"/>`, esc(title), f(yy), w, row)
		s.pf(`<text class="label" x="%s" y="%s" text-anchor="end" dy="0.32em">%s</text>`, f(x0-10), f(yy+thick/2), esc(truncate(r.Label, 22)))
		s.pf(`<path class="f%d" d="%s"/>`, slot, bar(x0, x(r.Value), yy, thick))
		if r.Ref > 0 {
			s.pf(`<line class="ref" x1="%s" x2="%s" y1="%s" y2="%s"/>`, f(x(r.Ref)), f(x(r.Ref)), f(yy-4), f(yy+thick+4))
		}
		s.pf(`<text class="value" x="%s" y="%s" dy="0.32em">%s</text>`, f(math.Max(x(r.Value), x(r.Ref))+8), f(yy+thick/2), esc(Compact(r.Value)))
		s.put("</g>")
		if r.Link != "" {
			s.put("</a>")
		}
	}
	if b.RefLabel != "" {
		ly := float64(h - 10)
		s.pf(`<line class="ref" x1="%s" x2="%s" y1="%s" y2="%s"/><text class="tick" x="%s" y="%s" dy="0.32em">%s</text>`,
			f(x0), f(x0), f(ly-6), f(ly+6), f(x0+8), f(ly), esc(b.RefLabel))
	}
	return s.close()
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// Sparkline é a tendência pequena de uma linha de tabela: a linha na cor de fundo e o último
// ponto em destaque.
func Sparkline(label string, values []int64) template.HTML {
	const w, h, pad = 120, 28, 4
	n := len(values)
	if n < 2 {
		return ""
	}
	var top int64 = 1
	for _, v := range values {
		top = max(top, v)
	}
	x := func(i int) float64 { return pad + float64(i)*float64(w-2*pad)/float64(n-1) }
	y := func(v int64) float64 { return h - pad - float64(max(v, 0))/float64(top)*(h-2*pad) }
	var pts strings.Builder
	for i, v := range values {
		if i > 0 {
			pts.WriteByte(' ')
		}
		fmt.Fprintf(&pts, "%s,%s", f(x(i)), f(y(v)))
	}
	var s svg
	s.pf(`<svg class="spark" viewBox="0 0 %d %d" width="%d" height="%d" role="img" aria-label="%s" xmlns="http://www.w3.org/2000/svg">`, w, h, w, h, esc(label))
	s.pf(`<polyline class="lmuted" points="%s"/><circle class="f1" cx="%s" cy="%s" r="3"/>`, pts.String(), f(x(n-1)), f(y(values[n-1])))
	return s.close()
}

func (s *svg) put(t string) { _, _ = s.WriteString(t) }

func (s *svg) pf(format string, a ...any) { _, _ = fmt.Fprintf(&s.Builder, format, a...) }

// wide marca os gráficos largos (ocupam o cartão inteiro); no celular rolam mais.
func wide(w int) string {
	if w >= 1000 {
		return "wide"
	}
	return ""
}

func classes(extra []string) string {
	var b strings.Builder
	for _, c := range extra {
		if c != "" {
			b.WriteString(" " + c)
		}
	}
	return b.String()
}
