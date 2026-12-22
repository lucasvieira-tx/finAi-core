package statement

import (
	"math"
	"sort"
	"strings"
)

// glyph é um pedaço de texto com a origem na página (pontos; Y cresce para cima). A biblioteca
// entrega um por caractere. W costuma vir 0 (fontes sem tabela de larguras): nesse caso todos os
// caracteres de um mesmo comando de texto têm a mesma origem.
type glyph struct {
	S        string
	X, Y, W  float64
	FontSize float64
}

// run é um trecho contínuo de texto (um comando de texto do PDF, ou caracteres que avançam juntos).
type run struct {
	x, y, fs float64
	text     strings.Builder
}

// rows monta as linhas da página: junta os caracteres em trechos, agrupa os trechos pela altura
// (com tolerância de meia fonte) e ordena da esquerda para a direita. As linhas saem de cima para
// baixo, com um espaço entre trechos e espaços repetidos colapsados.
func rows(glyphs []glyph) []string {
	var runs []*run
	var cur *run
	var prev glyph
	for _, g := range glyphs {
		if g.S == "" {
			continue
		}
		fs := g.FontSize
		if fs <= 0 {
			fs = 10
		}
		switch {
		case cur == nil || math.Abs(g.Y-prev.Y) > fs*0.3:
			cur = nil
		case g.X == prev.X && prev.W == 0:
			// mesmo comando de texto, sem larguras: continua o trecho
		case prev.W > 0 && math.Abs(g.X-(prev.X+prev.W)) <= fs*0.2:
			// caractere seguinte, encostado
		case prev.W > 0 && g.X > prev.X+prev.W && g.X-(prev.X+prev.W) <= fs*1.5:
			cur.text.WriteByte(' ') // espaço pequeno dentro do mesmo trecho
		default:
			cur = nil
		}
		if cur == nil {
			cur = &run{x: g.X, y: g.Y, fs: fs}
			runs = append(runs, cur)
		}
		cur.text.WriteString(g.S)
		prev = g
	}

	// agrupa por altura: ordena de cima para baixo e junta os que ficam a menos de meia fonte
	sort.SliceStable(runs, func(i, j int) bool { return runs[i].y > runs[j].y })
	var lines [][]*run
	for _, r := range runs {
		if n := len(lines); n > 0 {
			first := lines[n-1][0]
			if math.Abs(first.y-r.y) <= math.Max(first.fs, r.fs)*0.5 {
				lines[n-1] = append(lines[n-1], r)
				continue
			}
		}
		lines = append(lines, []*run{r})
	}

	out := make([]string, 0, len(lines))
	for _, l := range lines {
		sort.SliceStable(l, func(i, j int) bool { return l[i].x < l[j].x })
		parts := make([]string, 0, len(l))
		for _, r := range l {
			parts = append(parts, r.text.String())
		}
		if s := strings.Join(strings.Fields(strings.Join(parts, " ")), " "); s != "" {
			out = append(out, s)
		}
	}
	return out
}
