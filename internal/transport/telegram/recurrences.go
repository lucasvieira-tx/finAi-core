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

const (
	usageRecurring  = "/recorrente 1500 aluguel #aluguel todo dia 5"
	usageRecurrings = "/recorrentes"
	recPrefix       = "rec"
	recPause        = "pause"
	recResume       = "resume"
	recDel          = "del"
	recDelOK        = "delok"
	recList         = "list"
)

const recurringHelp = "Use <code>/recorrente [receita] valor descrição [#categoria] [@conta] [quando]</code>.\n" +
	"Quando: <i>todo dia 5</i> · <i>toda segunda</i> · <i>toda semana</i> · <i>todo ano 15/03</i> " +
	"(sem nada, todo mês no dia de hoje).\nEx.: <code>" + usageRecurring + "</code> · " +
	"<code>/recorrente receita 5000 salário todo dia 5</code>"

func registerRecurrences(d *Dispatcher, h *ledgerHandlers) {
	d.HandleCommand(Command{Name: "recorrente", Description: "Cadastra um lançamento que se repete", Usage: usageRecurring, Handler: h.addRecurring})
	d.HandleCommand(Command{Name: "recorrentes", Description: "Lista, pausa ou exclui recorrências", Usage: usageRecurrings, Handler: h.recurrings})
	d.HandleCallback(recPrefix, h.recurringCallback)
}

// parseRecurringArgs lê "[receita] valor descrição [#cat] [@conta] [quando]". As #tags e @contas
// podem vir em qualquer lugar; a regra de repetição fica no fim do resto.
func parseRecurringArgs(args string, now time.Time, loc *time.Location) (app.NewRecurrence, error) {
	words := strings.Fields(args)
	in := app.NewRecurrence{Kind: app.KindExpense}
	if len(words) > 0 && strings.EqualFold(words[0], "receita") {
		in.Kind = app.KindIncome
		words = words[1:]
	}
	if len(words) == 0 {
		return in, Userf("%s", recurringHelp)
	}
	var plain, meta []string
	for _, w := range words {
		if len(w) > 1 && (w[0] == '#' || w[0] == '@') {
			meta = append(meta, w)
		} else {
			plain = append(plain, w)
		}
	}
	s, rest, err := app.ParseSchedule(strings.Join(plain, " "), now, loc)
	if err != nil {
		return in, Userf("Não entendi quando se repete. %s", recurringHelp)
	}
	a, err := parseAddArgs(strings.Join(append(strings.Fields(rest), meta...), " "), usageRecurring)
	if err != nil {
		return in, err
	}
	if a.n != 0 {
		return in, Userf("Recorrência não tem parcelas: para parcelar, use <code>/gasto 3000 tv 10x</code>.")
	}
	if strings.TrimSpace(a.desc) == "" {
		return in, Userf("Faltou a descrição. %s", recurringHelp)
	}
	in.AmountCents, in.Description, in.CategoryTag, in.AccountRef, in.Schedule = a.cents, a.desc, a.tag, a.acc, s
	return in, nil
}

func (h *ledgerHandlers) addRecurring(ctx context.Context, c *Ctx) error {
	in, err := parseRecurringArgs(c.Args, h.now(), h.loc)
	if err != nil {
		return err
	}
	r, err := h.l.CreateRecurrence(ctx, in)
	if err != nil {
		return recurringError(err)
	}
	return c.Reply(ctx, Reply{Text: "🔁 <b>Recorrência criada</b>\n" + recurringLine(r) +
		"\n\nNo dia eu mando o lançamento para você confirmar. Veja todas em /recorrentes."})
}

func recurringError(err error) error {
	switch {
	case errors.Is(err, app.ErrRecurrenceNoDesc):
		return Userf("Faltou a descrição. %s", recurringHelp)
	case errors.Is(err, app.ErrSchedule):
		return Userf("Não entendi quando se repete. %s", recurringHelp)
	case errors.Is(err, app.ErrNotFound):
		return Userf("Essa recorrência não existe mais. Veja /recorrentes.")
	}
	return ledgerError(err)
}

func kindIcon(k app.Kind) string {
	if k == app.KindIncome {
		return "💰"
	}
	return "💸"
}

// recurringLine: "💸 <b>Aluguel</b> · R$ 1.500,00\n   todo dia 5 · Moradia › Aluguel · @Nubank · próxima 05/01".
func recurringLine(r app.Recurrence) string {
	next := "próxima " + r.NextOn.Format("02/01/2006")
	if r.Paused {
		next = "⏸️ pausada"
	}
	return fmt.Sprintf("%s <b>%s</b> · %s\n   %s · %s · @%s · %s", kindIcon(r.Kind), html.EscapeString(r.Description),
		money.Format(r.AmountCents), r.Schedule.Label(), html.EscapeString(r.Category), html.EscapeString(r.Account), next)
}

func (h *ledgerHandlers) recurrings(ctx context.Context, c *Ctx) error {
	r, err := h.recurringList(ctx)
	if err != nil {
		return err
	}
	return c.Reply(ctx, r)
}

func recData(act string, id int64) string {
	return recPrefix + ":" + act + ":" + strconv.FormatInt(id, 10)
}

func (h *ledgerHandlers) recurringList(ctx context.Context) (Reply, error) {
	all, err := h.l.Recurrences(ctx)
	if err != nil {
		return Reply{}, err
	}
	if len(all) == 0 {
		return Reply{Text: "🔁 Nenhuma recorrência ainda.\n\n" + recurringHelp}, nil
	}
	var b strings.Builder
	b.WriteString("🔁 <b>Recorrências</b>")
	var rows [][]Button
	for i, r := range all {
		fmt.Fprintf(&b, "\n\n%d. %s", i+1, recurringLine(r))
		n := strconv.Itoa(i + 1)
		toggle := Button{Text: "⏸️ " + n, Data: recData(recPause, r.ID)}
		if r.Paused {
			toggle = Button{Text: "▶️ " + n, Data: recData(recResume, r.ID)}
		}
		rows = append(rows, []Button{toggle, {Text: "🗑️ " + n, Data: recData(recDel, r.ID)}})
	}
	return Reply{Text: b.String(), Buttons: rows}, nil
}

func (h *ledgerHandlers) recurringCallback(ctx context.Context, c *Ctx) error {
	parts := strings.Split(strings.TrimPrefix(c.CallbackData, recPrefix+":"), ":")
	if len(parts) != 2 {
		return Userf("Este botão não está mais disponível.")
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return Userf("Este botão não está mais disponível.")
	}
	var note string
	switch parts[0] {
	case recPause:
		if _, err := h.l.PauseRecurrence(ctx, id); err != nil {
			return recurringError(err)
		}
		note = "Pausada"
	case recResume:
		r, err := h.l.ResumeRecurrence(ctx, id)
		if err != nil {
			return recurringError(err)
		}
		note = "Retomada: próxima em " + r.NextOn.Format("02/01")
	case recDel:
		r, err := h.l.Recurrence(ctx, id)
		if err != nil {
			return recurringError(err)
		}
		return c.Edit(ctx, Reply{
			Text:    "🗑️ <b>Excluir esta recorrência?</b>\n" + recurringLine(r) + "\n\nOs lançamentos que ela já gerou continuam no extrato.",
			Buttons: [][]Button{{{Text: "🗑️ Excluir", Data: recData(recDelOK, id)}, {Text: "↩️ Voltar", Data: recData(recList, 0)}}},
		})
	case recDelOK:
		if err := h.l.DeleteRecurrence(ctx, id); err != nil {
			return recurringError(err)
		}
		note = "Excluída"
	case recList:
	default:
		return Userf("Este botão não está mais disponível.")
	}
	r, err := h.recurringList(ctx)
	if err != nil {
		return err
	}
	if err := c.Edit(ctx, r); err != nil {
		return err
	}
	if note != "" {
		return c.Answer(ctx, note)
	}
	return nil
}

// RecurringJob é o job "recurrences" do agendador: gera os pendentes das recorrências que
// venceram e manda um cartão "Foi pago?" para cada um.
func RecurringJob(d *Dispatcher, l Ledger, loc *time.Location, now func() time.Time) func(context.Context, time.Time) error {
	if now == nil {
		now = time.Now
	}
	h := &freeTextHandlers{ledgerHandlers: ledgerHandlers{l: l, loc: loc, now: now}}
	return func(ctx context.Context, _ time.Time) error {
		runs, err := l.RunRecurrences(ctx)
		errs := []error{err}
		for _, run := range runs {
			if run.Skipped > 0 {
				msg := fmt.Sprintf("⏭️ <b>%s</b>: %d ocorrência(s) mais antiga(s) ficaram de fora (o bot passou um tempo parado). "+
					"Se precisar, lance à parte.", html.EscapeString(run.Description), run.Skipped)
				errs = append(errs, d.Notify(ctx, Reply{Text: msg}))
			}
			for _, v := range run.Txs {
				r, err := h.pendingReply(ctx, v)
				if err == nil {
					err = d.Notify(ctx, r)
				}
				errs = append(errs, err)
			}
		}
		return errors.Join(errs...)
	}
}

// recurringHeader é o título do cartão de um pendente gerado por recorrência.
func (h *ledgerHandlers) recurringHeader(v app.TxView) string {
	today := h.now().In(h.loc)
	at := v.OccurredAt.In(h.loc)
	when := "hoje"
	if y, m, d := at.Date(); y != today.Year() || m != today.Month() || d != today.Day() {
		when = "em " + at.Format("02/01")
	}
	if v.Kind == app.KindIncome {
		if when == "hoje" {
			return "🔁 <b>Cai hoje. Recebeu?</b>\n"
		}
		return "🔁 <b>Caiu " + when + ". Recebeu?</b>\n"
	}
	if when == "hoje" {
		return "🔁 <b>Vence hoje. Foi pago?</b>\n"
	}
	return "🔁 <b>Venceu " + when + ". Foi pago?</b>\n"
}
