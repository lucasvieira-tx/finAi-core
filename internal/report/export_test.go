package report

import (
	"bytes"
	"encoding/csv"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

var sp, _ = time.LoadLocation("America/Sao_Paulo")

func sampleRows(n int) []app.TxView {
	at := time.Date(2026, 12, 5, 13, 30, 0, 0, time.UTC) // 10:30 em São Paulo
	rows := []app.TxView{
		{ID: 1, Kind: app.KindExpense, AmountCents: 123456, Description: "Mercado; \"Pão\" de Açúcar", Category: "Mercado", ParentCategory: "Alimentação", Account: "Carteira", Source: app.SourceCommand, OccurredAt: at},
		{ID: 2, Kind: app.KindIncome, AmountCents: 500000, Description: "=HYPERLINK(\"x\")", Category: "Salário", Account: "Inter", Source: app.SourceText, OccurredAt: at, HasAttachment: true},
		{ID: 3, Kind: app.KindTransfer, AmountCents: 5, Description: "-guardar", Account: "Carteira", ToAccount: "Inter", Source: app.SourceAudio, OccurredAt: at},
		{ID: 4, Kind: app.KindExpense, AmountCents: 10000, Description: "Livro", Category: "Educação", Account: "Nubank", Source: app.SourcePhoto, OccurredAt: at, InstallmentN: 2, InstallmentTotal: 10},
	}
	for i := len(rows); i < n; i++ {
		r := rows[i%4]
		r.ID = int64(i + 1)
		rows = append(rows, r)
	}
	return rows
}

func TestCSV(t *testing.T) {
	b, err := CSV(sampleRows(4), sp)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b, []byte("\ufeffid;data;tipo;valor;descricao;categoria;subcategoria;conta;conta_destino;parcela;origem;comprovante\r\n")) {
		t.Fatalf("cabeçalho: %q", b[:120])
	}
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(b, []byte("\ufeff"))))
	r.Comma = ';'
	recs, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"1", "05/12/2026 10:30", "despesa", "1234,56", "Mercado; \"Pão\" de Açúcar", "Alimentação", "Mercado", "Carteira", "", "", "comando", ""},
		{"2", "05/12/2026 10:30", "receita", "5000,00", "'=HYPERLINK(\"x\")", "Salário", "", "Inter", "", "", "texto", "sim"},
		{"3", "05/12/2026 10:30", "transferencia", "0,05", "'-guardar", "", "", "Carteira", "Inter", "", "audio", ""},
		{"4", "05/12/2026 10:30", "despesa", "100,00", "Livro", "Educação", "", "Nubank", "", "2 de 10", "foto", ""},
	}
	if len(recs) != 5 {
		t.Fatalf("linhas: %d", len(recs))
	}
	for i, w := range want {
		if strings.Join(recs[i+1], "|") != strings.Join(w, "|") {
			t.Errorf("linha %d:\n got %q\nwant %q", i+1, recs[i+1], w)
		}
	}
	for in, out := range map[string]string{"+1": "'+1", "@x": "'@x", "\tx": "'\tx", "ok": "ok", "": ""} {
		if SafeCell(in) != out {
			t.Errorf("SafeCell(%q)", in)
		}
	}
	if Decimal(-150) != "-1,50" || Decimal(100000000) != "1000000,00" {
		t.Error("Decimal")
	}
}

func TestPDF(t *testing.T) {
	chart, err := CategoryChart("Despesas", []Slice{{"Alimentação", 123456}, {"Educação", 10000}})
	if err != nil {
		t.Fatal(err)
	}
	in := PDFInput{
		Title: "Extrato · dezembro", Subtitle: "Categoria: Alimentação", Generated: time.Date(2026, 12, 21, 12, 0, 0, 0, sp), Loc: sp,
		Income: app.Totals{Cents: 500000, Count: 1}, Expense: app.Totals{Cents: 133456, Count: 2},
		Categories: []app.CategoryTotal{{Name: "Alimentação", Cents: 123456}, {Name: "Educação", Cents: 10000}},
		Charts:     [][]byte{chart, chart},
		Rows:       sampleRows(app.MaxPDFRows),
	}
	b, err := PDF(in)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b, []byte("%PDF-")) || !bytes.Contains(b, []byte("%%EOF")) {
		t.Fatal("não é PDF")
	}
	if dir := os.Getenv("REPORT_OUT"); dir != "" {
		_ = os.WriteFile(dir+"/extrato.pdf", b, 0o600)
	}
	// sem linhas nem gráficos também sai
	if _, err := PDF(PDFInput{Title: "vazio", Generated: in.Generated, Loc: sp}); err != nil {
		t.Fatal(err)
	}
}
