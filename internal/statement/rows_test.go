package statement

import (
	"reflect"
	"testing"
)

// chars espalha s em caracteres que avançam com largura w (fontes com tabela de larguras).
func chars(s string, x, y, w float64) []glyph {
	var out []glyph
	for _, r := range s {
		out = append(out, glyph{S: string(r), X: x, Y: y, W: w, FontSize: 10})
		x += w
	}
	return out
}

func TestRowsWithWidths(t *testing.T) {
	var g []glyph
	// fora de ordem no arquivo: o valor vem antes da data, e a 2ª linha antes da 1ª
	g = append(g, chars("-45,90", 450, 700, 5)...)
	g = append(g, chars("06/11", 30, 685, 5)...)
	g = append(g, chars("05/11", 30, 700, 5)...)
	// descrição com um espaço "de verdade" no meio (gap de 3 pt, sem glifo de espaço)
	g = append(g, chars("IFOOD", 100, 700.5, 5)...)
	g = append(g, chars("RESTAURANTE", 128, 700.5, 5)...)
	g = append(g, chars("UBER", 100, 685, 5)...)
	g = append(g, chars("-23,10", 450, 685, 5)...)

	got := rows(g)
	want := []string{"05/11 IFOOD RESTAURANTE -45,90", "06/11 UBER -23,10"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

func TestRowsEmpty(t *testing.T) {
	if got := rows(nil); len(got) != 0 {
		t.Errorf("rows(nil) = %q", got)
	}
	if got := rows([]glyph{{S: " ", X: 1, Y: 1}}); len(got) != 0 {
		t.Errorf("rows(espaço) = %q", got)
	}
}

func FuzzRedact(f *testing.F) {
	for _, s := range []string{"05/11 PIX ENVIADO MARIA -45,90", "CPF 123.456.789-01", "Pix", "PIX ENVIADO", "Ag 1 cc 2", "ção"} {
		f.Add(s)
	}
	r := NewRedactor([]string{"João Lucas Vieira"})
	f.Fuzz(func(t *testing.T, s string) {
		out, c := r.Redact(s)
		if c.Total() == 0 && out != s {
			t.Errorf("mudou sem contar: %q → %q", s, out)
		}
	})
}

func FuzzRead(f *testing.F) {
	f.Add([]byte("%PDF-1.4\n%%EOF"))
	f.Add([]byte("%PDF-1.7\n1 0 obj << /Type /Pages /Kids [2 0 R] /Count 1 >> endobj trailer << /Root 1 0 R >>"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = Read(data, Options{}) // não pode entrar em pânico
	})
}
