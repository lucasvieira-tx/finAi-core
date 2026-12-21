package telegram

import (
	"context"
	"errors"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
	"github.com/lucasvieira-tx/finAi-core/internal/domain/money"
)

// Ledger são os casos de uso de lançamentos usados pelo bot (implementado por *app.Ledger).
type Ledger interface {
	Add(ctx context.Context, in app.AddInput) (app.TxView, error)
	Statement(ctx context.Context, page, size int) ([]app.TxView, bool, error)
	Balances(ctx context.Context) ([]app.Balance, error)
	LastCreated(ctx context.Context) (app.TxView, error)
	Get(ctx context.Context, id int64) (app.TxView, error)
	Delete(ctx context.Context, id int64) error
	Categories(ctx context.Context, kind app.Kind) ([]app.CategoryInfo, error)
	Confirm(ctx context.Context, id int64) (app.TxView, error)
	Cancel(ctx context.Context, id int64) error
	SetCategory(ctx context.Context, id, categoryID int64) (app.TxView, error)

	Category(ctx context.Context, id int64) (app.CategoryInfo, error)
	CreateCategory(ctx context.Context, kind app.Kind, name string, parentID int64) (app.CategoryInfo, error)
	RenameCategory(ctx context.Context, id int64, name string) (app.CategoryInfo, error)
	ArchiveCategory(ctx context.Context, id int64) (int64, error)

	Accounts(ctx context.Context) ([]app.Account, error)
	Account(ctx context.Context, id int64) (app.Account, error)
	CreateAccount(ctx context.Context, in app.NewAccount) (app.Account, error)
	RenameAccount(ctx context.Context, id int64, name string) (app.Account, error)
	SetInitialBalance(ctx context.Context, id, cents int64) (app.Account, error)
	SetCardDays(ctx context.Context, id int64, closing, due int) (app.Account, error)
	SetDefault(ctx context.Context, id int64) (app.Account, error)
	ArchiveAccount(ctx context.Context, id int64) error
	Transfer(ctx context.Context, cents int64, fromRef, toRef, desc string) (app.TxView, error)
	SetPendingAccount(ctx context.Context, id, accountID int64) (app.TxView, error)
	Bills(ctx context.Context, accountID int64) (app.CardBills, error)
	PayBill(ctx context.Context, cardID, fromID, cents int64) (app.TxView, error)
	Edit(ctx context.Context, id int64, following bool, ch app.Change) (app.TxView, error)
	DeleteConfirmed(ctx context.Context, id int64, following bool) error
	Attachment(ctx context.Context, txID int64) (app.Attachment, error)
	SetAttachmentFileID(ctx context.Context, id int64, fileID string) error

	ParseFilter(ctx context.Context, kind app.Kind, args string) (app.Filter, error)
	Summarize(ctx context.Context, f app.Filter) (app.Summary, error)
	Find(ctx context.Context, f app.Filter, page, size int) ([]app.TxView, bool, error)

	SetBudget(ctx context.Context, tag string, cents int64) (app.BudgetStatus, error)
	Budgets(ctx context.Context, p app.Period) ([]app.BudgetStatus, error)
	BudgetAlerts(ctx context.Context, id int64) ([]app.BudgetAlert, error)

	CreateRecurrence(ctx context.Context, in app.NewRecurrence) (app.Recurrence, error)
	Recurrences(ctx context.Context) ([]app.Recurrence, error)
	Recurrence(ctx context.Context, id int64) (app.Recurrence, error)
	PauseRecurrence(ctx context.Context, id int64) (app.Recurrence, error)
	ResumeRecurrence(ctx context.Context, id int64) (app.Recurrence, error)
	DeleteRecurrence(ctx context.Context, id int64) error
	RunRecurrences(ctx context.Context) ([]app.RecurringRun, error)

	WeekSummary(ctx context.Context) (app.WeekSummary, error)
	CloseBudgets(ctx context.Context, p app.Period) (app.BudgetClose, error)
}

// StatementPageSize é quantos lançamentos o /extrato mostra por página.
const StatementPageSize = 10

const (
	usageExpense = "/gasto 45,90 ifood #delivery @nubank"
	usageIncome  = "/receita 5000 salário #salario"
)

type ledgerHandlers struct {
	l   Ledger
	loc *time.Location
	now func() time.Time
}

// RegisterLedger registra /gasto, /receita, /saldo, /extrato, /desfazer, /categorias e os botões.
// loc é o fuso de exibição; now pode ser nil (time.Now).
func RegisterLedger(d *Dispatcher, l Ledger, loc *time.Location, now func() time.Time) {
	if now == nil {
		now = time.Now
	}
	h := &ledgerHandlers{l: l, loc: loc, now: now}

	d.HandleCommand(Command{Name: "gasto", Description: "Registra uma despesa", Usage: usageExpense, Handler: h.add(app.KindExpense, usageExpense)})
	d.HandleCommand(Command{Name: "receita", Description: "Registra uma receita", Usage: usageIncome, Handler: h.add(app.KindIncome, usageIncome)})
	d.HandleCommand(Command{Name: "saldo", Description: "Mostra o saldo das contas", Handler: h.balance})
	d.HandleCommand(Command{Name: "extrato", Description: "Lançamentos (com período e filtros)", Usage: usageStmt, Handler: h.statement})
	d.HandleCommand(Command{Name: "gastos", Description: "Total de gastos por categoria", Usage: usageExpenses, Handler: h.summary(app.KindExpense)})
	d.HandleCommand(Command{Name: "receitas", Description: "Total de receitas por categoria", Usage: usageIncomes, Handler: h.summary(app.KindIncome)})
	d.HandleCommand(Command{Name: "desfazer", Description: "Desfaz o último lançamento", Handler: h.undoPrompt})
	registerCategories(d, l)
	registerAccounts(d, l, h)
	registerCards(d, l, h)
	registerEdit(d, h)
	registerBudgets(d, h)
	registerRecurrences(d, h)

	d.HandleCallback("extrato", h.statementPage)
	d.HandleCallback("extnovo", h.statementNew)
	d.HandleCallback("desfazer", h.undo)
	d.HandleCallback(anxPrefix, h.attachment)
}

// ---- /gasto e /receita ----

// addArgs são os argumentos de /gasto e /receita: "<valor> [descrição] [#categoria] [@conta] [10x]".
type addArgs struct {
	cents int64
	desc  string
	tag   string
	acc   string
	n     int // parcelas (0 = à vista)
}

var installmentsRe = regexp.MustCompile(`^(?i)(\d{1,2})x$`)

func parseAddArgs(args, usage string) (addArgs, error) {
	tokens := strings.Fields(args)
	if len(tokens) == 0 {
		return addArgs{}, Userf("Faltou o valor. Exemplo: <code>%s</code>", html.EscapeString(usage))
	}
	// "R$ 45,90" chega como dois tokens
	if strings.EqualFold(tokens[0], "R$") && len(tokens) > 1 {
		tokens = append([]string{"R$" + tokens[1]}, tokens[2:]...)
	}

	cents, err := money.Parse(tokens[0])
	if err != nil {
		return addArgs{}, amountError(tokens[0], err, usage)
	}

	var out addArgs
	out.cents = cents
	var words []string
	for _, tok := range tokens[1:] {
		if m := installmentsRe.FindStringSubmatch(tok); m != nil {
			if out.n != 0 {
				return addArgs{}, Userf("Use só um parcelamento por lançamento (ex.: 10x).")
			}
			out.n, _ = strconv.Atoi(m[1])
			if out.n < 2 {
				out.n = 0
			}
			continue
		}
		if strings.HasPrefix(tok, "@") && len(tok) > 1 {
			if out.acc != "" {
				return addArgs{}, Userf("Use só uma @conta por lançamento.")
			}
			out.acc = strings.TrimPrefix(tok, "@")
			continue
		}
		if !strings.HasPrefix(tok, "#") {
			words = append(words, tok)
			continue
		}
		tag := strings.TrimPrefix(tok, "#")
		if tag == "" {
			continue
		}
		if out.tag != "" {
			return addArgs{}, Userf("Use só uma #categoria por lançamento.")
		}
		out.tag = tag
	}
	out.desc = strings.Join(words, " ")
	return out, nil
}

func amountError(raw string, err error, usage string) error {
	switch {
	case errors.Is(err, money.ErrNotPos):
		return Userf("O valor precisa ser maior que zero.")
	case errors.Is(err, money.ErrTooLarge):
		return Userf("Esse valor é grande demais (máximo %s).", money.Format(money.MaxCents))
	default:
		return Userf("Não entendi o valor <code>%s</code>. Exemplos: 45 · 45,90 · 1.234,56\n<code>%s</code>",
			html.EscapeString(raw), html.EscapeString(usage))
	}
}

func (h *ledgerHandlers) add(kind app.Kind, usage string) HandlerFunc {
	return func(ctx context.Context, c *Ctx) error {
		a, err := parseAddArgs(c.Args, usage)
		if err != nil {
			return err
		}
		v, err := h.l.Add(ctx, app.AddInput{Kind: kind, AmountCents: a.cents, Description: a.desc, CategoryTag: a.tag, AccountRef: a.acc, Installments: a.n, Source: app.SourceCommand})
		if err != nil {
			return ledgerError(err)
		}
		title := "Despesa registrada"
		if kind == app.KindIncome {
			title = "Receita registrada"
		}
		if err := c.Reply(ctx, Reply{
			Text:    fmt.Sprintf("✅ <b>%s</b>\n%s%s", title, h.card(v), h.billHint(ctx, v)),
			Buttons: doneButtons(v),
		}); err != nil {
			return err
		}
		h.sendBudgetAlerts(ctx, c, v.ID)
		return nil
	}
}

// ledgerError traduz erros de negócio em mensagens ao usuário.
func ledgerError(err error) error {
	var nf *app.CategoryNotFoundError
	var amb *app.AmbiguousCategoryError
	switch {
	case errors.As(err, &nf):
		kind := "despesa"
		if nf.Kind == app.KindIncome {
			kind = "receita"
		}
		return Userf("Não achei a categoria de %s <code>#%s</code>. Veja /categorias.", kind, html.EscapeString(nf.Tag))
	case errors.As(err, &amb):
		return Userf("<code>#%s</code> pode ser: %s. Por enquanto, use uma categoria de nome único.",
			html.EscapeString(amb.Tag), html.EscapeString(strings.Join(amb.Matches, ", ")))
	case errors.Is(err, app.ErrDescTooLong):
		return Userf("A descrição pode ter no máximo %d caracteres.", app.MaxDescriptionLen)
	case errors.Is(err, app.ErrInstallments):
		return Userf("Parcelamento só para despesas, de 2 a %d vezes (ex.: <code>/gasto 3000 tv 10x @nubank</code>).", app.MaxInstallments)
	}
	return accountError(err)
}

// ---- /saldo ----

func (h *ledgerHandlers) balance(ctx context.Context, c *Ctx) error {
	bals, err := h.l.Balances(ctx)
	if err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("<b>Saldo</b>\n")
	var total int64
	var accounts, cards int
	for _, bal := range bals {
		if bal.Card {
			cards++
			continue
		}
		accounts++
		total += bal.Cents
		fmt.Fprintf(&b, "🏦 %s: <b>%s</b>\n", html.EscapeString(bal.Account), money.Format(bal.Cents))
	}
	if accounts > 1 {
		fmt.Fprintf(&b, "\nTotal: <b>%s</b>\n", money.Format(total))
	}
	if cards > 0 {
		b.WriteString("\n<b>Cartões</b>\n")
		for _, bal := range bals {
			if !bal.Card {
				continue
			}
			switch {
			case bal.Cents < 0:
				fmt.Fprintf(&b, "💳 %s: <b>%s</b> a pagar\n", html.EscapeString(bal.Account), money.Format(-bal.Cents))
			case bal.Cents > 0:
				fmt.Fprintf(&b, "💳 %s: %s de crédito\n", html.EscapeString(bal.Account), money.Format(bal.Cents))
			default:
				fmt.Fprintf(&b, "💳 %s: nada a pagar\n", html.EscapeString(bal.Account))
			}
		}
	}
	return c.Reply(ctx, Reply{Text: strings.TrimRight(b.String(), "\n")})
}

// ---- /extrato ----

// stmtQuery é o extrato de uma página: sem filtro (os últimos lançamentos) ou filtrado, com o
// filtro codificado (enc) para os botões.
type stmtQuery struct {
	page int
	f    *app.Filter
	enc  string
}

// suffix é o que vai depois da página nos botões: "" ou ":<filtro>".
func (q stmtQuery) suffix() string {
	if q.f == nil {
		return ""
	}
	return ":" + q.enc
}

// parseStmtQuery lê "<página>[:<filtro>]" de um botão.
func (h *ledgerHandlers) parseStmtQuery(c *Ctx, s string) (stmtQuery, bool) {
	pg, enc, hasFilter := strings.Cut(s, ":")
	page, err := strconv.Atoi(pg)
	if err != nil || page < 0 {
		page = 0
	}
	q := stmtQuery{page: page}
	if hasFilter {
		f, ok := c.d.decodeFilter(enc, h.loc)
		if !ok {
			return q, false
		}
		q.f, q.enc = &f, enc
	}
	return q, true
}

func (h *ledgerHandlers) statement(ctx context.Context, c *Ctx) error {
	q := stmtQuery{}
	if c.Args != "" {
		f, err := h.l.ParseFilter(ctx, "", c.Args)
		if err != nil {
			return queryError(err)
		}
		q.f, q.enc = &f, c.d.encodeFilter(f)
	}
	r, _, err := h.statementView(ctx, q)
	if err != nil {
		return err
	}
	return c.Reply(ctx, r)
}

func (h *ledgerHandlers) statementPage(ctx context.Context, c *Ctx) error {
	q, ok := h.parseStmtQuery(c, strings.TrimPrefix(c.CallbackData, "extrato:"))
	if !ok {
		return Userf(MsgStaleButton)
	}
	r, _, err := h.statementView(ctx, q)
	if err != nil {
		return err
	}
	return c.Edit(ctx, r)
}

// statementNew é o extrato filtrado numa mensagem nova ("extnovo:<pág>:<filtro>"), para botões
// em mensagens que não devem ser trocadas, como o resumo semanal.
func (h *ledgerHandlers) statementNew(ctx context.Context, c *Ctx) error {
	q, ok := h.parseStmtQuery(c, strings.TrimPrefix(c.CallbackData, "extnovo:"))
	if !ok {
		return Userf(MsgStaleButton)
	}
	r, _, err := h.statementView(ctx, q)
	if err != nil {
		return err
	}
	return c.Reply(ctx, r)
}

// statementView monta a página do extrato (linhas numeradas) e devolve os lançamentos dela.
func (h *ledgerHandlers) statementView(ctx context.Context, q stmtQuery) (Reply, []app.TxView, error) {
	page := q.page
	var txs []app.TxView
	var more bool
	var err error
	if q.f == nil {
		txs, more, err = h.l.Statement(ctx, page, StatementPageSize)
	} else {
		txs, more, err = h.l.Find(ctx, *q.f, page, StatementPageSize)
	}
	if err != nil {
		return Reply{}, nil, err
	}
	var b strings.Builder
	b.WriteString("<b>Extrato</b>")
	if q.f != nil {
		b.WriteString(" · " + html.EscapeString(q.f.Period.Label(h.now(), h.loc)))
		if fl := filterLine(*q.f); fl != "" {
			b.WriteString(" · " + fl)
		}
	}
	if len(txs) == 0 && page == 0 {
		if q.f != nil {
			b.WriteString("\n\nNenhum lançamento com esses filtros.")
			return Reply{Text: b.String()}, nil, nil
		}
		return Reply{Text: "Nenhum lançamento ainda. Use /gasto ou /receita."}, nil, nil
	}
	fmt.Fprintf(&b, " · página %d\n\n", page+1)
	if len(txs) == 0 {
		b.WriteString("Não há lançamentos mais antigos.")
	}
	for i, t := range txs {
		fmt.Fprintf(&b, "%d. <code>%s</code> %s %s · %s", i+1, h.shortDate(t.OccurredAt), emoji(t.Kind),
			money.Format(t.AmountCents), html.EscapeString(t.CategoryLabel()))
		if t.Installment() {
			fmt.Fprintf(&b, " (%d/%d)", t.InstallmentN, t.InstallmentTotal)
		}
		if t.Description != "" {
			fmt.Fprintf(&b, " — %s", html.EscapeString(t.Description))
		}
		if t.HasAttachment {
			b.WriteString(" 📎")
		}
		b.WriteString("\n")
	}

	var row []Button
	if page > 0 {
		row = append(row, Button{Text: "◀️ Mais recentes", Data: "extrato:" + strconv.Itoa(page-1) + q.suffix()})
	}
	if more {
		row = append(row, Button{Text: "Mais antigos ▶️", Data: "extrato:" + strconv.Itoa(page+1) + q.suffix()})
	}
	r := Reply{Text: strings.TrimRight(b.String(), "\n")}
	if len(row) > 0 {
		r.Buttons = [][]Button{row}
	}
	if len(txs) > 0 {
		r.Buttons = append(r.Buttons, []Button{{Text: "✏️ Editar ou excluir", Data: edData(edPick, strconv.Itoa(page)) + q.suffix()}})
	}
	return r, txs, nil
}

// ---- /desfazer ----

func (h *ledgerHandlers) undoPrompt(ctx context.Context, c *Ctx) error {
	v, err := h.l.LastCreated(ctx)
	if errors.Is(err, app.ErrNoTransactions) {
		return Userf("Não há nada para desfazer.")
	}
	if err != nil {
		return err
	}
	return c.Reply(ctx, Reply{
		Text: "Desfazer o último lançamento?\n" + h.card(v),
		Buttons: [][]Button{{
			{Text: "✅ Sim, desfazer", Data: "desfazer:" + strconv.FormatInt(v.ID, 10)},
			{Text: "Não", Data: "desfazer:nao"},
		}},
	})
}

func (h *ledgerHandlers) undo(ctx context.Context, c *Ctx) error {
	arg := strings.TrimPrefix(c.CallbackData, "desfazer:")
	if arg == "nao" {
		return c.Edit(ctx, Reply{Text: "Ok, nada foi desfeito."})
	}
	id, err := strconv.ParseInt(arg, 10, 64)
	if err != nil {
		return Userf("Este botão não está mais disponível.")
	}

	v, err := h.l.Get(ctx, id)
	if errors.Is(err, app.ErrNotFound) {
		return Userf("Esse lançamento já foi desfeito.")
	}
	if err != nil {
		return err
	}
	if err := h.l.Delete(ctx, id); errors.Is(err, app.ErrNotFound) {
		return Userf("Esse lançamento já foi desfeito.")
	} else if err != nil {
		return err
	}
	if err := c.Edit(ctx, Reply{Text: "↩️ <b>Desfeito</b>\n<s>" + h.card(v) + "</s>"}); err != nil {
		return err
	}
	return c.Answer(ctx, "Lançamento desfeito")
}

// ---- formatação ----

// card formata um lançamento em duas linhas.
func (h *ledgerHandlers) card(v app.TxView) string {
	line2 := []string{}
	if v.Description != "" {
		line2 = append(line2, html.EscapeString(v.Description))
	}
	acc := html.EscapeString(v.Account)
	if v.Kind == app.KindTransfer {
		acc += " → " + html.EscapeString(v.ToAccount)
	}
	line2 = append(line2, acc, h.when(v.OccurredAt))
	return fmt.Sprintf("%s %s · %s\n%s", emoji(v.Kind), amountText(v),
		html.EscapeString(v.CategoryLabel()), strings.Join(line2, " · "))
}

// amountText: "<b>R$ 45,90</b>", "<b>R$ 1.000,00</b> em 3x de R$ 333,33 (1ª R$ 333,34)" (com o
// total do parcelamento) ou "<b>R$ 333,33</b> (2/3)" (parcela avulsa, no extrato).
func amountText(v app.TxView) string {
	if !v.Installment() {
		return "<b>" + money.Format(v.AmountCents) + "</b>"
	}
	if v.GroupTotalCents == 0 {
		return fmt.Sprintf("<b>%s</b> (%d/%d)", money.Format(v.AmountCents), v.InstallmentN, v.InstallmentTotal)
	}
	parts := app.SplitInstallments(v.GroupTotalCents, v.InstallmentTotal)
	s := fmt.Sprintf("<b>%s</b> em %dx de %s", money.Format(v.GroupTotalCents), v.InstallmentTotal, money.Format(parts[len(parts)-1]))
	if parts[0] != parts[len(parts)-1] {
		s += " (1ª " + money.Format(parts[0]) + ")"
	}
	return s
}

// billHint: "\n💳 Cai na fatura que fecha 05/01" para compras no cartão ("1ª parcela na…").
func (h *ledgerHandlers) billHint(ctx context.Context, v app.TxView) string {
	if v.Kind != app.KindExpense || v.AccountID == 0 {
		return ""
	}
	a, err := h.l.Account(ctx, v.AccountID)
	if err != nil || !a.IsCard() {
		return ""
	}
	b := a.BillFor(v.OccurredAt, h.loc)
	what := "Cai na fatura"
	if v.Installment() {
		what = "1ª parcela na fatura"
	}
	return fmt.Sprintf("\n💳 %s que fecha %s", what, b.Closing.Format("02/01"))
}

func emoji(k app.Kind) string {
	switch k {
	case app.KindIncome:
		return "💰"
	case app.KindTransfer:
		return "🔁"
	}
	return "💸"
}

// when: "hoje 14:32", "ontem 09:10" ou "18/12/2026".
func (h *ledgerHandlers) when(t time.Time) string {
	t = t.In(h.loc)
	today := dayStart(h.now().In(h.loc))
	switch day := dayStart(t); {
	case day.Equal(today):
		return "hoje " + t.Format("15:04")
	case day.Equal(today.AddDate(0, 0, -1)):
		return "ontem " + t.Format("15:04")
	default:
		return t.Format("02/01/2006")
	}
}

// shortDate: "18/12" no ano corrente, "18/12/25" em outros anos.
func (h *ledgerHandlers) shortDate(t time.Time) string {
	t = t.In(h.loc)
	if t.Year() == h.now().In(h.loc).Year() {
		return t.Format("02/01")
	}
	return t.Format("02/01/06")
}

func dayStart(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}
