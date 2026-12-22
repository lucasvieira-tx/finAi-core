package statement

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"codeberg.org/go-pdf/fpdf"
	"golang.org/x/image/font/gofont/goregular"
)

// Extratos falsos, gerados aqui: nenhum extrato real entra no repositório (ADR 0017).

type cell struct {
	w     float64
	text  string
	align string
}

// fakePDF monta um PDF com uma fonte TrueType (UTF-8) e uma linha por item de lines.
func fakePDF(t *testing.T, pages [][][]cell, protect func(*fpdf.Fpdf)) []byte {
	t.Helper()
	f := fpdf.New("P", "mm", "A4", "")
	if protect != nil {
		protect(f)
	}
	f.AddUTF8FontFromBytes("go", "", goregular.TTF)
	for _, lines := range pages {
		f.AddPage()
		f.SetFont("go", "", 9)
		for _, l := range lines {
			for i, c := range l {
				ln := 0
				if i == len(l)-1 {
					ln = 1
				}
				f.CellFormat(c.w, 5, c.text, "", ln, c.align, false, 0, "")
			}
			if len(l) == 0 {
				f.Ln(5)
			}
		}
	}
	var b bytes.Buffer
	if err := f.Output(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func row(cols ...string) []cell {
	widths := []float64{25, 110, 35}
	out := make([]cell, len(cols))
	for i, c := range cols {
		align := ""
		if i == len(cols)-1 && len(cols) > 1 {
			align = "R"
		}
		out[i] = cell{w: widths[min(i, len(widths)-1)], text: c, align: align}
	}
	return out
}

func header() [][]cell {
	return [][]cell{
		row("Banco Exemplo S.A."),
		row("JOÃO LUCAS VIEIRA"),
		row("CPF 123.456.789-01"),
		row("Rua das Flores, 123 - Centro - São Paulo/SP"),
		row("Agência 0001 Conta 12345678-9"),
		row("Extrato do período 01/11/2026 a 30/11/2026"),
		{},
	}
}

func footer() [][]cell {
	return [][]cell{
		{},
		row("SAC 0800 123 4567 · Ouvidoria 0800 765 4321"),
		row("Este extrato não substitui documentos oficiais."),
	}
}

// Layout de tabela: data em cada linha, valor com sinal na última coluna.
func tableStatement(t *testing.T) []byte {
	lines := header()
	lines = append(lines,
		row("Data", "Descrição", "Valor"),
		row("01/11", "SALDO ANTERIOR", "1.000,00"),
		row("03/11", "PIX ENVIADO MARIA DA SILVA", "-45,90"),
		row("05/11", "COMPRA CARTAO **** 1234 IFOOD *RESTAURANTE", "-89,90"),
		row("05/11", "PIX RECEBIDO JOAO LUCAS VIEIRA", "500,00"),
		row("10/11", "PAGAMENTO BOLETO ENERGIA 12.345.678/0001-90", "-180,35"),
		row("28/11", "SALARIO EMPRESA X LTDA", "5.000,00"),
		row("30/11", "SALDO FINAL", "6.184,85"),
	)
	lines = append(lines, footer()...)
	return fakePDF(t, [][][]cell{lines}, nil)
}

func TestReadTable(t *testing.T) {
	st, err := Read(tableStatement(t), Options{OwnerNames: []string{"João Lucas Vieira"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Extrato do período 01/11/2026 a 30/11/2026",
		"01/11 SALDO ANTERIOR 1.000,00",
		"03/11 PIX ENVIADO MARIA DA SILVA -45,90",
		"05/11 COMPRA CARTAO **** 1234 IFOOD *RESTAURANTE -89,90",
		"05/11 PIX RECEBIDO JOAO LUCAS VIEIRA 500,00",
		"10/11 PAGAMENTO BOLETO ENERGIA 12.345.678/0001-90 -180,35",
		"28/11 SALARIO EMPRESA X LTDA 5.000,00",
		"30/11 SALDO FINAL 6.184,85",
	}
	if got := texts(st.Lines); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("linhas:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	prompt := st.Prompt()
	wantPrompt := `L1: Extrato do período 01/11/2026 a 30/11/2026
L2: 01/11 SALDO ANTERIOR 1.000,00
L3: 03/11 PIX ENVIADO [pessoa] -45,90
L4: 05/11 COMPRA CARTAO [cartão] IFOOD *RESTAURANTE -89,90
L5: 05/11 PIX RECEBIDO [você] 500,00
L6: 10/11 PAGAMENTO BOLETO ENERGIA [cnpj] -180,35
L7: 28/11 SALARIO EMPRESA X LTDA 5.000,00
L8: 30/11 SALDO FINAL 6.184,85
`
	if prompt != wantPrompt {
		t.Fatalf("prompt:\n%s\nwant:\n%s", prompt, wantPrompt)
	}
	// o que nunca pode sair do bot
	for _, secret := range []string{"JOÃO", "VIEIRA", "123.456.789-01", "12345678-9", "0001", "Flores", "0800", "MARIA", "1234 "} {
		if strings.Contains(prompt, secret) {
			t.Errorf("o prompt contém %q", secret)
		}
	}
	if got, want := st.Masked.Describe(), "seu nome (1×), CNPJ (1×), nomes em Pix/TED (1×), cartão (1×)"; got != want {
		t.Errorf("Describe = %q, want %q", got, want)
	}
	if st.Dropped != 8 {
		t.Errorf("Dropped = %d, want 8 (cabeçalho e rodapé)", st.Dropped)
	}
	if l, ok := st.Line(3); !ok || l.Text != "03/11 PIX ENVIADO MARIA DA SILVA -45,90" || l.Page != 1 {
		t.Errorf("Line(3) = %+v, %v", l, ok)
	}
	if _, ok := st.Line(9); ok {
		t.Error("Line(9) existe")
	}
}

// Layout agrupado por dia (data numa linha, lançamentos embaixo) e em duas páginas.
func TestReadGroupedTwoPages(t *testing.T) {
	p1 := header()
	p1 = append(p1,
		row("05 NOV 2026"),
		row("", "Transferência enviada pelo Pix Ana Souza", "- R$ 30,00"),
		row("", "Compra no débito Supermercado Bom Preço", "- R$ 212,47"),
	)
	p2 := [][]cell{
		row("06 NOV 2026"),
		row("", "Transferência recebida pelo Pix Carlos Lima", "R$ 75,00"),
		row("", "Pagamento de fatura", "- R$ 1.530,22"),
	}
	p2 = append(p2, footer()...)
	st, err := Read(fakePDF(t, [][][]cell{p1, p2}, nil), Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := `L1: Extrato do período 01/11/2026 a 30/11/2026
L2: 05 NOV 2026
L3: Transferência enviada pelo Pix [pessoa] - R$ 30,00
L4: Compra no débito Supermercado Bom Preço - R$ 212,47
L5: 06 NOV 2026
L6: Transferência recebida pelo Pix [pessoa] R$ 75,00
L7: Pagamento de fatura - R$ 1.530,22
`
	if got := st.Prompt(); got != want {
		t.Fatalf("prompt:\n%s\nwant:\n%s", got, want)
	}
	if st.Pages != 2 || st.Lines[5].Page != 2 {
		t.Errorf("páginas: %d, linha 6 na página %d", st.Pages, st.Lines[5].Page)
	}
}

func TestReadErrors(t *testing.T) {
	onlyHeader := fakePDF(t, [][][]cell{{row("JOÃO LUCAS VIEIRA"), row("CPF 123.456.789-01"), row("Nenhum lançamento neste mês.")}}, nil)
	f := fpdf.New("P", "mm", "A4", "")
	f.AddPage()
	f.Rect(10, 10, 100, 100, "F") // "escaneado": sem texto
	var scanned bytes.Buffer
	if err := f.Output(&scanned); err != nil {
		t.Fatal(err)
	}
	withPassword := fakePDF(t, [][][]cell{{row("01/11", "X", "1,00")}}, func(f *fpdf.Fpdf) {
		f.SetProtection(fpdf.CnProtectPrint, "12345678901", "dono")
	})
	many := make([][][]cell, 3)
	for i := range many {
		many[i] = [][]cell{row("01/11", "COMPRA", "1,00")}
	}

	cases := []struct {
		name string
		data []byte
		opt  Options
		want error
	}{
		{"não é PDF", []byte("oi, isto é um texto"), Options{}, ErrNotPDF},
		{"vazio", nil, Options{}, ErrNotPDF},
		{"PDF quebrado", []byte("%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\ntrailer << /Root 1 0 R >>\n%%EOF"), Options{}, ErrUnreadable},
		{"sem texto", scanned.Bytes(), Options{}, ErrNoText},
		{"com senha", withPassword, Options{}, ErrEncrypted},
		{"sem movimento", onlyHeader, Options{}, ErrNoMovements},
		{"páginas demais", fakePDF(t, many, nil), Options{MaxPages: 2}, ErrTooManyPages},
		{"linhas demais", tableStatement(t), Options{MaxLines: 3}, ErrTooManyLines},
	}
	for _, tc := range cases {
		if _, err := Read(tc.data, tc.opt); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.want)
		}
	}
}

// Só a senha do dono (abrir não pede senha), como muitos bancos fazem: lê normalmente.
func TestReadOwnerPasswordOnly(t *testing.T) {
	data := fakePDF(t, [][][]cell{{row("01/11", "COMPRA PADARIA", "-12,00"), row("02/11", "UBER *TRIP", "-23,10")}}, func(f *fpdf.Fpdf) {
		f.SetProtection(fpdf.CnProtectPrint, "", "dono")
	})
	st, err := Read(data, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := st.Prompt(), "L1: 01/11 COMPRA PADARIA -12,00\nL2: 02/11 UBER *TRIP -23,10\n"; got != want {
		t.Errorf("prompt = %q, want %q", got, want)
	}
}

func texts(lines []Line) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l.Text
	}
	return out
}
