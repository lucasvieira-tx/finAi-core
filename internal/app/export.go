package app

import (
	"context"
	"fmt"

	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// Limites da exportação (ADR 0013 §6).
const (
	MaxPDFRows = 2000
	// MaxExportRows protege a memória no CSV. Com o período de até 2 anos, só um uso muito fora
	// do comum chega perto.
	MaxExportRows = 100_000
)

// ExportRows lista os lançamentos do filtro, do mais antigo ao mais novo, com a origem. Traz
// até limit linhas; more indica que havia mais.
func (l *Ledger) ExportRows(ctx context.Context, f Filter, limit int) (rows []TxView, more bool, err error) {
	s := sumParams(f, f.Period)
	res, err := l.store.ListExportRows(ctx, sqlcgen.ListExportRowsParams{
		PeriodFrom: s.PeriodFrom, PeriodTo: s.PeriodTo, Kind: s.Kind, CategoryID: s.CategoryID, AccountID: s.AccountID, Text: s.Text,
		Lim: int32(min(limit, MaxExportRows) + 1), //nolint:gosec // limitado acima
	})
	if err != nil {
		return nil, false, fmt.Errorf("app: exportando: %w", err)
	}
	if more = len(res) > limit; more {
		res = res[:limit]
	}
	rows = make([]TxView, len(res))
	for i, r := range res {
		rows[i] = view(r.ID, r.Kind, r.AmountCents, r.Description, r.OccurredAt, r.AccountName, r.TransferAccountName, r.CategoryName, r.ParentCategoryName)
		rows[i].Source, rows[i].HasAttachment = Source(r.Source), r.HasAttachment
		if r.InstallmentN != nil && r.InstallmentTotal != nil {
			rows[i].InstallmentN, rows[i].InstallmentTotal = int(*r.InstallmentN), int(*r.InstallmentTotal)
		}
	}
	return rows, more, nil
}

// MonthlyTotals são as receitas e despesas dos ReportMonths meses que terminam no mês de p.To
// (o último dia do período), para o gráfico do PDF.
func (l *Ledger) MonthlyTotals(ctx context.Context, p Period) ([]MonthTotals, error) {
	last := p.To.In(l.loc).AddDate(0, 0, -1)
	return l.monthTotals(ctx, MonthPeriod(last, l.now(), l.loc))
}
