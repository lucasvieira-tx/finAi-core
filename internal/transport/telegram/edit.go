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

// Botões da edição de lançamento confirmado: "ed:<ação>:<id>[:<escopo>[:<arg>]]". O escopo é
// "1" (só este lançamento ou parcela) ou "n" (esta parcela e as próximas).
const (
	edPrefix  = "ed"
	edMenu    = "m"     // menu (sem escopo: pergunta o escopo, se for parcela)
	edDone    = "x"     // volta ao cartão do lançamento
	edAmount  = "v"     // pergunta o valor
	edDesc    = "d"     // pergunta a descrição
	edDate    = "dt"    // pergunta a data
	edCats    = "c"     // categorias raiz
	edRoot    = "cr"    // subcategorias de uma raiz
	edSetCat  = "cs"    // escolhe a categoria
	edAccs    = "a"     // contas
	edSetAcc  = "as"    // escolhe a conta
	edDel     = "del"   // pede confirmação da exclusão
	edDelOK   = "delok" // exclui
	edPick    = "pick"  // escolha numerada no /extrato: "ed:pick:<página>"
	scopeOne  = "1"
	scopeNext = "n"

	inputEdAmount = "ed_amount" // TargetID = lançamento, Payload = escopo
	inputEdDesc   = "ed_desc"
	inputEdDate   = "ed_date"
)

type editHandlers struct {
	*ledgerHandlers
}

func registerEdit(d *Dispatcher, lh *ledgerHandlers) {
	h := &editHandlers{lh}
	d.HandleCallback(edPrefix, h.callback)
	d.HandleReply(inputEdAmount, h.replyAmount)
	d.HandleReply(inputEdDesc, h.replyDesc)
	d.HandleReply(inputEdDate, h.replyDate)
}

func edData(parts ...string) string { return edPrefix + ":" + strings.Join(parts, ":") }

// doneButtons são os botões do lançamento confirmado.
func doneButtons(v app.TxView) [][]Button {
	ids := strconv.FormatInt(v.ID, 10)
	rows := [][]Button{{{Text: "↩️ Desfazer", Data: "desfazer:" + ids}, {Text: "✏️ Editar", Data: edData(edMenu, ids)}}}
	if v.HasAttachment {
		rows = append(rows, []Button{attachmentButton(v.ID)})
	}
	return rows
}

func (h *editHandlers) callback(ctx context.Context, c *Ctx) error {
	parts := strings.Split(strings.TrimPrefix(c.CallbackData, edPrefix+":"), ":")
	if len(parts) < 2 {
		return Userf(MsgStaleButton)
	}
	if parts[0] == edPick {
		q, ok := h.parseStmtQuery(c, strings.TrimPrefix(c.CallbackData, edData(edPick, "")))
		if !ok {
			return Userf(MsgStaleButton)
		}
		return h.pick(ctx, c, q)
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return Userf(MsgStaleButton)
	}
	v, err := h.l.Get(ctx, id)
	if err != nil {
		return editError(err)
	}
	if v.Pending() {
		return editError(app.ErrEditPending)
	}
	v.GroupTotalCents = 0 // na edição, o cartão mostra a parcela: "R$ 300,00 (2/10)"

	if parts[0] == edDone {
		return c.Edit(ctx, Reply{Text: "✅ <b>Lançamento</b>\n" + h.card(v), Buttons: doneButtons(v)})
	}
	if len(parts) < 3 {
		if parts[0] == edMenu && v.Installment() {
			return c.Edit(ctx, h.scopeReply(v))
		}
		parts = append(parts, scopeOne)
	}
	scope := parts[2]
	if scope != scopeOne && scope != scopeNext {
		return Userf(MsgStaleButton)
	}
	var arg int64
	if len(parts) > 3 {
		if arg, err = strconv.ParseInt(parts[3], 10, 64); err != nil {
			return Userf(MsgStaleButton)
		}
	}
	ids := strconv.FormatInt(id, 10)
	what := scopeText(v, scope)

	switch parts[0] {
	case edMenu:
		r, err := h.menuReply(ctx, v, scope, "")
		if err != nil {
			return err
		}
		return c.Edit(ctx, r)
	case edAmount:
		return c.Ask(ctx, Reply{Text: fmt.Sprintf("💰 Novo valor %s (agora %s):", what, money.Format(v.AmountCents)), Placeholder: "ex.: 45,90"},
			Input{Action: inputEdAmount, TargetID: id, Payload: scope})
	case edDesc:
		return c.Ask(ctx, Reply{Text: fmt.Sprintf("📝 Nova descrição %s (mande <code>-</code> para apagar):", what), Placeholder: "descrição"},
			Input{Action: inputEdDesc, TargetID: id, Payload: scope})
	case edDate:
		return c.Ask(ctx, Reply{Text: fmt.Sprintf("📅 Nova data %s: <code>hoje</code>, <code>ontem</code>, <code>15/12</code> ou <code>15/12/2025</code>", what), Placeholder: "dd/mm"},
			Input{Action: inputEdDate, TargetID: id, Payload: scope})
	case edCats, edRoot:
		return h.pickCategory(ctx, c, v, scope, arg)
	case edSetCat:
		return h.apply(ctx, c, id, scope, app.Change{CategoryID: arg}, "Categoria alterada")
	case edAccs:
		return h.pickAccount(ctx, c, v, scope)
	case edSetAcc:
		return h.apply(ctx, c, id, scope, app.Change{AccountID: arg}, "Conta alterada")
	case edDel:
		return c.Edit(ctx, Reply{
			Text: fmt.Sprintf("🗑️ Excluir %s?\n%s", what, h.card(v)),
			Buttons: [][]Button{{
				{Text: "🗑️ Sim, excluir", Data: edData(edDelOK, ids, scope)},
				{Text: "◀️ Voltar", Data: edData(edMenu, ids, scope)},
			}},
		})
	case edDelOK:
		if err := h.l.DeleteConfirmed(ctx, id, scope == scopeNext); err != nil {
			return editError(err)
		}
		if err := c.Edit(ctx, Reply{Text: "🗑️ <b>Excluído</b> (" + what + ")\n<s>" + h.card(v) + "</s>"}); err != nil {
			return err
		}
		return c.Answer(ctx, "Excluído")
	}
	return Userf(MsgStaleButton)
}

// scopeText: "deste lançamento", "só desta parcela", "desta parcela e das próximas".
func scopeText(v app.TxView, scope string) string {
	switch {
	case !v.Installment():
		return "deste lançamento"
	case scope == scopeNext && v.InstallmentN < v.InstallmentTotal:
		return "desta parcela e das próximas"
	}
	return "só desta parcela"
}

func (h *editHandlers) scopeReply(v app.TxView) Reply {
	ids := strconv.FormatInt(v.ID, 10)
	row := []Button{{Text: "Só esta parcela", Data: edData(edMenu, ids, scopeOne)}}
	if v.InstallmentN < v.InstallmentTotal {
		row = append(row, Button{Text: "Esta e as próximas", Data: edData(edMenu, ids, scopeNext)})
	}
	return Reply{
		Text:    fmt.Sprintf("✏️ <b>Editar a parcela %d de %d</b>\n%s\nA mudança vale para:", v.InstallmentN, v.InstallmentTotal, h.card(v)),
		Buttons: [][]Button{row, {{Text: "◀️ Voltar", Data: edData(edDone, ids)}}},
	}
}

// menuReply é o menu de edição; note é uma linha opcional antes do cartão ("✅ Valor alterado").
func (h *editHandlers) menuReply(ctx context.Context, v app.TxView, scope, note string) (Reply, error) {
	ids := strconv.FormatInt(v.ID, 10)
	btns := []Button{
		{Text: "💰 Valor", Data: edData(edAmount, ids, scope)},
		{Text: "📝 Descrição", Data: edData(edDesc, ids, scope)},
		{Text: "📅 Data", Data: edData(edDate, ids, scope)},
	}
	if v.Kind != app.KindTransfer {
		btns = append(btns, Button{Text: "🏷️ Categoria", Data: edData(edCats, ids, scope)})
		accs, err := h.l.Accounts(ctx)
		if err != nil {
			return Reply{}, err
		}
		if len(accs) > 1 {
			btns = append(btns, Button{Text: "🏦 Conta", Data: edData(edAccs, ids, scope)})
		}
	}
	if v.HasAttachment {
		btns = append(btns, attachmentButton(v.ID))
	}
	btns = append(btns, Button{Text: "🗑️ Excluir", Data: edData(edDel, ids, scope)})
	rows := grid2(btns)
	rows = append(rows, []Button{{Text: "✅ Pronto", Data: edData(edDone, ids)}})
	text := fmt.Sprintf("✏️ <b>Editar %s</b>\n%s", scopeText(v, scope), h.card(v))
	if note != "" {
		text = note + "\n" + text
	}
	return Reply{Text: text, Buttons: rows}, nil
}

// apply grava a mudança de um botão e volta ao menu.
func (h *editHandlers) apply(ctx context.Context, c *Ctx, id int64, scope string, ch app.Change, msg string) error {
	v, err := h.l.Edit(ctx, id, scope == scopeNext, ch)
	if err != nil {
		return editError(err)
	}
	v.GroupTotalCents = 0
	r, err := h.menuReply(ctx, v, scope, "")
	if err != nil {
		return err
	}
	if err := c.Edit(ctx, r); err != nil {
		return err
	}
	if err := c.Answer(ctx, msg); err != nil {
		return err
	}
	h.sendBudgetAlerts(ctx, c, v.ID)
	return nil
}

// applyReply grava a mudança de uma resposta e manda o menu de novo, numa mensagem nova.
func (h *editHandlers) applyReply(ctx context.Context, c *Ctx, in Input, ch app.Change, note string) error {
	v, err := h.l.Edit(ctx, in.TargetID, in.Payload == scopeNext, ch)
	if errors.Is(err, app.ErrNotFound) || errors.Is(err, app.ErrEditPending) {
		return c.Reply(ctx, Reply{Text: "Esse lançamento foi excluído ou não pode mais ser editado. Veja o /extrato."})
	}
	if err != nil {
		return editError(err)
	}
	v.GroupTotalCents = 0
	r, err := h.menuReply(ctx, v, in.Payload, "✅ "+note)
	if err != nil {
		return err
	}
	if err := c.Reply(ctx, r); err != nil {
		return err
	}
	h.sendBudgetAlerts(ctx, c, v.ID)
	return nil
}

func (h *editHandlers) replyAmount(ctx context.Context, c *Ctx, in Input) error {
	text := strings.TrimSpace(c.Text)
	cents, err := money.Parse(text)
	if err != nil {
		return amountError(text, err, "45,90")
	}
	return h.applyReply(ctx, c, in, app.Change{AmountCents: cents}, "Valor alterado")
}

func (h *editHandlers) replyDesc(ctx context.Context, c *Ctx, in Input) error {
	desc := strings.TrimSpace(c.Text)
	if desc == "-" {
		desc = ""
	}
	return h.applyReply(ctx, c, in, app.Change{Description: &desc}, "Descrição alterada")
}

func (h *editHandlers) replyDate(ctx context.Context, c *Ctx, in Input) error {
	day, err := parseDay(c.Text, h.now(), h.loc)
	if err != nil {
		return err
	}
	return h.applyReply(ctx, c, in, app.Change{Date: day}, "Data alterada")
}

var dayRe = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})(?:/(\d{2}|\d{4}))?$`)

// parseDay entende "hoje", "ontem", "anteontem", "15/12", "15/12/25" e "15/12/2025". Sem o ano,
// vale o ano atual, ou o anterior se a data ainda não chegou ("28/12" em janeiro).
func parseDay(text string, now time.Time, loc *time.Location) (time.Time, error) {
	t := strings.ToLower(strings.TrimSpace(text))
	today := now.In(loc)
	y, m, d := today.Date()
	switch t {
	case "hoje":
		return time.Date(y, m, d, 0, 0, 0, 0, loc), nil
	case "ontem":
		return time.Date(y, m, d-1, 0, 0, 0, 0, loc), nil
	case "anteontem":
		return time.Date(y, m, d-2, 0, 0, 0, 0, loc), nil
	}
	mt := dayRe.FindStringSubmatch(t)
	bad := Userf("Não entendi a data <code>%s</code>. Exemplos: hoje · ontem · 15/12 · 15/12/2025", html.EscapeString(text))
	if mt == nil {
		return time.Time{}, bad
	}
	dd, _ := strconv.Atoi(mt[1])
	mm, _ := strconv.Atoi(mt[2])
	yy := y
	if mt[3] != "" {
		yy, _ = strconv.Atoi(mt[3])
		if yy < 100 {
			yy += 2000
		}
	}
	out := time.Date(yy, time.Month(mm), dd, 0, 0, 0, 0, loc)
	if out.Day() != dd || int(out.Month()) != mm { // 31/02, 00/13…
		return time.Time{}, bad
	}
	if mt[3] == "" && out.After(time.Date(y, m, d, 0, 0, 0, 0, loc)) {
		out = out.AddDate(-1, 0, 0)
	}
	return out, nil
}

// pickCategory mostra as categorias raiz (root = 0) ou as subcategorias de root.
func (h *editHandlers) pickCategory(ctx context.Context, c *Ctx, v app.TxView, scope string, root int64) error {
	if v.Kind == app.KindTransfer {
		return editError(app.ErrEditTransfer)
	}
	cats, err := h.l.Categories(ctx, v.Kind)
	if err != nil {
		return err
	}
	ids := strconv.FormatInt(v.ID, 10)
	set := func(id int64) string { return edData(edSetCat, ids, scope, strconv.FormatInt(id, 10)) }
	open := func(id int64) string { return edData(edRoot, ids, scope, strconv.FormatInt(id, 10)) }
	var btns []Button
	back := edData(edMenu, ids, scope)
	title := "🏷️ <b>Escolha a categoria</b>"
	if root == 0 {
		btns = categoryRootButtons(cats, v.CategoryID, open, set)
	} else {
		var name string
		btns, name = categoryChildButtons(cats, v.CategoryID, root, set)
		if name == "" {
			return Userf("Essa categoria não está mais disponível.")
		}
		back = edData(edCats, ids, scope)
		title = "🏷️ <b>" + html.EscapeString(name) + "</b>"
	}
	rows := grid2(btns)
	rows = append(rows, []Button{{Text: "◀️ Voltar", Data: back}})
	return c.Edit(ctx, Reply{Text: title + "\n" + h.card(v), Buttons: rows})
}

func (h *editHandlers) pickAccount(ctx context.Context, c *Ctx, v app.TxView, scope string) error {
	if v.Kind == app.KindTransfer {
		return editError(app.ErrEditTransfer)
	}
	accs, err := h.l.Accounts(ctx)
	if err != nil {
		return err
	}
	ids := strconv.FormatInt(v.ID, 10)
	var btns []Button
	for _, a := range accs {
		btns = append(btns, Button{Text: mark(a.ID == v.AccountID) + typeEmoji(a.Type) + " " + a.Name, Data: edData(edSetAcc, ids, scope, strconv.FormatInt(a.ID, 10))})
	}
	rows := grid2(btns)
	rows = append(rows, []Button{{Text: "◀️ Voltar", Data: edData(edMenu, ids, scope)}})
	return c.Edit(ctx, Reply{Text: "🏦 <b>Escolha a conta</b>\n" + h.card(v), Buttons: rows})
}

// pick mostra a página do extrato com um botão por lançamento (o número da linha).
func (h *editHandlers) pick(ctx context.Context, c *Ctx, q stmtQuery) error {
	r, txs, err := h.statementView(ctx, q)
	if err != nil {
		return err
	}
	if len(txs) == 0 {
		return Userf("Não há lançamentos nesta página.")
	}
	var btns []Button
	for i, t := range txs {
		btns = append(btns, Button{Text: "✏️ " + strconv.Itoa(i+1), Data: edData(edMenu, strconv.FormatInt(t.ID, 10))})
	}
	var rows [][]Button
	for i := 0; i < len(btns); i += 5 {
		rows = append(rows, btns[i:min(i+5, len(btns))])
	}
	rows = append(rows, []Button{{Text: "◀️ Voltar", Data: "extrato:" + strconv.Itoa(q.page) + q.suffix()}})
	r.Text += "\n\nQual lançamento você quer editar ou excluir?"
	r.Buttons = rows
	return c.Edit(ctx, r)
}

func editError(err error) error {
	switch {
	case errors.Is(err, app.ErrNotFound):
		return Userf("Esse lançamento foi excluído ou desfeito.")
	case errors.Is(err, app.ErrEditPending):
		return Userf("Esse lançamento ainda está pendente: use os botões do cartão de confirmação.")
	case errors.Is(err, app.ErrFutureDate):
		return Userf("A data não pode ser no futuro (só parcelas podem).")
	case errors.Is(err, app.ErrDateRange):
		return Userf("Essa data está longe demais. Use uma data a partir de 2000 e até 5 anos à frente.")
	case errors.Is(err, app.ErrDescTooLong):
		return Userf("A descrição pode ter no máximo %d caracteres.", app.MaxDescriptionLen)
	case errors.Is(err, app.ErrWrongCategory):
		return Userf("Essa categoria não está mais disponível.")
	case errors.Is(err, app.ErrAccountGone):
		return Userf("Essa conta não existe mais.")
	case errors.Is(err, app.ErrEditTransfer):
		return Userf("Transferência não tem categoria nem troca de conta. Exclua e faça de novo com /transferir.")
	case errors.Is(err, app.ErrAmount):
		return Userf("Esse valor não vale (máximo %s).", money.Format(money.MaxCents))
	}
	return err
}
