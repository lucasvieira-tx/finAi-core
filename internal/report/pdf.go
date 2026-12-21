package report

import (
	"bytes"
	"fmt"
	"strconv"
	"time"

	"codeberg.org/go-pdf/fpdf"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
	"github.com/lucasvieira-tx/finAi-core/internal/domain/money"
)

// PDFInput é o conteúdo do PDF do /exportar: tudo já calculado.
type PDFInput struct {
	Title      string // "Extrato · dezembro"
	Subtitle   string // filtros (texto simples) ou ""
	Generated  time.Time
	Loc        *time.Location
	Income     app.Totals
	Expense    app.Totals
	Categories []app.CategoryTotal // despesas, maior primeiro
	Charts     [][]byte            // PNG
	Rows       []app.TxView        // do mais antigo ao mais novo; até app.MaxPDFRows
}

// Layout do PDF (A4 em mm).
const (
	pdfMargin   = 12.0
	pdfWidth    = 210 - 2*pdfMargin
	pdfRowH     = 6.0
	pdfChartW   = 170.0
	pdfMaxCats  = 8
	pdfFont     = "go"
	pdfFontSize = 9.0
)

var pdfCols = []struct {
	title string
	width float64
	align string
}{{"Data", 24, "L"}, {"Descrição", 62, "L"}, {"Categoria", 42, "L"}, {"Conta", 28, "L"}, {"Valor", 30, "R"}}

// PDF gera o relatório em PDF: cabeçalho, resumo, gráficos e a tabela de lançamentos.
func PDF(in PDFInput) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(pdfMargin, pdfMargin, pdfMargin)
	pdf.SetAutoPageBreak(true, pdfMargin+6)
	pdf.AddUTF8FontFromBytes(pdfFont, "", goregular.TTF)
	pdf.AddUTF8FontFromBytes(pdfFont, "B", gobold.TTF)
	pdf.SetTitle(in.Title, true)
	pdf.SetCreator("finAi-core", true)
	pdf.SetCreationDate(in.Generated)
	pdf.SetModificationDate(in.Generated)
	pdf.AliasNbPages("{nb}")
	pdf.SetFooterFunc(func() {
		pdf.SetY(-pdfMargin - 2)
		pdf.SetFont(pdfFont, "", 8)
		pdf.SetTextColor(120, 120, 120)
		pdf.CellFormat(0, 5, fmt.Sprintf("finAi-core · página %d de {nb}", pdf.PageNo()), "", 0, "C", false, 0, "")
	})
	pdf.AddPage()

	// cabeçalho
	pdf.SetTextColor(20, 20, 20)
	pdf.SetFont(pdfFont, "B", 16)
	pdf.CellFormat(0, 9, in.Title, "", 1, "L", false, 0, "")
	pdf.SetFont(pdfFont, "", 9)
	pdf.SetTextColor(90, 90, 90)
	if in.Subtitle != "" {
		pdf.CellFormat(0, 5, in.Subtitle, "", 1, "L", false, 0, "")
	}
	pdf.CellFormat(0, 5, "Gerado em "+in.Generated.In(in.Loc).Format("02/01/2006 15:04"), "", 1, "L", false, 0, "")
	pdf.Ln(3)

	// resumo
	pdf.SetTextColor(20, 20, 20)
	pdf.SetFont(pdfFont, "B", 11)
	pdf.CellFormat(0, 7, "Resumo", "", 1, "L", false, 0, "")
	pdf.SetFont(pdfFont, "", 10)
	line := func(label, value string) {
		pdf.CellFormat(40, 6, label, "", 0, "L", false, 0, "")
		pdf.CellFormat(0, 6, value, "", 1, "L", false, 0, "")
	}
	line("Receitas", fmt.Sprintf("%s (%d)", money.Format(in.Income.Cents), in.Income.Count))
	line("Despesas", fmt.Sprintf("%s (%d)", money.Format(in.Expense.Cents), in.Expense.Count))
	line("Saldo", money.Format(in.Income.Cents-in.Expense.Cents))
	line("Lançamentos", strconv.Itoa(len(in.Rows)))
	if len(in.Categories) > 0 {
		pdf.Ln(2)
		pdf.SetFont(pdfFont, "B", 11)
		pdf.CellFormat(0, 7, "Despesas por categoria", "", 1, "L", false, 0, "")
		pdf.SetFont(pdfFont, "", 10)
		for i, c := range in.Categories {
			if i == pdfMaxCats {
				var rest int64
				for _, o := range in.Categories[i:] {
					rest += o.Cents
				}
				line(fmt.Sprintf("+ %d outras", len(in.Categories)-i), money.Format(rest))
				break
			}
			line(fit(pdf, c.Name, 38), fmt.Sprintf("%s · %d%%", money.Format(c.Cents), pct(c.Cents, in.Expense.Cents)))
		}
	}

	// gráficos
	for i, png := range in.Charts {
		name := "chart" + strconv.Itoa(i)
		info := pdf.RegisterImageOptionsReader(name, fpdf.ImageOptions{ImageType: "PNG"}, bytes.NewReader(png))
		if info == nil || pdf.Err() {
			return nil, fmt.Errorf("report: imagem do pdf: %w", pdf.Error())
		}
		h := pdfChartW * info.Height() / info.Width()
		_, pageH := pdf.GetPageSize()
		if pdf.GetY()+h+4 > pageH-pdfMargin-6 {
			pdf.AddPage()
		}
		pdf.Ln(4)
		pdf.ImageOptions(name, pdfMargin+(pdfWidth-pdfChartW)/2, pdf.GetY(), pdfChartW, h, false, fpdf.ImageOptions{ImageType: "PNG"}, 0, "")
		pdf.SetY(pdf.GetY() + h)
	}

	// tabela
	if len(in.Rows) > 0 {
		pdf.AddPage()
		header := func() {
			pdf.SetFont(pdfFont, "B", pdfFontSize)
			pdf.SetFillColor(235, 238, 243)
			for _, c := range pdfCols {
				pdf.CellFormat(c.width, pdfRowH+1, c.title, "B", 0, c.align, true, 0, "")
			}
			pdf.Ln(-1)
			pdf.SetFont(pdfFont, "", pdfFontSize)
		}
		header()
		_, pageH := pdf.GetPageSize()
		for i, r := range in.Rows {
			if pdf.GetY()+pdfRowH > pageH-pdfMargin-6 {
				pdf.AddPage()
				header()
			}
			fill := i%2 == 1
			pdf.SetFillColor(248, 248, 248)
			cells := rowCells(r, in.Loc)
			for j, c := range pdfCols {
				pdf.CellFormat(c.width, pdfRowH, fit(pdf, cells[j], c.width-2), "", 0, c.align, fill, 0, "")
			}
			pdf.Ln(-1)
		}
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("report: pdf: %w", err)
	}
	return buf.Bytes(), nil
}

// rowCells: data, descrição, categoria (ou "→ destino"), conta, valor com sinal.
func rowCells(r app.TxView, loc *time.Location) [5]string {
	desc := r.Description
	if r.Installment() {
		desc = fmt.Sprintf("%s (%d/%d)", desc, r.InstallmentN, r.InstallmentTotal)
	}
	cat := r.Category
	if r.ParentCategory != "" {
		cat = r.ParentCategory + " › " + r.Category
	}
	value := money.Format(r.AmountCents)
	switch r.Kind {
	case app.KindExpense:
		value = "-" + value
	case app.KindIncome:
		value = "+" + value
	case app.KindTransfer:
		cat = "→ " + r.ToAccount
	}
	return [5]string{r.OccurredAt.In(loc).Format("02/01/06 15:04"), desc, cat, r.Account, value}
}

// fit corta s com "…" para caber em w mm na fonte atual.
func fit(pdf *fpdf.Fpdf, s string, w float64) string {
	if pdf.GetStringWidth(s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && pdf.GetStringWidth(string(r)+"…") > w {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

func pct(part, total int64) int64 {
	if total == 0 {
		return 0
	}
	return (part*200 + total) / (2 * total)
}
