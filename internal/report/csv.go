package report

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

// CSVHeader são as colunas do CSV (ADR 0013 §6).
var CSVHeader = []string{"id", "data", "tipo", "valor", "descricao", "categoria", "subcategoria", "conta",
	"conta_destino", "parcela", "origem", "comprovante"}

var kindNames = map[app.Kind]string{app.KindExpense: "despesa", app.KindIncome: "receita", app.KindTransfer: "transferencia"}

var sourceNames = map[app.Source]string{app.SourceCommand: "comando", app.SourceText: "texto", app.SourceAudio: "audio", app.SourcePhoto: "foto"}

// CSV gera a planilha no formato do Excel brasileiro: UTF-8 com BOM, separador ";", decimal
// com vírgula, datas dd/mm/aaaa hh:mm no fuso loc. O valor é sempre positivo (o sinal vem do
// tipo), como no banco.
func CSV(rows []app.TxView, loc *time.Location) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("\ufeff")
	w := csv.NewWriter(&buf)
	w.Comma = ';'
	w.UseCRLF = true
	if err := w.Write(CSVHeader); err != nil {
		return nil, fmt.Errorf("report: csv: %w", err)
	}
	for _, r := range rows {
		cat, sub := r.Category, ""
		if r.ParentCategory != "" {
			cat, sub = r.ParentCategory, r.Category
		}
		parcela := ""
		if r.Installment() {
			parcela = fmt.Sprintf("%d de %d", r.InstallmentN, r.InstallmentTotal) // "2/10" viraria data no Excel
		}
		comprovante := ""
		if r.HasAttachment {
			comprovante = "sim"
		}
		origem := sourceNames[r.Source]
		if origem == "" {
			origem = string(r.Source)
		}
		rec := []string{
			strconv.FormatInt(r.ID, 10), r.OccurredAt.In(loc).Format("02/01/2006 15:04"), kindNames[r.Kind],
			Decimal(r.AmountCents), r.Description, cat, sub, r.Account, r.ToAccount, parcela, origem, comprovante,
		}
		for i := range rec {
			rec[i] = SafeCell(rec[i])
		}
		if err := w.Write(rec); err != nil {
			return nil, fmt.Errorf("report: csv: %w", err)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("report: csv: %w", err)
	}
	return buf.Bytes(), nil
}

// Decimal escreve centavos como "1234,56" (sem separador de milhar).
func Decimal(cents int64) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	return fmt.Sprintf("%s%d,%02d", sign, cents/100, cents%100)
}

// SafeCell protege contra CSV injection: uma célula que começa com =, +, -, @, tab ou CR ganha
// um ' na frente, para a planilha não executar uma fórmula.
func SafeCell(s string) string {
	if s != "" {
		switch s[0] {
		case '=', '+', '-', '@', '\t', '\r':
			return "'" + s
		}
	}
	return s
}
