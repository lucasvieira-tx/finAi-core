package telegram

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
	"github.com/lucasvieira-tx/finAi-core/internal/report"
)

// Document é um arquivo enviado ao chat (CSV, PDF).
type Document struct {
	Name    string // nome do arquivo
	Data    []byte
	Caption string // HTML
}

// ErrSendDocument: o envio do arquivo falhou (sem o texto da biblioteca).
var ErrSendDocument = errors.New("telegram: falha ao enviar arquivo")

// SendDocument envia um arquivo ao chat.
func (c *Ctx) SendDocument(ctx context.Context, doc Document) error {
	return c.client.SendDocument(ctx, c.ChatID, doc)
}

func (c botClient) SendDocument(ctx context.Context, chatID int64, doc Document) error {
	_, err := c.b.SendDocument(ctx, &bot.SendDocumentParams{
		ChatID:    chatID,
		Document:  &models.InputFileUpload{Filename: doc.Name, Data: bytes.NewReader(doc.Data)},
		Caption:   doc.Caption,
		ParseMode: models.ParseModeHTML,
	})
	if err != nil {
		return ErrSendDocument
	}
	return nil
}

const exportarUsage = "/exportar [período] [csv|pdf]"

// Exporter é o que o /exportar usa (implementado por *app.Ledger).
type Exporter interface {
	ParseFilter(ctx context.Context, kind app.Kind, args string) (app.Filter, error)
	ExportRows(ctx context.Context, f app.Filter, limit int) ([]app.TxView, bool, error)
	Sum(ctx context.Context, f app.Filter, p app.Period) (app.Totals, error)
	ByCategory(ctx context.Context, f app.Filter, p app.Period) ([]app.CategoryTotal, error)
	MonthlyTotals(ctx context.Context, p app.Period) ([]app.MonthTotals, error)
	Now() time.Time
	Location() *time.Location
}

type exportHandlers struct {
	d *Dispatcher
	e Exporter
}

// RegisterExport registra o /exportar (ADR 0013 §6).
func RegisterExport(d *Dispatcher, e Exporter) {
	h := &exportHandlers{d: d, e: e}
	d.HandleCommand(Command{
		Name: "exportar", Description: "Exporta os lançamentos em CSV ou PDF", Usage: exportarUsage,
		Handler: h.export,
	})
}

// splitFormat tira "csv" ou "pdf" do começo ou do fim dos argumentos (padrão: csv).
func splitFormat(args string) (format, rest string) {
	words := strings.Fields(args)
	for _, i := range []int{len(words) - 1, 0} {
		if i < 0 {
			break
		}
		if w := strings.ToLower(strings.TrimPrefix(words[i], ".")); w == "csv" || w == "pdf" {
			return w, strings.Join(append(append([]string{}, words[:i]...), words[i+1:]...), " ")
		}
	}
	return "csv", args
}

func (h *exportHandlers) export(ctx context.Context, c *Ctx) error {
	format, rest := splitFormat(c.Args)
	f, err := h.e.ParseFilter(ctx, "", rest)
	if err != nil {
		return queryError(err)
	}
	now, loc := h.e.Now(), h.e.Location()
	label := f.Period.Label(now, loc)
	limit := app.MaxExportRows
	if format == "pdf" {
		limit = app.MaxPDFRows
	}
	rows, more, err := h.e.ExportRows(ctx, f, limit)
	if err != nil {
		return err
	}
	switch {
	case len(rows) == 0:
		return Userf("Nenhum lançamento em %s para exportar.", html.EscapeString(label))
	case more && format == "pdf":
		return Userf("São mais de %s lançamentos: o PDF vai até esse limite. Use um período menor ou o CSV (<code>/exportar %s csv</code>).",
			thousands(app.MaxPDFRows), html.EscapeString(strings.TrimSpace(rest)))
	case more:
		return Userf("São mais de %s lançamentos. Use um período menor.", thousands(app.MaxExportRows))
	}
	_ = c.client.ChatAction(ctx, c.ChatID, "upload_document")

	var data []byte
	switch format {
	case "pdf":
		data, err = h.pdf(ctx, f, rows, now, loc)
	default:
		data, err = report.CSV(rows, loc)
	}
	if err != nil {
		return err
	}
	h.d.log.Info("exportação", "format", format, "days", f.Period.Days(), "rows", len(rows))

	caption := fmt.Sprintf("📤 <b>%s</b> · %d %s", html.EscapeString(label), len(rows), plural(int64(len(rows)), "lançamento", "lançamentos"))
	if fl := filterLine(f); fl != "" {
		caption += "\n" + fl
	}
	return c.SendDocument(ctx, Document{Name: exportName(f.Period, loc, format), Data: data, Caption: caption})
}

func (h *exportHandlers) pdf(ctx context.Context, f app.Filter, rows []app.TxView, now time.Time, loc *time.Location) ([]byte, error) {
	in := report.PDFInput{Title: "Extrato · " + f.Period.Label(now, loc), Generated: now, Loc: loc, Rows: rows}
	var parts []string
	if f.CategoryID != 0 {
		parts = append(parts, "Categoria: "+f.Category)
	}
	if f.AccountID != 0 {
		parts = append(parts, "Conta: "+f.Account)
	}
	if f.Text != "" {
		parts = append(parts, "Busca: “"+f.Text+"”")
	}
	in.Subtitle = strings.Join(parts, " · ")

	var err error
	inc, exp := f, f
	inc.Kind, exp.Kind = app.KindIncome, app.KindExpense
	if in.Income, err = h.e.Sum(ctx, inc, f.Period); err != nil {
		return nil, err
	}
	if in.Expense, err = h.e.Sum(ctx, exp, f.Period); err != nil {
		return nil, err
	}
	if in.Categories, err = h.e.ByCategory(ctx, exp, f.Period); err != nil {
		return nil, err
	}
	months, err := h.e.MonthlyTotals(ctx, f.Period)
	if err != nil {
		return nil, err
	}

	slices := make([]report.Slice, len(in.Categories))
	for i, ct := range in.Categories {
		slices[i] = report.Slice{Label: ct.Name, Cents: ct.Cents}
	}
	bars := make([]report.Month, len(months))
	for i, m := range months {
		mo := int(m.Month.In(loc).Month()) - 1
		bars[i] = report.Month{Label: monthAbbrev[mo*3 : mo*3+3], Income: m.Income, Expense: m.Expense}
	}
	for _, draw := range []func() ([]byte, error){
		func() ([]byte, error) { return report.CategoryChart("Despesas por categoria", slices) },
		func() ([]byte, error) { return report.MonthsChart("Receitas × despesas (todas as contas)", bars) },
	} {
		png, err := draw()
		switch {
		case errors.Is(err, report.ErrNoData):
		case err != nil:
			h.d.log.Warn("gráfico do pdf falhou", "err", err)
		default:
			in.Charts = append(in.Charts, png)
		}
	}
	return report.PDF(in)
}

// exportName: finai_2026-12-01_2026-12-21.csv (o último dia incluído).
func exportName(p app.Period, loc *time.Location, format string) string {
	return fmt.Sprintf("finai_%s_%s.%s", p.From.In(loc).Format("2006-01-02"), p.To.In(loc).AddDate(0, 0, -1).Format("2006-01-02"), format)
}

func thousands(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return s
}
