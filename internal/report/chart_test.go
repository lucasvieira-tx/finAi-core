package report

import (
	"bytes"
	"errors"
	imgpng "image/png"
	"os"
	"testing"
)

func checkPNG(t *testing.T, b []byte, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	img, err := imgpng.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("PNG inválido: %v", err)
	}
	if r := img.Bounds(); r.Dx() != 1200 || r.Dy() != 750 {
		t.Errorf("tamanho %v", r)
	}
	if len(b) > 200_000 {
		t.Errorf("PNG grande: %d bytes", len(b))
	}
}

func TestCategoryChart(t *testing.T) {
	var many []Slice
	for i, n := range []string{"Alimentação", "Transporte", "Moradia", "Saúde", "Lazer", "Educação", "Compras", "Assinaturas e serviços digitais", "Pets", "Outros"} {
		many = append(many, Slice{Label: n, Cents: int64(100000 - i*9000)})
	}
	b, err := CategoryChart("Despesas por categoria — dezembro", many)
	checkPNG(t, b, err)
	if dir := os.Getenv("REPORT_OUT"); dir != "" {
		_ = os.WriteFile(dir+"/categorias.png", b, 0o600)
	}
	b, err = CategoryChart("Uma", []Slice{{Label: "Mercado", Cents: 1}})
	checkPNG(t, b, err)
	if _, err := CategoryChart("vazio", nil); !errors.Is(err, ErrNoData) {
		t.Errorf("vazio: %v", err)
	}
	if _, err := CategoryChart("zeros", []Slice{{Label: "x"}}); !errors.Is(err, ErrNoData) {
		t.Errorf("zeros: %v", err)
	}
}

func TestMonthsChart(t *testing.T) {
	months := []Month{{"jul", 500000, 320000}, {"ago", 500000, 410000}, {"set", 0, 0}, {"out", 520000, 380000}, {"nov", 520000, 560000}, {"dez", 650000, 120050}}
	b, err := MonthsChart("Receitas × despesas", months)
	checkPNG(t, b, err)
	if dir := os.Getenv("REPORT_OUT"); dir != "" {
		_ = os.WriteFile(dir+"/meses.png", b, 0o600)
	}
	b, err = MonthsChart("Um mês", []Month{{"dez", 0, 1}})
	checkPNG(t, b, err)
	if _, err := MonthsChart("vazio", []Month{{"dez", 0, 0}}); !errors.Is(err, ErrNoData) {
		t.Errorf("vazio: %v", err)
	}
}

func TestShortBRL(t *testing.T) {
	for v, want := range map[float64]string{0: "R$ 0", 500: "R$ 500", 1500: "R$ 1,5 mil", 12000: "R$ 12 mil", 2_300_000: "R$ 2,3 mi"} {
		if got := shortBRL(v); got != want {
			t.Errorf("shortBRL(%v) = %q, quer %q", v, got, want)
		}
	}
}
