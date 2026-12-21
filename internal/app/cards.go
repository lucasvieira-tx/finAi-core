package app

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// SplitInstallments divide o total em n parcelas em centavos; a sobra vai na primeira
// (R$ 100 em 3x = 33,34 + 33,33 + 33,33), ADR 0010 §4.
func SplitInstallments(total int64, n int) []int64 {
	parts := make([]int64, n)
	base := total / int64(n)
	for i := range parts {
		parts[i] = base
	}
	parts[0] += total - base*int64(n)
	return parts
}

// addMonths soma meses mantendo o dia (limitado ao fim do mês: 31/01 + 1 = 28/02) e a hora,
// no fuso loc.
func addMonths(t time.Time, months int, loc *time.Location) time.Time {
	t = t.In(loc)
	first := time.Date(t.Year(), t.Month()+time.Month(months), 1, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), loc)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(t.Day(), last)-1)
}

func (l *Ledger) addInstallments(ctx context.Context, in AddInput, desc string, at time.Time, accountID int64, catID *int64, status string) (TxView, error) {
	group := uuid.New()
	total := int16(in.Installments) //nolint:gosec // ≤ MaxInstallments
	parts := SplitInstallments(in.AmountCents, in.Installments)
	rows := make([]sqlcgen.CreateInstallmentParams, len(parts))
	for i, cents := range parts {
		n := int16(i + 1) //nolint:gosec // ≤ MaxInstallments
		rows[i] = sqlcgen.CreateInstallmentParams{
			Kind: string(in.Kind), AmountCents: cents, Description: desc,
			OccurredAt: addMonths(at, i, l.loc).UTC(), AccountID: accountID, CategoryID: catID,
			Status: status, Source: string(in.Source),
			InstallmentGroupID: &group, InstallmentN: &n, InstallmentTotal: &total,
		}
	}
	txs, err := l.store.CreateInstallments(ctx, rows)
	if err != nil {
		return TxView{}, fmt.Errorf("app: criando parcelas: %w", err)
	}
	return l.Get(ctx, txs[0].ID)
}

// Bill é uma fatura de cartão: compras de Start (inclusive) até End (exclusive).
type Bill struct {
	Closing    time.Time // dia do fechamento (00:00 no fuso)
	Due        time.Time // dia do vencimento
	Start, End time.Time
	TotalCents int64 // despesas − estornos, inclusive parcelas já lançadas com data futura
}

// closingOn devolve o dia de fechamento do mês (y, m), limitado ao último dia do mês.
func closingOn(y int, m time.Month, day int, loc *time.Location) time.Time {
	first := time.Date(y, m, 1, 0, 0, 0, 0, loc)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(day, last)-1)
}

// billWindow devolve a fatura (sem total) que fecha no mês (y, m).
func (a Account) billWindow(y int, m time.Month, loc *time.Location) Bill {
	closing := closingOn(y, m, a.ClosingDay, loc)
	prev := closingOn(y, m-1, a.ClosingDay, loc)
	due := closingOn(y, m, a.DueDay, loc)
	if a.DueDay <= a.ClosingDay {
		due = closingOn(y, m+1, a.DueDay, loc)
	}
	return Bill{Closing: closing, Due: due, Start: prev.AddDate(0, 0, 1), End: closing.AddDate(0, 0, 1)}
}

// BillFor devolve a fatura (sem total) em que cai uma compra feita em t: a que fecha no
// primeiro dia de fechamento igual ou depois do dia da compra (ADR 0010 §2).
func (a Account) BillFor(t time.Time, loc *time.Location) Bill {
	t = t.In(loc)
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
	b := a.billWindow(t.Year(), t.Month(), loc)
	if day.After(b.Closing) {
		b = a.billWindow(t.Year(), t.Month()+1, loc)
	}
	return b
}

// CardBills é o resumo de faturas de um cartão.
type CardBills struct {
	Account Account
	Closed  Bill // a última que já fechou
	Open    Bill // a atual, ainda recebendo compras
	Next    Bill // a seguinte (parcelas futuras)
	// PayableCents é o que falta pagar do que já fechou: a dívida do cartão menos as compras da
	// fatura aberta. Pagamentos feitos (transferências para o cartão) já descontam.
	PayableCents int64
}

// Bills calcula as faturas de um cartão hoje.
func (l *Ledger) Bills(ctx context.Context, accountID int64) (CardBills, error) {
	a, err := l.Account(ctx, accountID)
	if err != nil {
		return CardBills{}, err
	}
	if !a.IsCard() {
		return CardBills{}, ErrNotCard
	}
	now := l.now()
	out := CardBills{Account: a, Open: a.BillFor(now, l.loc)}
	out.Closed = a.billWindow(out.Open.Closing.Year(), out.Open.Closing.Month()-1, l.loc)
	out.Next = a.billWindow(out.Open.Closing.Year(), out.Open.Closing.Month()+1, l.loc)
	for _, b := range []*Bill{&out.Closed, &out.Open, &out.Next} {
		if b.TotalCents, err = l.periodTotal(ctx, a.ID, b.Start, b.End); err != nil {
			return CardBills{}, err
		}
	}

	// dívida (saldo negativo, só o que já ocorreu) − compras da fatura aberta até agora
	bals, err := l.store.AccountBalances(ctx)
	if err != nil {
		return CardBills{}, fmt.Errorf("app: saldos: %w", err)
	}
	var debt int64
	for _, b := range bals {
		if b.ID == a.ID {
			debt = -b.BalanceCents
		}
	}
	soFar := now.Add(time.Second) // inclui uma compra feita agora (o banco guarda microssegundos)
	if soFar.After(out.Open.End) {
		soFar = out.Open.End
	}
	openSoFar, err := l.periodTotal(ctx, a.ID, out.Open.Start, soFar)
	if err != nil {
		return CardBills{}, err
	}
	out.PayableCents = max(0, debt-max(0, openSoFar))
	return out, nil
}

func (l *Ledger) periodTotal(ctx context.Context, accountID int64, from, to time.Time) (int64, error) {
	if !to.After(from) {
		return 0, nil
	}
	n, err := l.store.CardPeriodTotal(ctx, sqlcgen.CardPeriodTotalParams{AccountID: accountID, FromAt: from.UTC(), ToAt: to.UTC()})
	if err != nil {
		return 0, fmt.Errorf("app: total da fatura: %w", err)
	}
	return n, nil
}

// PayBill registra o pagamento de uma fatura: transferência de fromID para o cartão.
func (l *Ledger) PayBill(ctx context.Context, cardID, fromID, cents int64) (TxView, error) {
	card, err := l.Account(ctx, cardID)
	if err != nil {
		return TxView{}, err
	}
	if !card.IsCard() {
		return TxView{}, ErrNotCard
	}
	from, err := l.Account(ctx, fromID)
	if err != nil {
		return TxView{}, err
	}
	return l.transfer(ctx, cents, from, card, "Pagamento da fatura")
}
