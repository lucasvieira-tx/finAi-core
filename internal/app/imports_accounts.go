package app

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/lucasvieira-tx/finAi-core/internal/domain/money"
	"github.com/lucasvieira-tx/finAi-core/internal/statement"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// Várias contas na importação (ADR 0017 §7 e §8): transferências entre as suas contas, o saldo
// final do extrato e as parcelas da fatura do cartão.

// transferWindow é a distância máxima entre os dois lados de uma transferência.
const transferWindow = 48 * time.Hour

// Erros das transferências e do saldo.
var (
	ErrTransferGone   = errors.New("essa linha não é mais uma transferência possível")
	ErrNoClosing      = errors.New("o extrato não tem saldo final")
	ErrBalanceMatches = errors.New("o saldo já bate com o extrato")
)

// importAccountsStore são as operações de banco das transferências e do saldo (parte de ImportStore).
type importAccountsStore interface {
	ImportTransferCandidates(ctx context.Context, importID *int64) ([]sqlcgen.ImportTransferCandidatesRow, error)
	ImportTransferCounterparts(ctx context.Context, importID *int64) ([]sqlcgen.ImportTransferCounterpartsRow, error)
	ImportTransfers(ctx context.Context, importID *int64) ([]sqlcgen.ImportTransfersRow, error)
	MakeImportTransfer(ctx context.Context, arg sqlcgen.MakeImportTransferParams) (int64, error)
	RevertImportTransfer(ctx context.Context, arg sqlcgen.RevertImportTransferParams) (int64, error)
	FindExistingTransfers(ctx context.Context, arg sqlcgen.FindExistingTransfersParams) ([]sqlcgen.FindExistingTransfersRow, error)
	AccountBalanceAt(ctx context.Context, arg sqlcgen.AccountBalanceAtParams) (sqlcgen.AccountBalanceAtRow, error)
}

// ---- saldo final ----

type closingBalance struct {
	cents int64
	day   time.Time // zero se a IA não soube
}

var reBalanceLine = regexp.MustCompile(`(?i)saldo`)

// closingFrom confere o saldo final que a IA achou: a linha existe, fala de saldo e tem o valor
// escrito. O sinal vem da IA ("-") ou de um "-"/"D" junto do valor na linha.
func (im *Importer) closingFrom(d ImportDraft, ex importExtraction) (closingBalance, bool) {
	raw := strings.TrimSpace(ex.ClosingBalance)
	if raw == "" || ex.ClosingBalanceLine <= 0 {
		return closingBalance{}, false
	}
	l, ok := d.Statement.Line(ex.ClosingBalanceLine)
	if !ok || !reBalanceLine.MatchString(l.Text) {
		return closingBalance{}, false
	}
	negative := strings.HasPrefix(raw, "-") || strings.HasPrefix(raw, "−")
	mag := strings.TrimSpace(strings.TrimLeft(raw, "+-−– "))
	mag = strings.TrimSpace(strings.TrimPrefix(mag, "R$"))
	cents, err := money.Parse(mag)
	if err != nil || cents < 0 {
		return closingBalance{}, false
	}
	if cents == 0 {
		if !strings.Contains(l.Text, "0,00") {
			return closingBalance{}, false
		}
	} else if _, ok := amountInLine(mag, l.Text); !ok {
		return closingBalance{}, false
	}
	if negative {
		cents = -cents
	}
	c := closingBalance{cents: cents}
	if day, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(ex.ClosingBalanceDate), im.loc); err == nil &&
		!day.After(dayStart(im.ledger.now(), im.loc)) {
		c.day = day
	}
	return c, true
}

// BalanceCheck compara o saldo final do extrato com o do bot no mesmo dia.
type BalanceCheck struct {
	AccountID   int64
	AccountName string
	On          time.Time // dia do saldo do extrato
	Statement   int64     // saldo impresso
	Bot         int64     // saldo no bot ao fim desse dia
	Initial     int64     // saldo inicial atual da conta
}

// Diff é quanto o saldo inicial precisa mudar para os dois baterem.
func (b BalanceCheck) Diff() int64 { return b.Statement - b.Bot }

// BalanceCheck devolve a conferência do saldo de uma importação confirmada (ok = false se o
// extrato não tem saldo final, ou é de cartão).
func (im *Importer) BalanceCheck(ctx context.Context, id int64) (BalanceCheck, bool, error) {
	imp, err := im.store.GetImport(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return BalanceCheck{}, false, ErrImportNotFound
	}
	if err != nil {
		return BalanceCheck{}, false, fmt.Errorf("app: lendo importação: %w", err)
	}
	if imp.Status != "confirmed" || imp.ClosingBalanceCents == nil || !imp.ClosingBalanceOn.Valid {
		return BalanceCheck{}, false, nil
	}
	on := localDate(imp.ClosingBalanceOn, im.loc)
	bal, err := im.store.AccountBalanceAt(ctx, sqlcgen.AccountBalanceAtParams{ID: imp.AccountID, Until: on.AddDate(0, 0, 1).UTC()})
	if errors.Is(err, pgx.ErrNoRows) {
		return BalanceCheck{}, false, ErrNotFound
	}
	if err != nil {
		return BalanceCheck{}, false, fmt.Errorf("app: saldo da conta: %w", err)
	}
	return BalanceCheck{AccountID: imp.AccountID, AccountName: imp.AccountName, On: on, Statement: *imp.ClosingBalanceCents,
		Bot: bal.BalanceCents, Initial: bal.InitialBalanceCents}, true, nil
}

// AdjustBalance muda o saldo inicial da conta para o saldo do bot bater com o do extrato.
func (im *Importer) AdjustBalance(ctx context.Context, id int64) (BalanceCheck, error) {
	b, ok, err := im.BalanceCheck(ctx, id)
	if err != nil {
		return BalanceCheck{}, err
	}
	if !ok {
		return BalanceCheck{}, ErrNoClosing
	}
	if b.Diff() == 0 {
		return b, ErrBalanceMatches
	}
	if _, err := im.ledger.SetInitialBalance(ctx, b.AccountID, b.Initial+b.Diff()); err != nil {
		return BalanceCheck{}, err
	}
	b.Initial += b.Diff()
	b.Bot = b.Statement
	return b, nil
}

// ---- parcelas da fatura ----

var reParcel = regexp.MustCompile(`^0?(\d{1,2})\s*(?:/|de)\s*0?(\d{1,2})$`)

// parcelIn: o número da parcela que a IA leu, se "n/total" está escrito na linha.
func parcelIn(installment, text string) int {
	m := reParcel.FindStringSubmatch(strings.ToLower(strings.TrimSpace(installment)))
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	total, _ := strconv.Atoi(m[2])
	if n < 1 || total < 2 || n > total {
		return 0
	}
	written := regexp.MustCompile(fmt.Sprintf(`(?i)(^|[^\d])0?%d\s*(/|de)\s*0?%d([^\d]|$)`, n, total))
	if !written.MatchString(text) {
		return 0
	}
	return n
}

// shiftParcels: numa fatura, a data impressa numa parcela (da 2ª em diante) costuma ser a da compra
// original; ela vai para o começo da fatura (ADR 0017 §8). A fatura é a do dia mais recente das
// compras que não são parcela (ou de todas, se só houver parcelas).
func shiftParcels(rows []importRow, acc Account, loc *time.Location) {
	var last time.Time
	for _, r := range rows {
		if r.parcel <= 1 && r.day.After(last) {
			last = r.day
		}
	}
	if last.IsZero() {
		for _, r := range rows {
			if r.day.After(last) {
				last = r.day
			}
		}
	}
	if last.IsZero() || acc.ClosingDay == 0 {
		return
	}
	start := dayStart(acc.BillFor(last, loc).Start, loc)
	for i := range rows {
		if rows[i].parcel >= 2 && rows[i].day.Before(start) {
			rows[i].day = start
		}
	}
}

// ---- transferências ----

// knownTransfer: a linha é o mesmo dinheiro de uma transferência que já está no bot (feita com
// /transferir, /pagar ou de outra importação), saindo ou chegando nesta conta.
func (im *Importer) knownTransfer(ctx context.Context, accountID int64, r importRow, used map[int64]bool) (bool, error) {
	ts, err := im.store.FindExistingTransfers(ctx, sqlcgen.FindExistingTransfersParams{
		AmountCents: r.cents, AccountID: accountID, Outgoing: r.kind == KindExpense,
		DayStart: r.day.Add(-transferWindow).UTC(), DayEnd: r.day.AddDate(0, 0, 1).Add(transferWindow).UTC(),
	})
	if err != nil {
		return false, fmt.Errorf("app: procurando transferência: %w", err)
	}
	for _, t := range ts {
		if !used[-t.ID] { // negativo: não mistura com os ids de despesas e receitas
			used[-t.ID] = true
			return true, nil
		}
	}
	return false, nil
}

// TransferSuggestion é uma linha da importação que parece transferência entre as suas contas.
type TransferSuggestion struct {
	TxID        int64
	Kind        Kind // expense: saiu desta conta; income: entrou
	AmountCents int64
	Day         time.Time
	Description string
	AccountID   int64  // a outra conta sugerida (0: escolher)
	AccountName string // idem
	Match       *TxMatch
	Reason      string // "seu nome", "mesma titularidade", "pagamento de fatura", "mesmo valor em @x"
}

// TxMatch é o outro lado que já estava no bot: ele é reaproveitado (sai ao confirmar).
type TxMatch struct {
	ID          int64
	Description string
	Day         time.Time
}

// ImportTransfer é uma linha que já virou transferência na importação.
type ImportTransfer struct {
	TxID        int64
	AmountCents int64
	Day         time.Time
	Description string
	From, To    string
	Merged      bool // reaproveitou um lançamento que já estava no bot
}

var (
	reOwnTransfer = regexp.MustCompile(`(?i)mesma titularidade|entre contas|conta pr[oó]pria|transf\w* (para|p/) (mim|voc[eê])`)
	reBillPayment = regexp.MustCompile(`(?i)fatura|pag(amen)?to?\.? (do |de )?cart[aã]o|pgto cart`)
)

// Transfers devolve as sugestões de transferência e as que já foram aceitas na importação pendente.
func (im *Importer) Transfers(ctx context.Context, id int64) ([]TransferSuggestion, []ImportTransfer, error) {
	imp, err := im.store.GetImport(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrImportNotFound
	}
	if err != nil {
		return nil, nil, fmt.Errorf("app: lendo importação: %w", err)
	}
	accepted, err := im.acceptedTransfers(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if imp.Status != "pending" {
		return nil, accepted, nil
	}
	sugs, err := im.suggestTransfers(ctx, id, imp.AccountID)
	return sugs, accepted, err
}

func (im *Importer) acceptedTransfers(ctx context.Context, id int64) ([]ImportTransfer, error) {
	rows, err := im.store.ImportTransfers(ctx, &id)
	if err != nil {
		return nil, fmt.Errorf("app: transferências da importação: %w", err)
	}
	out := make([]ImportTransfer, len(rows))
	for i, r := range rows {
		out[i] = ImportTransfer{TxID: r.ID, AmountCents: r.AmountCents, Day: dayStart(r.OccurredAt, im.loc),
			Description: r.Description, From: r.FromName, To: r.ToName, Merged: r.ImportMergeID != nil}
	}
	return out, nil
}

func (im *Importer) suggestTransfers(ctx context.Context, id, accountID int64) ([]TransferSuggestion, error) {
	cands, err := im.store.ImportTransferCandidates(ctx, &id)
	if err != nil {
		return nil, fmt.Errorf("app: linhas da importação: %w", err)
	}
	if len(cands) == 0 {
		return nil, nil
	}
	pairs, err := im.store.ImportTransferCounterparts(ctx, &id)
	if err != nil {
		return nil, fmt.Errorf("app: procurando o outro lado das transferências: %w", err)
	}
	byLine := map[int64][]sqlcgen.ImportTransferCounterpartsRow{}
	for _, p := range pairs {
		byLine[p.LineID] = append(byLine[p.LineID], p)
	}
	accs, err := im.ledger.Accounts(ctx)
	if err != nil {
		return nil, err
	}
	var cards []Account
	for _, a := range accs {
		if a.IsCard() && a.ID != accountID {
			cards = append(cards, a)
		}
	}
	redactor := statement.NewRedactor(im.opt.OwnerNames)

	used := map[int64]bool{}
	var out []TransferSuggestion
	for _, c := range cands {
		s := TransferSuggestion{TxID: c.ID, Kind: Kind(c.Kind), AmountCents: c.AmountCents,
			Day: dayStart(c.OccurredAt, im.loc), Description: c.Description}
		// o outro lado mais próximo, ainda não usado (a query já ordena pela distância)
		for _, p := range byLine[c.ID] {
			if !used[p.ID] {
				used[p.ID] = true
				s.Match = &TxMatch{ID: p.ID, Description: p.Description, Day: dayStart(p.OccurredAt, im.loc)}
				s.AccountID, s.AccountName = p.AccountID, p.AccountName
				s.Reason = "mesmo valor em " + p.AccountName
				break
			}
		}
		if s.Match == nil {
			masked, _ := redactor.Redact(c.Description)
			switch {
			case len(im.opt.OwnerNames) > 0 && strings.Contains(masked, "[você]"):
				s.Reason = "seu nome"
			case reOwnTransfer.MatchString(c.Description):
				s.Reason = "mesma titularidade"
			case s.Kind == KindExpense && len(cards) > 0 && reBillPayment.MatchString(c.Description):
				s.Reason = "pagamento de fatura"
				if len(cards) == 1 {
					s.AccountID, s.AccountName = cards[0].ID, cards[0].Name
				}
			default:
				continue
			}
		}
		out = append(out, s)
	}
	return out, nil
}

// AcceptTransfer transforma a linha txID numa transferência com a conta other. Se a sugestão
// tinha o outro lado nessa conta, ele é reaproveitado (sai ao confirmar).
func (im *Importer) AcceptTransfer(ctx context.Context, id, txID, other int64) error {
	imp, err := im.store.GetImport(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrImportNotFound
	}
	if err != nil {
		return fmt.Errorf("app: lendo importação: %w", err)
	}
	if imp.Status != "pending" {
		return ErrImportNotPending
	}
	if other == imp.AccountID {
		return ErrSameAccount
	}
	if _, err := im.ledger.Account(ctx, other); err != nil {
		return err
	}
	sugs, err := im.suggestTransfers(ctx, id, imp.AccountID)
	if err != nil {
		return err
	}
	// uma linha sem sugestão também pode virar transferência (você escolheu a conta)
	var kind Kind
	var merge *int64
	if i := slices.IndexFunc(sugs, func(s TransferSuggestion) bool { return s.TxID == txID }); i >= 0 {
		kind = sugs[i].Kind
		if m := sugs[i].Match; m != nil && sugs[i].AccountID == other {
			merge = &m.ID
		}
	} else {
		k, _, err := im.LineKind(ctx, id, txID)
		if err != nil {
			return err
		}
		if k != KindExpense && k != KindIncome {
			return ErrTransferGone
		}
		kind = k
	}
	from, to := imp.AccountID, other
	if kind == KindIncome {
		from, to = other, imp.AccountID
	}
	n, err := im.store.MakeImportTransfer(ctx, sqlcgen.MakeImportTransferParams{
		ID: txID, ImportID: &id, FromAccountID: from, ToAccountID: &to, MergeID: merge,
	})
	if err != nil {
		return fmt.Errorf("app: criando transferência: %w", err)
	}
	if n == 0 {
		return ErrTransferGone
	}
	return nil
}

// AcceptTransfers aceita todas as sugestões que já têm a outra conta. Devolve quantas.
func (im *Importer) AcceptTransfers(ctx context.Context, id int64) (int, error) {
	sugs, _, err := im.Transfers(ctx, id)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, s := range sugs {
		if s.AccountID == 0 {
			continue
		}
		if err := im.AcceptTransfer(ctx, id, s.TxID, s.AccountID); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// RevertTransfer volta a transferência a ser despesa ou receita na conta do extrato, com a
// categoria da regra aprendida (ou Outros).
func (im *Importer) RevertTransfer(ctx context.Context, id, txID int64) error {
	imp, err := im.store.GetImport(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrImportNotFound
	}
	if err != nil {
		return fmt.Errorf("app: lendo importação: %w", err)
	}
	if imp.Status != "pending" {
		return ErrImportNotPending
	}
	accepted, err := im.acceptedTransfers(ctx, id)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(accepted, func(t ImportTransfer) bool { return t.TxID == txID })
	if i < 0 {
		return ErrTransferGone
	}
	t := accepted[i]
	kind := KindExpense
	if t.From != imp.AccountName {
		kind = KindIncome
	}
	cat, err := im.ledger.categoryFor(ctx, kind, t.Description, "", "")
	if err != nil {
		return err
	}
	n, err := im.store.RevertImportTransfer(ctx, sqlcgen.RevertImportTransferParams{
		ID: txID, ImportID: &id, Kind: string(kind), CategoryID: cat, AccountID: imp.AccountID,
	})
	if err != nil {
		return fmt.Errorf("app: desfazendo transferência: %w", err)
	}
	if n == 0 {
		return ErrTransferGone
	}
	return nil
}
