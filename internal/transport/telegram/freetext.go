package telegram

import (
	"context"
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
	"github.com/lucasvieira-tx/finAi-core/internal/app"
	"github.com/lucasvieira-tx/finAi-core/internal/domain/money"
)

// Interpreter transforma texto livre em lançamento pendente (implementado por *app.FreeText).
type Interpreter interface {
	Understand(ctx context.Context, text string) (app.Outcome, error)
	UnderstandAudio(ctx context.Context, audio []byte, mime string, seconds int) (app.Outcome, string, error)
	InterpretReceipt(ctx context.Context, r app.Receipt) (app.TxView, *app.Duplicate, error)
}

// Botões do lançamento pendente: "lanc:<ação>:<id>[:<categoria>]".
const (
	cbPrefix = "lanc"
	actOK    = "ok"   // confirmar
	actNo    = "no"   // cancelar
	actCats  = "cat"  // abrir o seletor (categorias raiz)
	actRoot  = "root" // abrir as subcategorias de uma raiz
	actSet   = "set"  // escolher a categoria
	actBack  = "back" // voltar ao cartão
	actAcc   = "acc"  // abrir o seletor de conta
	actSetAc = "seta" // escolher a conta
)

const freeTextHint = "✍️ Pode escrever normalmente, ex.: <i>gastei 45,90 no ifood ontem</i> ou " +
	"<i>recebi 1200 do freela</i>, mandar uma mensagem de voz ou a foto de um comprovante. Eu preparo o " +
	"lançamento e você confirma. Também dá para perguntar: <i>quanto gastei com uber esse mês?</i>"

const msgUseCommand = "Enquanto isso, use <code>" + usageExpense + "</code>."

// RegisterFreeText liga o texto livre (com IA) e os botões do lançamento pendente.
func RegisterFreeText(d *Dispatcher, l Ledger, it Interpreter, loc *time.Location, now func() time.Time) {
	if now == nil {
		now = time.Now
	}
	h := &freeTextHandlers{it: it, ledgerHandlers: ledgerHandlers{l: l, loc: loc, now: now}}
	d.HandleText(h.text)
	d.HandleMedia(MediaVoice, h.audio)
	d.HandleMedia(MediaAudio, h.audio)
	d.HandleMedia(MediaPhoto, h.photo)
	d.HandleMedia(MediaImage, h.photo)
	d.HandleCallback(cbPrefix, h.callback)
	d.textHint = freeTextHint
}

type freeTextHandlers struct {
	ledgerHandlers
	it Interpreter
}

func (h *freeTextHandlers) text(ctx context.Context, c *Ctx) error {
	o, err := h.it.Understand(ctx, c.Text)
	if err != nil {
		return freeTextError(err)
	}
	r, err := h.outcomeReply(ctx, c, o)
	if err != nil {
		return err
	}
	return c.Reply(ctx, r)
}

// outcomeReply: o cartão do lançamento pendente ou a resposta da pergunta.
func (h *freeTextHandlers) outcomeReply(ctx context.Context, c *Ctx, o app.Outcome) (Reply, error) {
	if o.Question != nil {
		return h.answerReply(ctx, c, *o.Question)
	}
	return h.pendingReply(ctx, o.Tx)
}

// answerReply responde uma pergunta com o resultado da consulta, montado pelo código
// (ADR 0013 §4): o resumo do /gastos, ou o extrato filtrado se pediu a lista.
func (h *freeTextHandlers) answerReply(ctx context.Context, c *Ctx, q app.Question) (Reply, error) {
	var r Reply
	if q.Metric == app.MetricList {
		f := q.Filter
		var err error
		if r, _, err = h.statementView(ctx, stmtQuery{f: &f, enc: c.d.encodeFilter(f)}); err != nil {
			return Reply{}, err
		}
	} else {
		s, err := h.l.Summarize(ctx, q.Filter)
		if err != nil {
			return Reply{}, err
		}
		r = h.summaryReply(c.d, s)
	}
	head := "🔎 "
	for _, n := range q.Notes {
		head = "⚠️ " + html.EscapeString(n) + "\n" + head
	}
	r.Text = head + r.Text
	return r, nil
}

// MaxAudioBytes é o tamanho máximo de um áudio baixado (2 min de voz têm bem menos que isso).
const MaxAudioBytes = 10 << 20

// audio: voz → transcrição → mesmo cartão do texto livre, com a transcrição em cima (ADR 0011 §1).
func (h *freeTextHandlers) audio(ctx context.Context, c *Ctx) error {
	if c.Media.Duration > app.MaxAudioSeconds {
		return audioError(app.ErrAudioTooLong)
	}
	data, err := c.Download(ctx, MaxAudioBytes)
	if errors.Is(err, ErrFileTooLarge) {
		return audioError(app.ErrAudioTooLong)
	}
	if err != nil {
		return err
	}
	o, text, err := h.it.UnderstandAudio(ctx, data, c.Media.MIME, c.Media.Duration)
	heard := ""
	if text != "" {
		heard = "🎙️ <i>“" + html.EscapeString(text) + "”</i>\n"
	}
	if err != nil {
		err = audioError(err)
		var ue *UserError
		if heard != "" && errors.As(err, &ue) {
			return Userf("%s%s", heard, ue.Msg)
		}
		return err
	}
	r, err := h.outcomeReply(ctx, c, o)
	if err != nil {
		return err
	}
	r.Text = heard + r.Text
	return c.Reply(ctx, r)
}

// photo: foto do comprovante → lançamento pendente com a foto anexada (ADR 0011 §2, 0012).
func (h *freeTextHandlers) photo(ctx context.Context, c *Ctx) error {
	data, err := c.Download(ctx, app.MaxReceiptBytes)
	if errors.Is(err, ErrFileTooLarge) {
		return photoError(app.ErrPhotoTooBig)
	}
	if err != nil {
		return err
	}
	v, dup, err := h.it.InterpretReceipt(ctx, app.Receipt{
		Data: data, MIME: c.Media.MIME, Caption: c.Caption, FileID: c.Media.FileID, FileUniqueID: c.Media.FileUniqueID,
	})
	if err != nil {
		return photoError(err)
	}
	r, err := h.pendingReply(ctx, v)
	if err != nil {
		return err
	}
	head := "🧾 <b>Li o comprovante</b>\n"
	if dup != nil {
		head += h.duplicateWarning(dup)
	}
	r.Text = head + r.Text
	return c.Reply(ctx, r)
}

// duplicateWarning: "⚠️ Parece repetido: R$ 45,90 em 12/12 · padaria" (só aviso).
func (h *freeTextHandlers) duplicateWarning(d *app.Duplicate) string {
	s := fmt.Sprintf("⚠️ Parece repetido: %s em %s", money.Format(d.AmountCents), d.OccurredAt.In(h.loc).Format("02/01"))
	if d.Description != "" {
		s += " · " + html.EscapeString(d.Description)
	}
	if d.SameImage {
		s += " (mesma foto)"
	}
	return s + "\n"
}

func photoError(err error) error {
	switch {
	case errors.Is(err, app.ErrPhotoOff):
		return Userf("🧾 A leitura de comprovantes está desligada (<code>AI_VISION_ENABLED</code>). Escreva o lançamento.")
	case errors.Is(err, app.ErrPhotoTooBig):
		return Userf("🧾 Imagem grande demais: mande até %d MB (um print ou foto comum serve).", app.MaxReceiptBytes>>20)
	case errors.Is(err, app.ErrPhotoFormat):
		return Userf("🧾 Só leio JPEG, PNG ou WebP. Mande como foto ou um print da tela.")
	case errors.Is(err, app.ErrNotAReceipt):
		return Userf("🧾 Não achei um comprovante nessa imagem. Mande a foto do cupom, nota ou comprovante de Pix/cartão, ou escreva o lançamento.")
	case errors.Is(err, app.ErrMissingAmount):
		return Userf("🧾 Não consegui ler o valor. Mande de novo com a legenda, ex.: <i>45,90</i>, ou escreva o lançamento.")
	case errors.Is(err, ai.ErrDisabled):
		return Userf("🧾 Para ler comprovantes eu preciso da IA, que está desligada. " + msgUseCommand)
	case errors.Is(err, ai.ErrNotConfigured):
		return Userf("🧾 A leitura de comprovantes não está configurada. Escreva o lançamento.")
	case errors.Is(err, ai.ErrRefused), errors.Is(err, ai.ErrInvalidOutput):
		return Userf("🧾 Não consegui ler esse comprovante. Tente uma foto mais nítida ou escreva o lançamento.")
	}
	return freeTextError(err)
}

func audioError(err error) error {
	switch {
	case errors.Is(err, app.ErrAudioOff):
		return Userf("🎙️ O áudio não está ligado. Para ligar, preencha <code>OPENAI_TRANSCRIBE_MODEL</code> e " +
			"<code>OPENAI_PRICE_TRANSCRIBE_PER_MIN</code> no <code>.env</code> (veja o guia de deploy). " +
			"Enquanto isso, escreva o lançamento.")
	case errors.Is(err, app.ErrAudioTooLong):
		return Userf("🎙️ Áudio longo demais: mande até %d minutos, um lançamento por vez.", app.MaxAudioSeconds/60)
	case errors.Is(err, app.ErrAudioFormat):
		return Userf("🎙️ Não consigo ouvir esse formato. Mande uma mensagem de voz pelo próprio Telegram.")
	case errors.Is(err, app.ErrAudioEmpty):
		return Userf("🎙️ Não consegui entender o áudio. Tente de novo, falando mais perto do microfone, ou escreva o lançamento.")
	case errors.Is(err, app.ErrTextTooLong):
		return Userf("🎙️ Áudio longo demais: fale um lançamento por vez.")
	}
	return freeTextError(err)
}

// freeTextError traduz os erros do texto livre e da IA em mensagens ao usuário.
func freeTextError(err error) error {
	switch {
	case errors.Is(err, app.ErrNotATransaction):
		return Userf("Não entendi isso como um gasto ou uma receita. 🤔\n%s\n\nVeja também /ajuda.", freeTextHint)
	case errors.Is(err, app.ErrMissingAmount):
		return Userf("Faltou o valor. Mande de novo com ele, ex.: <i>gastei 45,90 no ifood</i>.")
	case errors.Is(err, app.ErrTextTooLong):
		return Userf("Mensagem longa demais: escreva até %d caracteres, um lançamento por vez.", app.MaxFreeTextLen)
	case errors.Is(err, ai.ErrDisabled):
		return Userf("Para entender texto livre eu preciso da IA, que está desligada. " + msgUseCommand)
	case errors.Is(err, ai.ErrBudgetExceeded):
		return Userf("O teto mensal da IA foi atingido (veja /uso). " + msgUseCommand)
	case errors.Is(err, ai.ErrRefused), errors.Is(err, ai.ErrInvalidOutput):
		return Userf("Não consegui entender essa mensagem. Tente escrever de outro jeito. " + msgUseCommand)
	case errors.Is(err, ai.ErrRateLimited):
		return Userf("Muitas mensagens para a IA neste minuto. Espere um pouco e mande de novo. " + msgUseCommand)
	case errors.Is(err, ai.ErrUnavailable), errors.Is(err, ai.ErrTruncated):
		return Userf("Não consegui falar com a IA agora. Tente de novo em instantes. " + msgUseCommand)
	}
	return err
}

// pendingReply é o cartão do lançamento pendente com os botões de ação. O botão 🏦 Conta só
// aparece quando há mais de uma conta.
func (h *freeTextHandlers) pendingReply(ctx context.Context, v app.TxView) (Reply, error) {
	id := strconv.FormatInt(v.ID, 10)
	accs, err := h.l.Accounts(ctx)
	if err != nil {
		return Reply{}, err
	}
	row := []Button{{Text: "✅ Confirmar", Data: cbData(actOK, id)}, {Text: "🏷️ Categoria", Data: cbData(actCats, id)}}
	if len(accs) > 1 {
		row = append(row, Button{Text: "🏦 Conta", Data: cbData(actAcc, id)})
	}
	header, cancel := "📝 <b>Confirma este lançamento?</b>\n", "❌ Cancelar"
	if v.Source == app.SourceRecurring {
		header, cancel = h.recurringHeader(v), "❌ Não desta vez"
	}
	row = append(row, Button{Text: cancel, Data: cbData(actNo, id)})
	return Reply{Text: header + h.card(v) + h.billHint(ctx, v), Buttons: grid2(row)}, nil
}

func (h *freeTextHandlers) editPending(ctx context.Context, c *Ctx, v app.TxView) error {
	r, err := h.pendingReply(ctx, v)
	if err != nil {
		return err
	}
	return c.Edit(ctx, r)
}

// pickAccount mostra as contas ativas para o lançamento pendente.
func (h *freeTextHandlers) pickAccount(ctx context.Context, c *Ctx, id int64) error {
	v, err := h.pending(ctx, id)
	if err != nil {
		return err
	}
	accs, err := h.l.Accounts(ctx)
	if err != nil {
		return err
	}
	ids := strconv.FormatInt(id, 10)
	var btns []Button
	for _, a := range accs {
		btns = append(btns, Button{Text: mark(a.ID == v.AccountID) + typeEmoji(a.Type) + " " + a.Name, Data: cbData(actSetAc, ids, strconv.FormatInt(a.ID, 10))})
	}
	rows := grid2(btns)
	rows = append(rows, []Button{{Text: "◀️ Voltar", Data: cbData(actBack, ids)}})
	return c.Edit(ctx, Reply{Text: "🏦 <b>Escolha a conta</b>\n" + h.card(v), Buttons: rows})
}

func cbData(parts ...string) string { return cbPrefix + ":" + strings.Join(parts, ":") }

func (h *freeTextHandlers) callback(ctx context.Context, c *Ctx) error {
	parts := strings.Split(strings.TrimPrefix(c.CallbackData, cbPrefix+":"), ":")
	if len(parts) < 2 {
		return Userf("Este botão não está mais disponível.")
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return Userf("Este botão não está mais disponível.")
	}
	var catID int64
	if len(parts) > 2 {
		if catID, err = strconv.ParseInt(parts[2], 10, 64); err != nil {
			return Userf("Este botão não está mais disponível.")
		}
	}

	switch parts[0] {
	case actOK:
		return h.confirm(ctx, c, id)
	case actNo:
		return h.cancel(ctx, c, id)
	case actCats:
		return h.pickRoot(ctx, c, id)
	case actRoot:
		return h.pickChild(ctx, c, id, catID)
	case actSet:
		return h.setCategory(ctx, c, id, catID)
	case actBack:
		v, err := h.pending(ctx, id)
		if err != nil {
			return err
		}
		return h.editPending(ctx, c, v)
	case actAcc:
		return h.pickAccount(ctx, c, id)
	case actSetAc:
		v, err := h.l.SetPendingAccount(ctx, id, catID)
		if errors.Is(err, app.ErrNotFound) {
			if _, gerr := h.l.Get(ctx, id); gerr == nil {
				return Userf("Essa conta não existe mais.")
			}
		}
		if err != nil {
			return pendingError(err)
		}
		return h.editPending(ctx, c, v)
	}
	return Userf("Este botão não está mais disponível.")
}

func (h *freeTextHandlers) confirm(ctx context.Context, c *Ctx, id int64) error {
	v, err := h.l.Confirm(ctx, id)
	if err != nil {
		return pendingError(err)
	}
	title := "Despesa registrada"
	if v.Kind == app.KindIncome {
		title = "Receita registrada"
	}
	if err := c.Edit(ctx, Reply{
		Text:    fmt.Sprintf("✅ <b>%s</b>\n%s%s", title, h.card(v), h.billHint(ctx, v)),
		Buttons: doneButtons(v),
	}); err != nil {
		return err
	}
	if err := c.Answer(ctx, title); err != nil {
		return err
	}
	h.sendBudgetAlerts(ctx, c, v.ID)
	return nil
}

func (h *freeTextHandlers) cancel(ctx context.Context, c *Ctx, id int64) error {
	v, err := h.pending(ctx, id)
	if err != nil {
		return err
	}
	if err := h.l.Cancel(ctx, id); err != nil {
		return pendingError(err)
	}
	title := "❌ <b>Cancelado</b>"
	if v.Source == app.SourceRecurring {
		title = "⏭️ <b>Não desta vez</b> (a recorrência continua)"
	}
	if err := c.Edit(ctx, Reply{Text: title + "\n<s>" + h.card(v) + "</s>"}); err != nil {
		return err
	}
	return c.Answer(ctx, "Cancelado")
}

// pickRoot mostra as categorias raiz do tipo do lançamento.
func (h *freeTextHandlers) pickRoot(ctx context.Context, c *Ctx, id int64) error {
	v, err := h.pending(ctx, id)
	if err != nil {
		return err
	}
	cats, err := h.l.Categories(ctx, v.Kind)
	if err != nil {
		return err
	}
	ids := strconv.FormatInt(id, 10)
	btns := categoryRootButtons(cats, v.CategoryID,
		func(cid int64) string { return cbData(actRoot, ids, strconv.FormatInt(cid, 10)) },
		func(cid int64) string { return cbData(actSet, ids, strconv.FormatInt(cid, 10)) })
	rows := grid2(btns)
	rows = append(rows, []Button{{Text: "◀️ Voltar", Data: cbData(actBack, ids)}})
	return c.Edit(ctx, Reply{Text: "🏷️ <b>Escolha a categoria</b>\n" + h.card(v), Buttons: rows})
}

// pickChild mostra a raiz (como "geral") e as suas subcategorias.
func (h *freeTextHandlers) pickChild(ctx context.Context, c *Ctx, id, rootID int64) error {
	v, err := h.pending(ctx, id)
	if err != nil {
		return err
	}
	cats, err := h.l.Categories(ctx, v.Kind)
	if err != nil {
		return err
	}
	ids := strconv.FormatInt(id, 10)
	btns, rootName := categoryChildButtons(cats, v.CategoryID, rootID,
		func(cid int64) string { return cbData(actSet, ids, strconv.FormatInt(cid, 10)) })
	if rootName == "" {
		return Userf("Essa categoria não está mais disponível.")
	}
	rows := grid2(btns)
	rows = append(rows, []Button{{Text: "◀️ Voltar", Data: cbData(actCats, ids)}})
	return c.Edit(ctx, Reply{Text: "🏷️ <b>" + html.EscapeString(rootName) + "</b>\n" + h.card(v), Buttons: rows})
}

func (h *freeTextHandlers) setCategory(ctx context.Context, c *Ctx, id, catID int64) error {
	v, err := h.l.SetCategory(ctx, id, catID)
	if errors.Is(err, app.ErrWrongCategory) {
		return Userf("Essa categoria não está mais disponível.")
	}
	if err != nil {
		return pendingError(err)
	}
	if err := h.editPending(ctx, c, v); err != nil {
		return err
	}
	msg := "Categoria alterada"
	if app.RulePattern(v.Description) != "" {
		msg = "Categoria alterada. Vou lembrar disso para \"" + v.Description + "\"."
	}
	return c.Answer(ctx, msg)
}

// pending busca o lançamento e garante que ainda está pendente.
func (h *freeTextHandlers) pending(ctx context.Context, id int64) (app.TxView, error) {
	v, err := h.l.Get(ctx, id)
	if err != nil {
		return app.TxView{}, pendingError(err)
	}
	if !v.Pending() {
		return app.TxView{}, pendingError(app.ErrNotPending)
	}
	return v, nil
}

func pendingError(err error) error {
	switch {
	case errors.Is(err, app.ErrNotFound):
		return Userf("Esse lançamento foi cancelado ou desfeito.")
	case errors.Is(err, app.ErrNotPending):
		return Userf("Esse lançamento já foi confirmado.")
	}
	return err
}

func mark(selected bool) string {
	if selected {
		return "✓ "
	}
	return ""
}

// grid2 arruma os botões em linhas de dois.
func grid2(btns []Button) [][]Button {
	var rows [][]Button
	for i := 0; i < len(btns); i += 2 {
		rows = append(rows, btns[i:min(i+2, len(btns))])
	}
	return rows
}

// categoryRootButtons: uma raiz com subcategorias abre (open); sem, escolhe (set). ✓ na atual.
func categoryRootButtons(cats []app.CategoryInfo, current int64, open, set func(int64) string) []Button {
	hasChildren := map[int64]bool{}
	for _, cat := range cats {
		if cat.ParentID != 0 {
			hasChildren[cat.ParentID] = true
		}
	}
	var btns []Button
	for _, cat := range cats {
		if cat.ParentID != 0 {
			continue
		}
		if hasChildren[cat.ID] {
			btns = append(btns, Button{Text: cat.Name + " ›", Data: open(cat.ID)})
		} else {
			btns = append(btns, Button{Text: mark(cat.ID == current) + cat.Name, Data: set(cat.ID)})
		}
	}
	return btns
}

// categoryChildButtons: a raiz (como "geral") e as subcategorias dela. name == "" se a raiz sumiu.
func categoryChildButtons(cats []app.CategoryInfo, current, root int64, set func(int64) string) (btns []Button, name string) {
	for _, cat := range cats {
		switch {
		case cat.ID == root && cat.ParentID == 0:
			name = cat.Name
			btns = append([]Button{{Text: mark(cat.ID == current) + cat.Name + " (geral)", Data: set(cat.ID)}}, btns...)
		case cat.ParentID == root:
			btns = append(btns, Button{Text: mark(cat.ID == current) + cat.Name, Data: set(cat.ID)})
		}
	}
	return btns, name
}
