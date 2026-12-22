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
	"github.com/lucasvieira-tx/finAi-core/internal/statement"
)

// Importação de extratos em PDF (ADR 0017): PDF → prévia (nada foi para a IA) → 🤖 → resumo
// pendente → ✅ Importar tudo. O texto do extrato nunca é logado.

// Importer é o que o bot usa (implementado por *app.Importer).
type Importer interface {
	Read(ctx context.Context, f app.ImportFile) (app.ImportDraft, error)
	Draft(key string) (app.ImportDraft, error)
	SetDraftAccount(ctx context.Context, key string, accountID int64) (app.ImportDraft, error)
	DropDraft(key string)
	Categorize(ctx context.Context, key string) (app.ImportSummary, error)
	Summary(ctx context.Context, id int64) (app.ImportSummary, error)
	Confirm(ctx context.Context, id int64) (int64, error)
	Cancel(ctx context.Context, id int64) error
	Undo(ctx context.Context, id int64) (int64, error)
	Imports(ctx context.Context) ([]app.ImportInfo, error)
}

// ImportOptions configura o fluxo no bot.
type ImportOptions struct {
	OwnerNamesSet bool // IMPORT_OWNER_NAMES preenchido (senão a prévia sugere configurar)
	MaxLines      int  // para a mensagem de "linhas demais"
}

const (
	impPrefix     = "imp"
	impAccount    = "acc"  // imp:acc:<chave>:<conta>
	impEye        = "eye"  // imp:eye:<chave>
	impGo         = "go"   // imp:go:<chave>
	impDrop       = "drop" // imp:drop:<chave>
	impOK         = "ok"   // imp:ok:<id>
	impNo         = "no"   // imp:no:<id>
	impFailed     = "fail" // imp:fail:<id>
	impShow       = "show" // imp:show:<id>
	impUndo       = "undo" // imp:undo:<id>
	impUndoOK     = "undook"
	impList       = "list"
	maxFailedShow = 30
)

const importHelp = "📄 Para importar, mande o PDF do extrato (ou da fatura) como arquivo, com a conta na " +
	"legenda, ex.: <code>@inter</code>. Antes de qualquer envio para a IA, eu mostro o que vai e mascaro " +
	"seu nome, CPF, conta, cartão e os nomes em Pix."

type importHandlers struct {
	im  Importer
	rv  ImportReviewer
	ac  ImportAccounts
	l   Ledger
	loc *time.Location
	opt ImportOptions
}

// RegisterImports liga o PDF de extrato, os botões da importação e o /importacoes.
func RegisterImports(d *Dispatcher, im interface {
	Importer
	ImportReviewer
	ImportAccounts
}, l Ledger, loc *time.Location, opt ImportOptions) {
	h := &importHandlers{im: im, rv: im, ac: im, l: l, loc: loc, opt: opt}
	d.HandleMedia(MediaFile, h.file)
	d.HandleCallback(impPrefix, h.callback)
	d.HandleCommand(Command{Name: "importacoes", Description: "Importações de extrato (PDF): ver e desfazer", Handler: h.list})
}

func isPDF(m *Media) bool {
	return m.MIME == "application/pdf" || strings.HasSuffix(strings.ToLower(m.FileName), ".pdf")
}

func (h *importHandlers) file(ctx context.Context, c *Ctx) error {
	if !isPDF(c.Media) {
		return c.Reply(ctx, Reply{Text: unsupportedMedia(c.Media)})
	}
	data, err := c.Download(ctx, app.MaxImportBytes)
	if errors.Is(err, ErrFileTooLarge) {
		return importError(app.ErrImportTooBig, h.opt)
	}
	if err != nil {
		return err
	}
	d, err := h.im.Read(ctx, app.ImportFile{Data: data, Caption: c.Caption})
	if err != nil {
		return importError(err, h.opt)
	}
	if d.Account == nil {
		r, err := h.accountPicker(ctx, d)
		if err != nil {
			return err
		}
		return c.Reply(ctx, r)
	}
	return c.Reply(ctx, h.preview(d))
}

func impData(parts ...string) string {
	return impPrefix + ":" + strings.Join(parts, ":")
}

func impID(act string, id int64) string { return impData(act, strconv.FormatInt(id, 10)) }

// accountPicker pergunta de qual conta é o extrato (sem @conta na legenda).
func (h *importHandlers) accountPicker(ctx context.Context, d app.ImportDraft) (Reply, error) {
	accs, err := h.l.Accounts(ctx)
	if err != nil {
		return Reply{}, err
	}
	var rows [][]Button
	var row []Button
	for _, a := range accs {
		icon := "🏦"
		if a.IsCard() {
			icon = "💳"
		}
		row = append(row, Button{Text: icon + " " + a.Name, Data: impData(impAccount, d.Key, strconv.FormatInt(a.ID, 10))})
		if len(row) == 2 {
			rows, row = append(rows, row), nil
		}
	}
	if len(row) > 0 {
		rows = append(rows, row)
	}
	rows = append(rows, []Button{{Text: "❌ Cancelar", Data: impData(impDrop, d.Key)}})
	text := fmt.Sprintf("📄 Li o extrato: %s.\n<b>De qual conta ele é?</b>\nDa próxima vez, ponha a conta na legenda, ex.: <code>@%s</code>.",
		linesLabel(d.Statement), html.EscapeString(accs[0].Tag))
	return Reply{Text: text, Buttons: rows}, nil
}

func linesLabel(st statement.Statement) string {
	pages := "1 página"
	if st.Pages != 1 {
		pages = strconv.Itoa(st.Pages) + " páginas"
	}
	n := "1 linha de movimento"
	if len(st.Lines) != 1 {
		n = strconv.Itoa(len(st.Lines)) + " linhas de movimento"
	}
	return n + " em " + pages
}

// preview: o que foi lido e mascarado. Nada foi enviado para a IA ainda (ADR 0017 §3c).
func (h *importHandlers) preview(d app.ImportDraft) Reply {
	var b strings.Builder
	fmt.Fprintf(&b, "📄 <b>Extrato · %s</b>\n", html.EscapeString(d.Account.Name))
	fmt.Fprintf(&b, "Li %s.\n", linesLabel(d.Statement))
	if n := d.Statement.Dropped; n > 0 {
		stayed := "ficaram"
		if n == 1 {
			stayed = "ficou"
		}
		fmt.Fprintf(&b, "🚫 %s sem data nem valor (cabeçalho com nome, CPF e conta; rodapé) %s de fora.\n",
			countOf(n, "linha", "linhas"), stayed)
	}
	if m := d.Statement.Masked.Describe(); m != "" {
		fmt.Fprintf(&b, "🔒 Mascarei: %s.\n", m)
	} else {
		b.WriteString("🔒 Não achei dados pessoais nas linhas que vão para a IA.\n")
	}
	if d.Tag != "" {
		fmt.Fprintf(&b, "🏷️ Categoria da legenda: <code>#%s</code>\n", html.EscapeString(d.Tag))
	}
	if !h.opt.OwnerNamesSet {
		b.WriteString("💡 Configure <code>IMPORT_OWNER_NAMES</code> para seu nome virar [você] nos Pix entre suas contas.\n")
	}
	b.WriteString("\n<b>Nada foi enviado para a IA ainda.</b> Toque em 👁️ para ver exatamente o que vai.")
	return Reply{Text: b.String(), Buttons: [][]Button{
		{{Text: "👁️ Ver o que vai para a IA", Data: impData(impEye, d.Key)}, {Text: "🤖 Categorizar", Data: impData(impGo, d.Key)}},
		{{Text: "❌ Cancelar", Data: impData(impDrop, d.Key)}},
	}}
}

func (h *importHandlers) callback(ctx context.Context, c *Ctx) error {
	parts := strings.Split(strings.TrimPrefix(c.CallbackData, impPrefix+":"), ":")
	if len(parts) < 2 {
		return Userf("Este botão não está mais disponível.")
	}
	act, arg := parts[0], parts[1]
	switch act {
	case impAccount, impEye, impGo, impDrop:
		return h.draftCallback(ctx, c, act, arg, parts[2:])
	}
	if h.isReviewAction(act) {
		return h.reviewCallback(ctx, c, act, parts[1:])
	}
	if h.isAccountsAction(act) {
		return h.accountsCallback(ctx, c, act, parts[1:])
	}
	id, err := strconv.ParseInt(arg, 10, 64)
	if err != nil {
		return Userf("Este botão não está mais disponível.")
	}
	switch act {
	case impOK:
		n, err := h.im.Confirm(ctx, id)
		if err != nil {
			return importError(err, h.opt)
		}
		s, err := h.im.Summary(ctx, id)
		if err != nil {
			return err
		}
		extra, buttons, err := h.balanceOffer(ctx, id)
		if err != nil {
			return err
		}
		return c.Edit(ctx, Reply{Text: fmt.Sprintf("✅ <b>%s importados</b> em %s (%s).\nVeja o /extrato ou o /relatorio. Para desfazer: /importacoes.%s",
			countOf(int(n), "lançamento", "lançamentos"), html.EscapeString(s.AccountName), h.period(s.From, s.To), extra), Buttons: buttons})
	case impNo:
		if err := h.im.Cancel(ctx, id); err != nil {
			return importError(err, h.opt)
		}
		return c.Edit(ctx, Reply{Text: "❌ Importação cancelada. Nada foi gravado."})
	case impFailed:
		s, err := h.im.Summary(ctx, id)
		if err != nil {
			return importError(err, h.opt)
		}
		if len(s.Failed) == 0 {
			return c.Answer(ctx, "A lista saiu da memória (o bot reiniciou).")
		}
		return c.Reply(ctx, Reply{Text: failedText(s.Failed)})
	case impShow:
		s, err := h.im.Summary(ctx, id)
		if err != nil {
			return importError(err, h.opt)
		}
		return c.Edit(ctx, h.summaryReply(s))
	case impUndo:
		s, err := h.im.Summary(ctx, id)
		if err != nil {
			return importError(err, h.opt)
		}
		return c.Edit(ctx, Reply{
			Text: fmt.Sprintf("↩️ <b>Desfazer a importação?</b>\n%s · %s · %s\n\nTodos os lançamentos dela serão excluídos, inclusive os que você editou depois. Os lançamentos que as transferências dela reaproveitaram voltam. Um ajuste do saldo inicial não volta: mude em /contas, se precisar.",
				html.EscapeString(s.AccountName), h.period(s.From, s.To), countOf(s.Count, "lançamento", "lançamentos")),
			Buttons: [][]Button{{{Text: "↩️ Sim, desfazer", Data: impID(impUndoOK, id)}, {Text: "◀️ Voltar", Data: impID(impList, 0)}}},
		})
	case impUndoOK:
		n, err := h.im.Undo(ctx, id)
		if err != nil {
			return importError(err, h.opt)
		}
		r, err := h.listReply(ctx)
		if err != nil {
			return err
		}
		if err := c.Edit(ctx, r); err != nil {
			return err
		}
		return c.Answer(ctx, fmt.Sprintf("Desfeita: %s excluídos", countOf(int(n), "lançamento", "lançamentos")))
	case impList:
		r, err := h.listReply(ctx)
		if err != nil {
			return err
		}
		return c.Edit(ctx, r)
	}
	return Userf("Este botão não está mais disponível.")
}

func (h *importHandlers) draftCallback(ctx context.Context, c *Ctx, act, key string, rest []string) error {
	switch act {
	case impDrop:
		h.im.DropDraft(key)
		return c.Edit(ctx, Reply{Text: "❌ Ok, nada foi enviado nem gravado."})
	case impAccount:
		if len(rest) != 1 {
			return Userf("Este botão não está mais disponível.")
		}
		accID, err := strconv.ParseInt(rest[0], 10, 64)
		if err != nil {
			return Userf("Este botão não está mais disponível.")
		}
		d, err := h.im.SetDraftAccount(ctx, key, accID)
		if err != nil {
			return importError(err, h.opt)
		}
		return c.Edit(ctx, h.preview(d))
	case impEye:
		d, err := h.im.Draft(key)
		if err != nil {
			return importError(err, h.opt)
		}
		text := "O que vai para a IA (além das listas de categorias). Cada linha é L<n>: texto.\n\n" + d.Statement.Prompt()
		if err := c.SendDocument(ctx, Document{Name: "o-que-vai-para-a-ia.txt", Data: []byte(text),
			Caption: "👁️ É exatamente este texto que vai para a IA, em blocos. Se algo pessoal escapou, toque em ❌ Cancelar."}); err != nil {
			return err
		}
		return c.Answer(ctx, "")
	case impGo:
		d, err := h.im.Draft(key)
		if err != nil {
			return importError(err, h.opt)
		}
		// responde o botão já: a IA pode levar alguns minutos
		_ = c.Answer(ctx, "Enviando para a IA…")
		_ = c.Edit(ctx, Reply{Text: fmt.Sprintf("🤖 Lendo %s com a IA… pode levar alguns minutos.",
			countOf(len(d.Statement.Lines), "linha", "linhas"))})
		s, err := h.im.Categorize(ctx, key)
		if err != nil {
			ue := asUserError(importError(err, h.opt))
			if ue == nil {
				return err // erro interno: o dispatcher loga e avisa
			}
			return c.Edit(ctx, Reply{Text: ue.Msg, Buttons: [][]Button{
				{{Text: "🤖 Tentar de novo", Data: impData(impGo, key)}, {Text: "❌ Cancelar", Data: impData(impDrop, key)}},
			}})
		}
		return c.Edit(ctx, h.summaryReply(s))
	}
	return Userf("Este botão não está mais disponível.")
}

func asUserError(err error) *UserError {
	var ue *UserError
	if errors.As(err, &ue) {
		return ue
	}
	return nil
}

func (h *importHandlers) period(from, to time.Time) string {
	if from.IsZero() {
		return "sem período"
	}
	if from.Equal(to) {
		return from.Format("02/01/2006")
	}
	if from.Year() == to.Year() {
		return from.Format("02/01") + " a " + to.Format("02/01/2006")
	}
	return from.Format("02/01/2006") + " a " + to.Format("02/01/2006")
}

// countOf: "1 linha", "3 linhas".
func countOf(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// summaryReply é o resumo da importação, por categoria, com os botões.
func (h *importHandlers) summaryReply(s app.ImportSummary) Reply {
	var b strings.Builder
	if s.ID == 0 {
		b.WriteString("📥 <b>Nada para importar.</b>\n")
		if s.Skipped > 0 {
			fmt.Fprintf(&b, "🔁 %s já %s no bot.\n", countOf(s.Skipped, "lançamento", "lançamentos"), verb(s.Skipped))
		}
		if len(s.Failed) > 0 {
			b.WriteString("\n" + failedText(s.Failed))
		}
		return Reply{Text: b.String()}
	}

	status := "pendente"
	switch s.Status {
	case "confirmed":
		status = "importada"
	case "cancelled":
		status = "cancelada"
	}
	fmt.Fprintf(&b, "📥 <b>Importação · %s · %s</b> (%s)\n", html.EscapeString(s.AccountName), h.period(s.From, s.To), status)
	fmt.Fprintf(&b, "%s · saídas %s · entradas %s\n", countOf(s.Count, "lançamento", "lançamentos"),
		money.Format(s.ExpenseCts), money.Format(s.IncomeCts))
	for _, c := range s.Categories {
		name := c.Name
		if name == "" {
			name = "Sem categoria"
		}
		fmt.Fprintf(&b, "\n%s %s · %d · %s", kindIcon(c.Kind), html.EscapeString(name), c.Count, money.Format(c.Cents))
	}
	if s.Transfers > 0 {
		fmt.Fprintf(&b, "\n🔄 Transferências entre suas contas · %d · %s", s.Transfers, money.Format(s.TransferCts))
	}
	b.WriteString("\n")
	if s.TransferHints > 0 {
		what := "linhas parecem transferências"
		if s.TransferHints == 1 {
			what = "linha parece transferência"
		}
		fmt.Fprintf(&b, "\n🔄 %d %s entre suas contas", s.TransferHints, what)
	}
	if s.Closing != nil {
		fmt.Fprintf(&b, "\n💰 Saldo final do extrato: %s em %s", money.Format(*s.Closing), s.ClosingOn.Format("02/01"))
	}
	if s.Skipped > 0 {
		fmt.Fprintf(&b, "\n🔁 %s já %s no bot (ficaram de fora)", countOf(s.Skipped, "lançamento", "lançamentos"), verb(s.Skipped))
	}
	if s.FailedCount > 0 {
		fmt.Fprintf(&b, "\n⚠️ %s não entendi: lance à mão", countOf(s.FailedCount, "linha", "linhas"))
	}
	text := strings.TrimRight(b.String(), "\n")
	if s.Status != "pending" {
		return Reply{Text: text}
	}
	text += "\n\nNada entra no saldo até você confirmar."
	rows := [][]Button{{{Text: "✅ Importar tudo", Data: impID(impOK, s.ID)}, {Text: "🏷️ Revisar por categoria", Data: impID(impReview, s.ID)}}}
	var extra []Button
	if s.TransferHints > 0 || s.Transfers > 0 {
		rows = append(rows, []Button{{Text: fmt.Sprintf("🔄 Transferências (%d)", s.TransferHints+s.Transfers), Data: impID(impTransfers, s.ID)}})
	}
	if n := pendingDuplicates(s.Duplicates); n > 0 {
		extra = append(extra, Button{Text: fmt.Sprintf("🔁 Repetidos (%d)", n), Data: impID(impDups, s.ID)})
	}
	if len(s.Failed) > 0 {
		extra = append(extra, Button{Text: fmt.Sprintf("⚠️ Não entendi (%d)", len(s.Failed)), Data: impID(impFailed, s.ID)})
	}
	if len(extra) > 0 {
		rows = append(rows, extra)
	}
	return Reply{Text: text, Buttons: append(rows, []Button{{Text: "❌ Cancelar", Data: impID(impNo, s.ID)}})}
}

// pendingDuplicates: quantos repetidos ainda não voltaram para a importação.
func pendingDuplicates(d []app.ImportDuplicate) int {
	n := 0
	for _, x := range d {
		if !x.Included {
			n++
		}
	}
	return n
}

func verb(n int) string {
	if n == 1 {
		return "estava"
	}
	return "estavam"
}

// failedText lista as linhas que não entraram (o texto original: é o seu chat).
func failedText(lines []statement.Line) string {
	var b strings.Builder
	b.WriteString("⚠️ <b>Linhas que não entraram</b> (lance à mão com /gasto ou /receita):\n")
	for i, l := range lines {
		if i == maxFailedShow {
			fmt.Fprintf(&b, "… e mais %d", len(lines)-maxFailedShow)
			break
		}
		fmt.Fprintf(&b, "• <code>%s</code>\n", html.EscapeString(l.Text))
	}
	return b.String()
}

// ---- /importacoes ----

func (h *importHandlers) list(ctx context.Context, c *Ctx) error {
	r, err := h.listReply(ctx)
	if err != nil {
		return err
	}
	return c.Reply(ctx, r)
}

func (h *importHandlers) listReply(ctx context.Context) (Reply, error) {
	all, err := h.im.Imports(ctx)
	if err != nil {
		return Reply{}, err
	}
	if len(all) == 0 {
		return Reply{Text: "📥 Nenhuma importação ainda.\n\n" + importHelp}, nil
	}
	var b strings.Builder
	b.WriteString("📥 <b>Importações</b>")
	var rows [][]Button
	for i, im := range all {
		n := strconv.Itoa(i + 1)
		state := "⏳ pendente"
		if im.Status == "confirmed" {
			state = "✅ " + im.CreatedAt.In(h.loc).Format("02/01")
		}
		fmt.Fprintf(&b, "\n%s. %s · %s · %s · %s", n, html.EscapeString(im.AccountName), h.period(im.From, im.To),
			countOf(im.Count, "lançamento", "lançamentos"), state)
		if im.Status == "confirmed" {
			rows = append(rows, []Button{{Text: "↩️ Desfazer " + n, Data: impID(impUndo, im.ID)}})
		} else {
			rows = append(rows, []Button{{Text: "📋 Ver " + n, Data: impID(impShow, im.ID)}})
		}
	}
	return Reply{Text: b.String(), Buttons: rows}, nil
}

// importError traduz os erros da importação.
func importError(err error, opt ImportOptions) error {
	var already *app.AlreadyImportedError
	switch {
	case errors.As(err, &already):
		return Userf("📄 Esse extrato já foi importado em %s. Veja /importacoes.", already.CreatedAt.Format("02/01/2006"))
	case errors.Is(err, app.ErrImportOff):
		return Userf("📄 Para importar extratos eu preciso da IA, que está desligada.")
	case errors.Is(err, app.ErrImportTooBig):
		return Userf("📄 Arquivo grande demais: mande até %d MB (um período menor).", app.MaxImportBytes>>20)
	case errors.Is(err, statement.ErrNotPDF):
		return Userf("📄 Esse arquivo não parece um PDF.")
	case errors.Is(err, statement.ErrEncrypted):
		return Userf("📄 Esse PDF pede senha para abrir. Salve uma cópia sem senha (no app do banco, ou abrindo e usando \"imprimir → salvar como PDF\") e mande de novo.")
	case errors.Is(err, statement.ErrNoText):
		return Userf("📄 Esse PDF não tem texto (parece escaneado ou uma imagem). Por enquanto só leio extratos gerados pelo app ou pelo site do banco.")
	case errors.Is(err, statement.ErrNoMovements):
		return Userf("📄 Não achei lançamentos nesse PDF (linhas com data ou valor).")
	case errors.Is(err, statement.ErrTooManyPages):
		return Userf("📄 PDF com mais de %d páginas. Mande um período menor.", statement.DefaultMaxPages)
	case errors.Is(err, statement.ErrTooManyLines):
		return Userf("📄 Esse extrato tem mais de %d linhas de movimento. Mande um período menor.", opt.MaxLines)
	case errors.Is(err, statement.ErrUnreadable):
		return Userf("📄 Não consegui ler esse PDF. Se ele abre normalmente aí, tente salvar uma cópia (\"imprimir → salvar como PDF\") e mande de novo.")
	case errors.Is(err, app.ErrDraftNotFound):
		return Userf("⌛ Esse extrato saiu da memória (passou 1 hora ou o bot reiniciou). Mande o PDF de novo.")
	case errors.Is(err, app.ErrImportNoAccount):
		return Userf("Escolha antes a conta do extrato.")
	case errors.Is(err, app.ErrImportNotPending):
		return Userf("Essa importação já foi confirmada ou cancelada. Veja /importacoes.")
	case errors.Is(err, app.ErrImportNotUndoable), errors.Is(err, app.ErrImportNotFound):
		return Userf("Essa importação não existe mais. Veja /importacoes.")
	case errors.Is(err, app.ErrNotFound):
		return Userf("Essa conta não existe mais. Veja /contas.")
	}
	if ue := asUserError(ledgerError(err)); ue != nil {
		return ue
	}
	return freeTextError(err)
}
