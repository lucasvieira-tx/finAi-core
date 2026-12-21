package telegram

import (
	"context"
	"errors"
	"fmt"
	"html"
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
}

// StatementPageSize é quantos lançamentos o /extrato mostra por página.
const StatementPageSize = 10

const (
	usageExpense = "/gasto 45,90 ifood #delivery"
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
	d.HandleCommand(Command{Name: "extrato", Description: "Últimos lançamentos", Handler: h.statement})
	d.HandleCommand(Command{Name: "desfazer", Description: "Desfaz o último lançamento", Handler: h.undoPrompt})
	d.HandleCommand(Command{Name: "categorias", Description: "Lista as categorias e suas #tags", Handler: h.categories})

	d.HandleCallback("extrato", h.statementPage)
	d.HandleCallback("desfazer", h.undo)
}

// ---- /gasto e /receita ----

// addArgs são os argumentos de /gasto e /receita: "<valor> [descrição] [#categoria]".
type addArgs struct {
	cents int64
	desc  string
	tag   string
}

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
		v, err := h.l.Add(ctx, app.AddInput{Kind: kind, AmountCents: a.cents, Description: a.desc, CategoryTag: a.tag, Source: app.SourceCommand})
		if err != nil {
			return ledgerError(err)
		}
		title := "Despesa registrada"
		if kind == app.KindIncome {
			title = "Receita registrada"
		}
		return c.Reply(ctx, Reply{
			Text:    fmt.Sprintf("✅ <b>%s</b>\n%s", title, h.card(v)),
			Buttons: [][]Button{{{Text: "↩️ Desfazer", Data: "desfazer:" + strconv.FormatInt(v.ID, 10)}}},
		})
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
	}
	return err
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
	for _, bal := range bals {
		total += bal.Cents
		fmt.Fprintf(&b, "🏦 %s: <b>%s</b>\n", html.EscapeString(bal.Account), money.Format(bal.Cents))
	}
	if len(bals) > 1 {
		fmt.Fprintf(&b, "\nTotal: <b>%s</b>", money.Format(total))
	}
	return c.Reply(ctx, Reply{Text: strings.TrimRight(b.String(), "\n")})
}

// ---- /extrato ----

func (h *ledgerHandlers) statement(ctx context.Context, c *Ctx) error {
	r, err := h.statementReply(ctx, 0)
	if err != nil {
		return err
	}
	return c.Reply(ctx, r)
}

func (h *ledgerHandlers) statementPage(ctx context.Context, c *Ctx) error {
	page, err := strconv.Atoi(strings.TrimPrefix(c.CallbackData, "extrato:"))
	if err != nil || page < 0 {
		page = 0
	}
	r, err := h.statementReply(ctx, page)
	if err != nil {
		return err
	}
	return c.Edit(ctx, r)
}

func (h *ledgerHandlers) statementReply(ctx context.Context, page int) (Reply, error) {
	txs, more, err := h.l.Statement(ctx, page, StatementPageSize)
	if err != nil {
		return Reply{}, err
	}
	if len(txs) == 0 && page == 0 {
		return Reply{Text: "Nenhum lançamento ainda. Use /gasto ou /receita."}, nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "<b>Extrato</b> · página %d\n\n", page+1)
	if len(txs) == 0 {
		b.WriteString("Não há lançamentos mais antigos.")
	}
	for _, t := range txs {
		fmt.Fprintf(&b, "<code>%s</code> %s %s · %s", h.shortDate(t.OccurredAt), emoji(t.Kind),
			money.Format(t.AmountCents), html.EscapeString(t.CategoryLabel()))
		if t.Description != "" {
			fmt.Fprintf(&b, " — %s", html.EscapeString(t.Description))
		}
		b.WriteString("\n")
	}

	var row []Button
	if page > 0 {
		row = append(row, Button{Text: "◀️ Mais recentes", Data: "extrato:" + strconv.Itoa(page-1)})
	}
	if more {
		row = append(row, Button{Text: "Mais antigos ▶️", Data: "extrato:" + strconv.Itoa(page+1)})
	}
	r := Reply{Text: strings.TrimRight(b.String(), "\n")}
	if len(row) > 0 {
		r.Buttons = [][]Button{row}
	}
	return r, nil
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

// ---- /categorias ----

func (h *ledgerHandlers) categories(ctx context.Context, c *Ctx) error {
	var b strings.Builder
	b.WriteString("Use a #tag no fim do comando, ex.: <code>/gasto 30 uber #appdetransporte</code>\n")
	for _, sec := range []struct {
		title string
		kind  app.Kind
	}{{"💸 Despesas", app.KindExpense}, {"💰 Receitas", app.KindIncome}} {
		cats, err := h.l.Categories(ctx, sec.kind)
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "\n<b>%s</b>\n", sec.title)
		for _, cat := range cats {
			prefix := "• "
			if cat.Parent != "" {
				prefix = "    └ "
			}
			fmt.Fprintf(&b, "%s%s <code>#%s</code>\n", prefix, html.EscapeString(cat.Name), cat.Tag)
		}
	}
	return c.Reply(ctx, Reply{Text: strings.TrimRight(b.String(), "\n")})
}

// ---- formatação ----

// card formata um lançamento em duas linhas.
func (h *ledgerHandlers) card(v app.TxView) string {
	line2 := []string{}
	if v.Description != "" {
		line2 = append(line2, html.EscapeString(v.Description))
	}
	line2 = append(line2, html.EscapeString(v.Account), h.when(v.OccurredAt))
	return fmt.Sprintf("%s <b>%s</b> · %s\n%s", emoji(v.Kind), money.Format(v.AmountCents),
		html.EscapeString(v.CategoryLabel()), strings.Join(line2, " · "))
}

func emoji(k app.Kind) string {
	if k == app.KindIncome {
		return "💰"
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
