package telegram

import (
	"context"
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
	"github.com/lucasvieira-tx/finAi-core/internal/domain/money"
)

// Botões de pagamento: "pay:ok:<cartão>:<origem>:<centavos>", "pay:card:<cartão>", "pay:no".
const payPrefix = "pay"

const usagePay = "/pagar nubank · /pagar nubank 500 @inter"

type cardHandlers struct {
	l Ledger
	h *ledgerHandlers
}

func registerCards(d *Dispatcher, l Ledger, lh *ledgerHandlers) {
	h := &cardHandlers{l: l, h: lh}
	d.HandleCommand(Command{Name: "fatura", Description: "Faturas do cartão: fechada, aberta e próxima", Usage: "/fatura nubank", Handler: h.bills})
	d.HandleCommand(Command{Name: "pagar", Description: "Paga a fatura do cartão (transferência)", Usage: usagePay, Handler: h.pay})
	d.HandleCallback(payPrefix, h.callback)
}

func (h *cardHandlers) cards(ctx context.Context) ([]app.Account, error) {
	accs, err := h.l.Accounts(ctx)
	if err != nil {
		return nil, err
	}
	var out []app.Account
	for _, a := range accs {
		if a.IsCard() {
			out = append(out, a)
		}
	}
	return out, nil
}

// pickCard acha o cartão pelo @nome; sem nome, o único cartão. ok=false: já respondeu ao usuário.
func (h *cardHandlers) pickCard(ctx context.Context, ref string) (app.Account, error) {
	cards, err := h.cards(ctx)
	if err != nil {
		return app.Account{}, err
	}
	if len(cards) == 0 {
		return app.Account{}, Userf("Você ainda não tem cartão de crédito. Crie em /contas → ➕ Nova conta ou cartão.")
	}
	if ref == "" {
		if len(cards) == 1 {
			return cards[0], nil
		}
		return app.Account{}, nil // vários: quem chama mostra a escolha
	}
	want := app.Tag(strings.TrimPrefix(ref, "@"))
	var match []app.Account
	for _, c := range cards {
		if c.Tag == want {
			return c, nil
		}
		if want != "" && strings.HasPrefix(c.Tag, want) {
			match = append(match, c)
		}
	}
	if len(match) == 1 {
		return match[0], nil
	}
	names := make([]string, len(cards))
	for i, c := range cards {
		names[i] = "@" + c.Tag
	}
	return app.Account{}, Userf("Não achei o cartão <code>%s</code>. Seus cartões: %s", html.EscapeString(ref), html.EscapeString(strings.Join(names, " ")))
}

// ---- /fatura ----

func (h *cardHandlers) bills(ctx context.Context, c *Ctx) error {
	ref := strings.TrimSpace(c.Args)
	var targets []app.Account
	if ref != "" {
		card, err := h.pickCard(ctx, ref)
		if err != nil {
			return err
		}
		targets = []app.Account{card}
	} else {
		cards, err := h.cards(ctx)
		if err != nil {
			return err
		}
		if len(cards) == 0 {
			return Userf("Você ainda não tem cartão de crédito. Crie em /contas → ➕ Nova conta ou cartão.")
		}
		targets = cards
	}

	var parts []string
	var rows [][]Button
	for _, card := range targets {
		b, err := h.l.Bills(ctx, card.ID)
		if err != nil {
			return err
		}
		parts = append(parts, billText(b))
		if b.PayableCents > 0 {
			rows = append(rows, []Button{{Text: "💸 Pagar " + card.Name + " · " + money.Format(b.PayableCents), Data: payPrefix + ":card:" + strconv.FormatInt(card.ID, 10)}})
		}
	}
	return c.Reply(ctx, Reply{Text: strings.Join(parts, "\n\n"), Buttons: rows})
}

func billText(b app.CardBills) string {
	d := func(t interface{ Format(string) string }) string { return t.Format("02/01") }
	var s strings.Builder
	fmt.Fprintf(&s, "💳 <b>%s</b> · fecha dia %d, vence dia %d\n", html.EscapeString(b.Account.Name), b.Account.ClosingDay, b.Account.DueDay)
	fmt.Fprintf(&s, "Fechada (fechou %s, vence %s): %s\n", d(b.Closed.Closing), d(b.Closed.Due), money.Format(b.Closed.TotalCents))
	fmt.Fprintf(&s, "Aberta (fecha %s, vence %s): <b>%s</b>\n", d(b.Open.Closing), d(b.Open.Due), money.Format(b.Open.TotalCents))
	fmt.Fprintf(&s, "Próxima (fecha %s): %s", d(b.Next.Closing), money.Format(b.Next.TotalCents))
	if b.PayableCents > 0 {
		fmt.Fprintf(&s, "\nA pagar do que já fechou: <b>%s</b>", money.Format(b.PayableCents))
	} else {
		s.WriteString("\nNada a pagar do que já fechou ✅")
	}
	return s.String()
}

// ---- /pagar ----

// pay: /pagar [cartão] [valor] [@origem]
func (h *cardHandlers) pay(ctx context.Context, c *Ctx) error {
	var cardRef, fromRef string
	var cents int64
	for _, tok := range strings.Fields(c.Args) {
		switch {
		case strings.HasPrefix(tok, "@") && cardRef != "":
			fromRef = tok
		case cents == 0 && looksLikeAmount(tok):
			v, err := money.Parse(tok)
			if err != nil {
				return amountError(tok, err, usagePay)
			}
			cents = v
		case cardRef == "":
			cardRef = tok
		default:
			return Userf("Uso: <code>%s</code>", html.EscapeString(usagePay))
		}
	}
	card, err := h.pickCard(ctx, cardRef)
	if err != nil {
		return err
	}
	if card.ID == 0 {
		cards, _ := h.cards(ctx)
		var btns []Button
		for _, cd := range cards {
			btns = append(btns, Button{Text: "💳 " + cd.Name, Data: payPrefix + ":card:" + strconv.FormatInt(cd.ID, 10)})
		}
		return c.Reply(ctx, Reply{Text: "Pagar a fatura de qual cartão?", Buttons: grid2(btns)})
	}
	r, err := h.payPrompt(ctx, card, fromRef, cents)
	if err != nil {
		return err
	}
	return c.Reply(ctx, r)
}

func looksLikeAmount(tok string) bool {
	t := strings.TrimPrefix(strings.ToUpper(tok), "R$")
	return t != "" && strings.IndexFunc(t, func(r rune) bool { return (r < '0' || r > '9') && r != ',' && r != '.' }) == -1
}

// payPrompt pede a confirmação do pagamento: valor (padrão: o que falta do que já fechou) e conta
// de origem (padrão: a conta padrão, se não for cartão).
func (h *cardHandlers) payPrompt(ctx context.Context, card app.Account, fromRef string, cents int64) (Reply, error) {
	if cents == 0 {
		b, err := h.l.Bills(ctx, card.ID)
		if err != nil {
			return Reply{}, err
		}
		if b.PayableCents == 0 {
			return Reply{}, Userf("Nada a pagar do que já fechou no <b>%s</b>. Veja /fatura. Para pagar um valor, use <code>/pagar %s 500</code>.", html.EscapeString(card.Name), card.Tag)
		}
		cents = b.PayableCents
	}
	from, err := h.payer(ctx, fromRef)
	if err != nil {
		return Reply{}, err
	}
	if from.ID == card.ID {
		return Reply{}, Userf("Origem e destino são a mesma conta.")
	}
	data := fmt.Sprintf("%s:ok:%d:%d:%d", payPrefix, card.ID, from.ID, cents)
	return Reply{
		Text: fmt.Sprintf("💸 Pagar <b>%s</b> da fatura do <b>%s</b> com <b>%s</b>?\nOutra conta: <code>/pagar %s %s @conta</code>",
			money.Format(cents), html.EscapeString(card.Name), html.EscapeString(from.Name), card.Tag, strings.TrimSpace(strings.TrimPrefix(money.Format(cents), "R$"))),
		Buttons: [][]Button{{{Text: "✅ Pagar", Data: data}, {Text: "Não", Data: payPrefix + ":no"}}},
	}, nil
}

func (h *cardHandlers) payer(ctx context.Context, ref string) (app.Account, error) {
	accs, err := h.l.Accounts(ctx)
	if err != nil {
		return app.Account{}, err
	}
	if ref == "" {
		for _, a := range accs {
			if a.IsDefault && !a.IsCard() {
				return a, nil
			}
		}
		return app.Account{}, Userf("De qual conta sai o pagamento? Ex.: <code>/pagar nubank @inter</code>")
	}
	want := app.Tag(strings.TrimPrefix(ref, "@"))
	var match []app.Account
	for _, a := range accs {
		if a.Tag == want {
			return a, nil
		}
		if want != "" && strings.HasPrefix(a.Tag, want) {
			match = append(match, a)
		}
	}
	if len(match) == 1 {
		return match[0], nil
	}
	opts := make([]string, len(accs))
	for i, a := range accs {
		opts[i] = a.Name
	}
	return app.Account{}, accountError(&app.AccountNotFoundError{Ref: strings.TrimPrefix(ref, "@"), Options: opts})
}

func (h *cardHandlers) callback(ctx context.Context, c *Ctx) error {
	parts := strings.Split(strings.TrimPrefix(c.CallbackData, payPrefix+":"), ":")
	switch parts[0] {
	case "no":
		return c.Edit(ctx, Reply{Text: "Ok, nenhum pagamento registrado."})
	case "card":
		if len(parts) != 2 {
			break
		}
		id, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			break
		}
		card, err := h.l.Account(ctx, id)
		if errors.Is(err, app.ErrNotFound) || (err == nil && !card.IsCard()) {
			return Userf("Esse cartão não existe mais.")
		}
		if err != nil {
			return err
		}
		r, err := h.payPrompt(ctx, card, "", 0)
		var ue *UserError
		if errors.As(err, &ue) {
			// a explicação tem formatação e exemplos: vai como mensagem, não como aviso
			r, err = Reply{Text: ue.Msg}, nil
		}
		if err != nil {
			return err
		}
		if err := c.Reply(ctx, r); err != nil {
			return err
		}
		return c.Answer(ctx, "")
	case "ok":
		if len(parts) != 4 {
			break
		}
		var ids [3]int64
		for i := range ids {
			v, err := strconv.ParseInt(parts[i+1], 10, 64)
			if err != nil || v <= 0 {
				return Userf("Este botão não está mais disponível.")
			}
			ids[i] = v
		}
		v, err := h.l.PayBill(ctx, ids[0], ids[1], ids[2])
		if err != nil {
			return accountError(err)
		}
		if err := c.Edit(ctx, Reply{
			Text:    "✅ <b>Pagamento registrado</b>\n" + h.h.card(v),
			Buttons: [][]Button{{{Text: "↩️ Desfazer", Data: "desfazer:" + strconv.FormatInt(v.ID, 10)}}},
		}); err != nil {
			return err
		}
		return c.Answer(ctx, "Pagamento registrado")
	}
	return Userf("Este botão não está mais disponível.")
}
