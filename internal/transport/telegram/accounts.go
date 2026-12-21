package telegram

import (
	"context"
	"errors"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
	"github.com/lucasvieira-tx/finAi-core/internal/domain/money"
)

// Botões das contas: "acc:<ação>:<arg>".
const accPrefix = "acc"

// Ações das perguntas abertas (ADR 0009).
const (
	inputAccName    = "acc_name"    // Payload = tipo
	inputAccDays    = "acc_days"    // nova: Payload = "credit_card|Nome"; existente: TargetID
	inputAccRename  = "acc_rename"  // TargetID
	inputAccBalance = "acc_balance" // TargetID
)

const usageTransfer = "/transferir 500 inter nubank"

type accountHandlers struct {
	l Ledger
	h *ledgerHandlers
}

func registerAccounts(d *Dispatcher, l Ledger, lh *ledgerHandlers) {
	h := &accountHandlers{l: l, h: lh}
	d.HandleCommand(Command{Name: "contas", Description: "Lista, cria e ajusta contas e cartões", Handler: h.list})
	d.HandleCommand(Command{Name: "transferir", Description: "Transfere entre contas", Usage: usageTransfer + " (origem destino)", Handler: h.transfer})
	d.HandleCallback(accPrefix, h.callback)
	d.HandleReply(inputAccName, h.replyName)
	d.HandleReply(inputAccDays, h.replyDays)
	d.HandleReply(inputAccRename, h.replyRename)
	d.HandleReply(inputAccBalance, h.replyBalance)
}

func accData(parts ...string) string { return accPrefix + ":" + strings.Join(parts, ":") }

func typeEmoji(t app.AccountType) string { e, _, _ := strings.Cut(t.Label(), " "); return e }

func typeName(t app.AccountType) string {
	_, n, _ := strings.Cut(t.Label(), " ")
	return strings.ToLower(n)
}

// ---- /contas ----

func (h *accountHandlers) list(ctx context.Context, c *Ctx) error {
	r, err := h.home(ctx)
	if err != nil {
		return err
	}
	return c.Reply(ctx, r)
}

func (h *accountHandlers) home(ctx context.Context) (Reply, error) {
	accs, err := h.l.Accounts(ctx)
	if err != nil {
		return Reply{}, err
	}
	var b strings.Builder
	b.WriteString("<b>Contas</b> · use <code>@nome</code> no lançamento, ex.: <code>/gasto 30 uber @nubank</code>\n\n")
	var btns []Button
	for _, a := range accs {
		fmt.Fprintf(&b, "%s %s <code>@%s</code>", typeEmoji(a.Type), html.EscapeString(a.Name), a.Tag)
		if a.IsDefault {
			b.WriteString(" · ⭐ padrão")
		}
		b.WriteString("\n")
		btns = append(btns, Button{Text: a.Name, Data: accData("open", strconv.FormatInt(a.ID, 10))})
	}
	rows := grid2(btns)
	rows = append(rows, []Button{{Text: "➕ Nova conta ou cartão", Data: accData("new")}})
	return Reply{Text: strings.TrimRight(b.String(), "\n"), Buttons: rows}, nil
}

// ---- botões ----

func (h *accountHandlers) callback(ctx context.Context, c *Ctx) error {
	act, arg, _ := strings.Cut(strings.TrimPrefix(c.CallbackData, accPrefix+":"), ":")
	switch act {
	case "home":
		r, err := h.home(ctx)
		if err != nil {
			return err
		}
		return c.Edit(ctx, r)
	case "new":
		var btns []Button
		for _, t := range app.AccountTypes {
			btns = append(btns, Button{Text: t.Label(), Data: accData("type", string(t))})
		}
		rows := grid2(btns)
		rows = append(rows, []Button{{Text: "◀️ Voltar", Data: accData("home")}})
		return c.Edit(ctx, Reply{Text: "➕ Qual o tipo da conta nova?", Buttons: rows})
	case "type":
		t := app.AccountType(arg)
		if !t.Valid() {
			return Userf("Este botão não está mais disponível.")
		}
		text := "Nome da conta nova (" + typeName(t) + "):"
		if t == app.AccountCard {
			text = "Nome do cartão (ex.: Nubank):"
		}
		return c.Ask(ctx, Reply{Text: "🏷️ " + text, Placeholder: "ex.: Nubank"}, Input{Action: inputAccName, Payload: string(t)})
	}

	id, err := strconv.ParseInt(arg, 10, 64)
	if err != nil {
		return Userf("Este botão não está mais disponível.")
	}
	a, err := h.l.Account(ctx, id)
	if errors.Is(err, app.ErrNotFound) {
		return Userf("Essa conta não existe mais.")
	}
	if err != nil {
		return err
	}
	name := html.EscapeString(a.Name)

	switch act {
	case "open":
		return c.Edit(ctx, h.menu(a))
	case "ren":
		return c.Ask(ctx, Reply{Text: fmt.Sprintf("✏️ Novo nome para <b>%s</b>:", name), Placeholder: "novo nome"}, Input{Action: inputAccRename, TargetID: a.ID})
	case "bal":
		return c.Ask(ctx, Reply{
			Text:        fmt.Sprintf("💰 Saldo inicial de <b>%s</b> (o saldo de quando você começou a usar o finAi; pode ser 0 ou negativo):", name),
			Placeholder: "ex.: 1.500,00",
		}, Input{Action: inputAccBalance, TargetID: a.ID})
	case "days":
		return askDays(ctx, c, a.Name, Input{Action: inputAccDays, TargetID: a.ID})
	case "def":
		a, err := h.l.SetDefault(ctx, a.ID)
		if err != nil {
			return accountError(err)
		}
		if err := c.Edit(ctx, h.menu(a)); err != nil {
			return err
		}
		return c.Answer(ctx, a.Name+" agora é a conta padrão")
	case "arc":
		if a.IsDefault {
			return Userf("A conta padrão não pode ser arquivada. Torne outra conta padrão antes.")
		}
		return c.Edit(ctx, Reply{
			Text: fmt.Sprintf("Arquivar <b>%s</b>?\nEla some do /saldo e das escolhas de conta; os lançamentos antigos continuam no extrato.", name),
			Buttons: [][]Button{{
				{Text: "🗄️ Sim, arquivar", Data: accData("arcok", arg)},
				{Text: "Não", Data: accData("open", arg)},
			}},
		})
	case "arcok":
		if err := h.l.ArchiveAccount(ctx, a.ID); err != nil {
			return accountError(err)
		}
		if err := c.Edit(ctx, Reply{Text: fmt.Sprintf("🗄️ <b>%s</b> arquivada.", name), Buttons: [][]Button{{{Text: "◀️ Contas", Data: accData("home")}}}}); err != nil {
			return err
		}
		return c.Answer(ctx, "Arquivada")
	}
	return Userf("Este botão não está mais disponível.")
}

// menu mostra uma conta e as ações dela.
func (h *accountHandlers) menu(a app.Account) Reply {
	id := strconv.FormatInt(a.ID, 10)
	var b strings.Builder
	fmt.Fprintf(&b, "%s <b>%s</b> <code>@%s</code> · %s", typeEmoji(a.Type), html.EscapeString(a.Name), a.Tag, typeName(a.Type))
	if a.IsDefault {
		b.WriteString(" · ⭐ padrão")
	}
	rows := [][]Button{{{Text: "✏️ Renomear", Data: accData("ren", id)}}}
	if a.IsCard() {
		fmt.Fprintf(&b, "\nFecha dia %d · vence dia %d", a.ClosingDay, a.DueDay)
		rows[0] = append(rows[0], Button{Text: "📅 Fechamento e vencimento", Data: accData("days", id)})
	} else {
		fmt.Fprintf(&b, "\nSaldo inicial: %s", money.Format(a.InitialCents))
		rows[0] = append(rows[0], Button{Text: "💰 Saldo inicial", Data: accData("bal", id)})
	}
	if !a.IsDefault {
		rows = append(rows, []Button{{Text: "⭐ Tornar padrão", Data: accData("def", id)}, {Text: "🗄️ Arquivar", Data: accData("arc", id)}})
	} else {
		b.WriteString("\nLançamentos sem <code>@conta</code> vão para ela.")
	}
	rows = append(rows, []Button{{Text: "◀️ Contas", Data: accData("home")}})
	return Reply{Text: b.String(), Buttons: rows}
}

func askDays(ctx context.Context, c *Ctx, name string, in Input) error {
	return c.Ask(ctx, Reply{
		Text:        fmt.Sprintf("📅 Dia de <b>fechamento</b> e de <b>vencimento</b> da fatura de <b>%s</b>, nessa ordem (ex.: <code>5 12</code>):", html.EscapeString(name)),
		Placeholder: "fechamento vencimento, ex.: 5 12",
	}, in)
}

// ---- perguntas ----

func (h *accountHandlers) replyName(ctx context.Context, c *Ctx, in Input) error {
	t := app.AccountType(in.Payload)
	name := strings.TrimSpace(c.Text)
	if t == app.AccountCard {
		// o cartão só é criado com os dias; confere o nome antes de perguntar
		if app.Tag(name) == "" || len([]rune(name)) > app.MaxAccountNameLen {
			return accountError(app.ErrAccountName)
		}
		accs, err := h.l.Accounts(ctx)
		if err != nil {
			return err
		}
		for _, a := range accs {
			if a.Tag == app.Tag(name) {
				return accountError(&app.AccountExistsError{Name: a.Name})
			}
		}
		return askDays(ctx, c, name, Input{Action: inputAccDays, Payload: string(t) + "|" + name})
	}
	a, err := h.l.CreateAccount(ctx, app.NewAccount{Type: t, Name: name})
	if err != nil {
		return accountError(err)
	}
	r := h.menu(a)
	r.Text = "✅ Conta criada\n" + r.Text
	return c.Reply(ctx, r)
}

var digits = regexp.MustCompile(`\d+`)

func parseDays(text string) (closing, due int, err error) {
	nums := digits.FindAllString(text, -1)
	if len(nums) != 2 {
		return 0, 0, Userf("Mande os dois dias, fechamento e vencimento, ex.: <code>5 12</code>.")
	}
	closing, _ = strconv.Atoi(nums[0])
	due, _ = strconv.Atoi(nums[1])
	return closing, due, nil
}

func (h *accountHandlers) replyDays(ctx context.Context, c *Ctx, in Input) error {
	closing, due, err := parseDays(c.Text)
	if err != nil {
		return err
	}
	if in.TargetID != 0 {
		a, err := h.l.SetCardDays(ctx, in.TargetID, closing, due)
		if errors.Is(err, app.ErrNotFound) {
			return c.Reply(ctx, Reply{Text: "Essa conta não existe mais. Veja /contas."})
		}
		if err != nil {
			return accountError(err)
		}
		r := h.menu(a)
		r.Text = "📅 Dias atualizados\n" + r.Text
		return c.Reply(ctx, r)
	}

	_, name, _ := strings.Cut(in.Payload, "|")
	a, err := h.l.CreateAccount(ctx, app.NewAccount{Type: app.AccountCard, Name: name, ClosingDay: closing, DueDay: due})
	var exists *app.AccountExistsError
	if errors.As(err, &exists) || errors.Is(err, app.ErrAccountName) {
		// o nome deixou de valer enquanto a pergunta estava aberta: recomeçar
		return c.Reply(ctx, Reply{Text: accountError(err).Error() + " Comece de novo em /contas."})
	}
	if err != nil {
		return accountError(err)
	}
	r := h.menu(a)
	r.Text = "✅ Cartão criado\n" + r.Text
	return c.Reply(ctx, r)
}

func (h *accountHandlers) replyRename(ctx context.Context, c *Ctx, in Input) error {
	a, err := h.l.RenameAccount(ctx, in.TargetID, c.Text)
	if errors.Is(err, app.ErrNotFound) {
		return c.Reply(ctx, Reply{Text: "Essa conta não existe mais. Veja /contas."})
	}
	if err != nil {
		return accountError(err)
	}
	return c.Reply(ctx, Reply{Text: fmt.Sprintf("✏️ Renomeada para <b>%s</b> · use <code>@%s</code>", html.EscapeString(a.Name), a.Tag)})
}

func (h *accountHandlers) replyBalance(ctx context.Context, c *Ctx, in Input) error {
	cents, err := parseSigned(c.Text)
	if err != nil {
		return err
	}
	a, err := h.l.SetInitialBalance(ctx, in.TargetID, cents)
	if errors.Is(err, app.ErrNotFound) {
		return c.Reply(ctx, Reply{Text: "Essa conta não existe mais. Veja /contas."})
	}
	if err != nil {
		return err
	}
	return c.Reply(ctx, Reply{Text: fmt.Sprintf("💰 Saldo inicial de <b>%s</b>: %s. Veja o /saldo.", html.EscapeString(a.Name), money.Format(a.InitialCents))})
}

// parseSigned aceita 0 e valores negativos ("-150,00").
func parseSigned(text string) (int64, error) {
	t := strings.TrimSpace(text)
	neg := strings.HasPrefix(t, "-")
	t = strings.TrimSpace(strings.TrimPrefix(t, "-"))
	if t == "0" || t == "0,00" {
		return 0, nil
	}
	cents, err := money.Parse(t)
	if err != nil {
		return 0, Userf("Não entendi o valor <code>%s</code>. Exemplos: 0 · 1.500,00 · -200", html.EscapeString(text))
	}
	if neg {
		cents = -cents
	}
	return cents, nil
}

// ---- /transferir ----

// transfer: /transferir <valor> [de] <origem> [para] <destino> [descrição]
func (h *accountHandlers) transfer(ctx context.Context, c *Ctx) error {
	tokens := strings.Fields(c.Args)
	usage := Userf("Uso: <code>%s</code> (valor, origem, destino). Veja as contas em /contas.", usageTransfer)
	if len(tokens) == 0 {
		return usage
	}
	if strings.EqualFold(tokens[0], "R$") && len(tokens) > 1 {
		tokens = append([]string{"R$" + tokens[1]}, tokens[2:]...)
	}
	cents, err := money.Parse(tokens[0])
	if err != nil {
		return amountError(tokens[0], err, usageTransfer)
	}
	var refs, rest []string
	for _, tok := range tokens[1:] {
		if len(refs) < 2 {
			switch strings.ToLower(tok) {
			case "de", "do", "da", "para", "pra", "pro", "->", "→":
				continue
			}
			refs = append(refs, tok)
			continue
		}
		rest = append(rest, tok)
	}
	if len(refs) < 2 {
		return usage
	}
	v, err := h.l.Transfer(ctx, cents, refs[0], refs[1], strings.Join(rest, " "))
	if err != nil {
		return ledgerError(err)
	}
	return c.Reply(ctx, Reply{
		Text:    "✅ <b>Transferência registrada</b>\n" + h.h.card(v),
		Buttons: [][]Button{{{Text: "↩️ Desfazer", Data: "desfazer:" + strconv.FormatInt(v.ID, 10)}}},
	})
}

// accountError traduz erros de contas em mensagens ao usuário.
func accountError(err error) error {
	var nf *app.AccountNotFoundError
	var exists *app.AccountExistsError
	switch {
	case errors.As(err, &nf):
		tags := make([]string, len(nf.Options))
		for i, o := range nf.Options {
			tags[i] = "@" + app.Tag(o)
		}
		return Userf("Não achei a conta <code>@%s</code>. Suas contas: %s", html.EscapeString(nf.Ref), html.EscapeString(strings.Join(tags, " ")))
	case errors.As(err, &exists):
		return Userf("Já existe a conta <b>%s</b>. Escolha outro nome.", html.EscapeString(exists.Name))
	case errors.Is(err, app.ErrAccountName):
		return Userf("O nome precisa ter letras ou números e até %d caracteres.", app.MaxAccountNameLen)
	case errors.Is(err, app.ErrCardDays):
		return Userf("Os dias precisam estar entre 1 e 31, ex.: <code>5 12</code>.")
	case errors.Is(err, app.ErrNotCard):
		return Userf("Essa conta não é um cartão de crédito.")
	case errors.Is(err, app.ErrSameAccount):
		return Userf("Origem e destino são a mesma conta.")
	case errors.Is(err, app.ErrDefaultAccount):
		return Userf("A conta padrão não pode ser arquivada. Torne outra conta padrão antes.")
	case errors.Is(err, app.ErrNotFound):
		return Userf("Essa conta não existe mais.")
	}
	return err
}
