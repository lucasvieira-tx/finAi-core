package telegram

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestExportCommand(t *testing.T) {
	b := newLedgerBot(t)
	mustContain(t, one(t, b.send(t, "/exportar")).Reply.Text, "Nenhum lançamento em")

	for _, cmd := range []string{"/gasto 45,90 =cmd|calc #delivery", "/gasto 100 mercado #mercado", "/receita 5000 salário #salario"} {
		one(t, b.send(t, cmd))
	}
	loc, _ := time.LoadLocation("America/Sao_Paulo")
	today := time.Now().In(loc)
	first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, loc)

	doc := one(t, b.send(t, "/exportar")).Doc
	if doc.Name != "finai_"+first.Format("2006-01-02")+"_"+today.Format("2006-01-02")+".csv" {
		t.Errorf("nome: %q", doc.Name)
	}
	mustContain(t, doc.Caption, "📤 <b>", "3 lançamentos")
	csv := string(doc.Data)
	if !strings.HasPrefix(csv, "\ufeffid;data;tipo;valor;") || !strings.Contains(csv, ";despesa;45,90;'=cmd|calc;Alimentação;Delivery;") ||
		!strings.Contains(csv, ";receita;5000,00;salário;") {
		t.Errorf("csv: %q", csv)
	}

	// filtros e formato no começo ou no fim
	doc = one(t, b.send(t, "/exportar PDF mês #alimentacao")).Doc
	if !strings.HasSuffix(doc.Name, ".pdf") || !bytes.HasPrefix(doc.Data, []byte("%PDF-")) {
		t.Errorf("pdf: %q %q", doc.Name, doc.Data[:8])
	}
	mustContain(t, doc.Caption, "2 lançamentos", "🏷️ Alimentação")

	mustContain(t, one(t, b.send(t, "/exportar 01/01/2020 a 01/01/2026")).Reply.Text, "Período longo demais")
}

func TestSplitFormat(t *testing.T) {
	for in, want := range map[string][2]string{
		"":                 {"csv", ""},
		"pdf":              {"pdf", ""},
		"mês passado pdf":  {"pdf", "mês passado"},
		"CSV 30d":          {"csv", "30d"},
		"novembro":         {"csv", "novembro"},
		"pdf novembro csv": {"csv", "pdf novembro"},
	} {
		f, rest := splitFormat(in)
		if f != want[0] || rest != want[1] {
			t.Errorf("splitFormat(%q) = %q, %q", in, f, rest)
		}
	}
	if thousands(2000) != "2.000" || thousands(100000) != "100.000" || thousands(5) != "5" {
		t.Error("thousands")
	}
}
