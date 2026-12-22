package telegram

import (
	"context"
	"errors"
	"fmt"
	"html"
	"slices"
	"strconv"
	"strings"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
	"github.com/lucasvieira-tx/finAi-core/internal/domain/money"
)

// Transferências entre as suas contas e ajuste do saldo pelo extrato (ADR 0017 §7).

const (
	impTransfers = "tr"    // imp:tr:<id>
	impTrAccept  = "tra"   // imp:tra:<id>:<tx>   (com a conta sugerida, ou abre a escolha)
	impTrPick    = "trp"   // imp:trp:<id>:<tx>:<conta>
	impTrAll     = "trall" // imp:trall:<id>
	impTrRevert  = "trr"   // imp:trr:<id>:<tx>
	impBalance   = "bal"   // imp:bal:<id>
	impNoBalance = "nobal" // imp:nobal:<id>
	maxTransfers = 20      // linhas mostradas por tela
)

// ImportAccounts são as transferências e o saldo (implementados por *app.Importer).
type ImportAccounts interface {
	Transfers(ctx context.Context, id int64) ([]app.TransferSuggestion, []app.ImportTransfer, error)
	AcceptTransfer(ctx context.Context, id, txID, other int64) error
	AcceptTransfers(ctx context.Context, id int64) (int, error)
	RevertTransfer(ctx context.Context, id, txID int64) error
	BalanceCheck(ctx context.Context, id int64) (app.BalanceCheck, bool, error)
	AdjustBalance(ctx context.Context, id int64) (app.BalanceCheck, error)
}

func (h *importHandlers) isAccountsAction(act string) bool {
	switch act {
	case impTransfers, impTrAccept, impTrPick, impTrAll, impTrRevert, impBalance, impNoBalance:
		return true
	}
	return false
}

func (h *importHandlers) accountsCallback(ctx context.Context, c *Ctx, act string, parts []string) error {
	n, ok := ints(parts)
	want := map[string]int{impTransfers: 1, impTrAccept: 2, impTrPick: 3, impTrAll: 1, impTrRevert: 2, impBalance: 1, impNoBalance: 1}[act]
	if !ok || len(n) != want {
		return errStaleButton
	}
	id := n[0]
	switch act {
	case impTransfers:
		return h.showTransfers(ctx, c, id)
	case impTrAccept:
		sugs, _, err := h.ac.Transfers(ctx, id)
		if err != nil {
			return transferError(err, h.opt)
		}
		i := slices.IndexFunc(sugs, func(s app.TransferSuggestion) bool { return s.TxID == n[1] })
		if i < 0 {
			return transferError(app.ErrTransferGone, h.opt)
		}
		if sugs[i].AccountID == 0 {
			return h.pickTransferAccount(ctx, c, id, sugs[i])
		}
		return h.acceptTransfer(ctx, c, id, n[1], sugs[i].AccountID)
	case impTrPick:
		return h.acceptTransfer(ctx, c, id, n[1], n[2])
	case impTrAll:
		count, err := h.ac.AcceptTransfers(ctx, id)
		if err != nil {
			return transferError(err, h.opt)
		}
		if err := h.showTransfers(ctx, c, id); err != nil {
			return err
		}
		return c.Answer(ctx, countOf(count, "transferência aceita", "transferências aceitas"))
	case impTrRevert:
		if err := h.ac.RevertTransfer(ctx, id, n[1]); err != nil {
			return transferError(err, h.opt)
		}
		if err := h.showTransfers(ctx, c, id); err != nil {
			return err
		}
		return c.Answer(ctx, "Voltou a ser despesa ou receita")
	case impBalance:
		b, err := h.ac.AdjustBalance(ctx, id)
		if errors.Is(err, app.ErrBalanceMatches) {
			return c.Edit(ctx, Reply{Text: "💰 O saldo já bate com o extrato."})
		}
		if err != nil {
			return transferError(err, h.opt)
		}
		return c.Edit(ctx, Reply{Text: fmt.Sprintf("💰 <b>Saldo inicial de %s ajustado</b> para %s.\nO saldo em %s agora é %s, igual ao extrato. Veja o /saldo.",
			html.EscapeString(b.AccountName), money.Format(b.Initial), b.On.Format("02/01/2006"), money.Format(b.Statement))})
	case impNoBalance:
		return c.Edit(ctx, Reply{Text: "Ok, o saldo inicial ficou como estava. Dá para mudar depois em /contas."})
	}
	return errStaleButton
}

func transferError(err error, opt ImportOptions) error {
	switch {
	case errors.Is(err, app.ErrTransferGone):
		return Userf("Essa linha não está mais disponível como transferência.")
	case errors.Is(err, app.ErrSameAccount):
		return Userf("Escolha outra conta: a transferência sai de uma e entra em outra.")
	case errors.Is(err, app.ErrNoClosing):
		return Userf("Esse extrato não tem saldo final para comparar.")
	}
	return reviewError(err, opt)
}

func (h *importHandlers) acceptTransfer(ctx context.Context, c *Ctx, id, tx, other int64) error {
	if err := h.ac.AcceptTransfer(ctx, id, tx, other); err != nil {
		return transferError(err, h.opt)
	}
	if err := h.showTransfers(ctx, c, id); err != nil {
		return err
	}
	return c.Answer(ctx, "Virou transferência")
}

func (h *importHandlers) pickTransferAccount(ctx context.Context, c *Ctx, id int64, s app.TransferSuggestion) error {
	accs, err := h.l.Accounts(ctx)
	if err != nil {
		return err
	}
	sum, err := h.im.Summary(ctx, id)
	if err != nil {
		return importError(err, h.opt)
	}
	var btns []Button
	for _, a := range accs {
		if a.Name == sum.AccountName {
			continue
		}
		btns = append(btns, Button{Text: "@" + a.Tag, Data: impData(impTrPick, itoa(id), itoa(s.TxID), itoa(a.ID))})
	}
	if len(btns) == 0 {
		return Userf("Você só tem uma conta. Crie a outra em /contas.")
	}
	dir := "Para qual conta foi"
	if s.Kind == app.KindIncome {
		dir = "De qual conta veio"
	}
	rows := grid2(btns)
	rows = append(rows, []Button{{Text: "◀️ Voltar", Data: impID(impTransfers, id)}})
	return c.Edit(ctx, Reply{Text: fmt.Sprintf("🔄 %s · %s · %s\n<b>%s?</b>", s.Day.Format("02/01"), money.Format(s.AmountCents),
		html.EscapeString(s.Description), dir), Buttons: rows})
}

func (h *importHandlers) showTransfers(ctx context.Context, c *Ctx, id int64) error {
	sugs, accepted, err := h.ac.Transfers(ctx, id)
	if err != nil {
		return transferError(err, h.opt)
	}
	var b strings.Builder
	b.WriteString("🔄 <b>Transferências entre suas contas</b>\n")
	var rows [][]Button
	if len(sugs) > 0 {
		b.WriteString("\n<b>Parecem transferências</b> (toque para aceitar; o outro lado que já estava no bot é reaproveitado):")
		var btns []Button
		withAccount := 0
		for i, s := range sugs {
			if i == maxTransfers {
				fmt.Fprintf(&b, "\n… e mais %d", len(sugs)-maxTransfers)
				break
			}
			arrow := "→"
			if s.Kind == app.KindIncome {
				arrow = "←"
			}
			other := "escolher a conta"
			if s.AccountID != 0 {
				other = "@" + app.Tag(s.AccountName)
				withAccount++
			}
			fmt.Fprintf(&b, "\n%d. %s · %s · %s %s %s (%s)", i+1, s.Day.Format("02/01"), money.Format(s.AmountCents),
				html.EscapeString(s.Description), arrow, html.EscapeString(other), html.EscapeString(s.Reason))
			btns = append(btns, Button{Text: "🔄 " + strconv.Itoa(i+1), Data: impData(impTrAccept, itoa(id), itoa(s.TxID))})
		}
		for i := 0; i < len(btns); i += 4 {
			rows = append(rows, btns[i:min(i+4, len(btns))])
		}
		if withAccount > 1 {
			rows = append(rows, []Button{{Text: fmt.Sprintf("🔄 Aceitar as %d com conta", withAccount), Data: impID(impTrAll, id)}})
		}
	}
	if len(accepted) > 0 {
		b.WriteString("\n\n<b>Já são transferências:</b>")
		var btns []Button
		for i, t := range accepted {
			if i == maxTransfers {
				fmt.Fprintf(&b, "\n… e mais %d", len(accepted)-maxTransfers)
				break
			}
			merged := ""
			if t.Merged {
				merged = " · reaproveita o que já estava no bot"
			}
			fmt.Fprintf(&b, "\n✅ %s · %s · @%s → @%s%s", t.Day.Format("02/01"), money.Format(t.AmountCents),
				html.EscapeString(app.Tag(t.From)), html.EscapeString(app.Tag(t.To)), merged)
			btns = append(btns, Button{Text: "↩️ " + strconv.Itoa(i+1), Data: impData(impTrRevert, itoa(id), itoa(t.TxID))})
		}
		if sum, err := h.im.Summary(ctx, id); err == nil && sum.Status == "pending" {
			for i := 0; i < len(btns); i += 4 {
				rows = append(rows, btns[i:min(i+4, len(btns))])
			}
		}
	}
	if len(sugs) == 0 && len(accepted) == 0 {
		b.WriteString("\nNão achei transferências entre suas contas neste extrato.")
	}
	rows = append(rows, []Button{{Text: "◀️ Resumo", Data: impID(impShow, id)}})
	return c.Edit(ctx, Reply{Text: b.String(), Buttons: rows})
}

// balanceOffer: depois de confirmar, compara o saldo do bot com o do extrato.
func (h *importHandlers) balanceOffer(ctx context.Context, id int64) (string, [][]Button, error) {
	b, ok, err := h.ac.BalanceCheck(ctx, id)
	if err != nil || !ok {
		return "", nil, err
	}
	day := b.On.Format("02/01/2006")
	if b.Diff() == 0 {
		return fmt.Sprintf("\n\n💰 O saldo em %s bate com o extrato: %s.", day, money.Format(b.Statement)), nil, nil
	}
	text := fmt.Sprintf("\n\n💰 O saldo final do extrato em %s é <b>%s</b>; no bot, <b>%s</b>.\nAjustar o saldo inicial de %s faz os dois baterem (de %s para %s).",
		day, money.Format(b.Statement), money.Format(b.Bot), html.EscapeString(b.AccountName),
		money.Format(b.Initial), money.Format(b.Initial+b.Diff()))
	return text, [][]Button{{{Text: "💰 Ajustar o saldo inicial", Data: impID(impBalance, id)}, {Text: "Agora não", Data: impID(impNoBalance, id)}}}, nil
}
