package chart

import (
	"strings"
	"testing"
)

func TestCompact(t *testing.T) {
	for cents, want := range map[int64]string{0: "R$ 0", 95000: "R$ 950", 120000: "R$ 1,2 mil", 1500000: "R$ 15 mil",
		130000000: "R$ 1,3 mi", -250000: "-R$ 2,5 mil", 100000: "R$ 1 mil"} {
		if got := Compact(cents); got != want {
			t.Errorf("Compact(%d) = %q, quero %q", cents, got, want)
		}
	}
}

func TestNice(t *testing.T) {
	for _, c := range []struct{ max, top, step int64 }{
		{0, 10000, 2500}, {9_99, 10_00, 2_50}, {812000, 1000000, 250000}, {1_234_56, 1_500_00, 50_00 * 10},
	} {
		top, step := nice(c.max)
		if top < c.max || top/step > 5 || (c.top != 0 && (top != c.top || step != c.step)) {
			t.Errorf("nice(%d) = %d/%d, quero %d/%d", c.max, top, step, c.top, c.step)
		}
	}
	lo, hi, step := niceRange(-30000, 90000)
	if lo > -30000 || hi < 90000 || lo%step != 0 || hi%step != 0 {
		t.Errorf("niceRange = %d %d %d", lo, hi, step)
	}
}

func TestColumns(t *testing.T) {
	c := Columns{
		Label: "Receitas & despesas", X: []string{"out", "nov"}, XLong: []string{"outubro de 2026", "novembro de 2026"},
		Series: []Series{{Name: "Receitas", Slot: 1, Values: []int64{100000, 120000}}, {Name: "Despesas", Slot: 2, Values: []int64{80000, 0}}},
		Links:  []string{"/painel?mes=2026-10&a=<b>", ""},
	}
	out := string(c.SVG())
	for _, want := range []string{
		`aria-label="Receitas &amp; despesas"`, `<title>outubro de 2026 — Receitas: R$ 1.000,00 · Despesas: R$ 800,00</title>`,
		`class="f1"`, `class="f2"`, `<a href="/painel?mes=2026-10&amp;a=&lt;b&gt;">`, `>nov</text>`, `>R$ 1,5 mil</text>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q em %s", want, out)
		}
	}
	if strings.Contains(out, "style") || strings.Count(out, "<a ") != 1 || strings.Count(out, `class="f2"`) != 1 {
		t.Errorf("SVG: %s", out)
	}
	c.Stacked = true
	if out := string(c.SVG()); strings.Count(out, "<path") != 3 {
		t.Errorf("pilha: %s", out)
	}
}

func TestLineAndBars(t *testing.T) {
	l := Line{Label: "Patrimônio", X: []string{"a", "b", "c"}, Values: []int64{-5000, 10000, 20000}, Slot: 1}
	out := string(l.SVG())
	for _, want := range []string{`class="l1"`, `class="a1"`, `<title>c — R$ 200,00</title>`, `>R$ 200</text>`, `>-R$ 100</text>`} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q em %s", want, out)
		}
	}
	if (Line{}).SVG() != "" {
		t.Error("linha vazia")
	}
	b := HBars{Label: "Categorias", Slot: 1, RefLabel: "média", Bars: []Bar{
		{Label: "Alimentação", Value: 124000, Ref: 90000, Link: "/x"}, {Label: "Uma categoria com nome bem comprido", Value: 1000},
	}}
	out = string(b.SVG())
	for _, want := range []string{`<title>Alimentação: R$ 1.240,00</title>`, `class="ref"`, `>Uma categoria com nom…</text>`, `>média</text>`, `href="/x"`} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q em %s", want, out)
		}
	}
	if s := string(Sparkline("tendência", []int64{1, 2, 3})); !strings.Contains(s, "polyline") || Sparkline("x", []int64{1}) != "" {
		t.Errorf("sparkline: %s", s)
	}
}
