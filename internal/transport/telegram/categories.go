package telegram

import (
	"context"
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

// Botões das categorias: "cat:<ação>:<arg>".
const catPrefix = "cat"

// Ações das perguntas abertas (ADR 0009).
const (
	inputCatNew    = "cat_new"    // Payload = tipo; TargetID = raiz (0 = nova raiz)
	inputCatRename = "cat_rename" // TargetID = categoria
)

const usageCategory = "/categoria nova Pets · /categoria nova Padaria #alimentacao · /categoria nova receita Bônus"

type categoryHandlers struct{ l Ledger }

func registerCategories(d *Dispatcher, l Ledger) {
	h := &categoryHandlers{l: l}
	d.HandleCommand(Command{Name: "categorias", Description: "Lista, cria, renomeia e arquiva categorias", Handler: h.list})
	d.HandleCommand(Command{Name: "categoria", Description: "Cria uma categoria em uma linha", Usage: "/categoria nova Padaria #alimentacao", Handler: h.command})
	d.HandleCallback(catPrefix, h.callback)
	d.HandleReply(inputCatNew, h.replyNew)
	d.HandleReply(inputCatRename, h.replyRename)
}

func catData(parts ...string) string { return catPrefix + ":" + strings.Join(parts, ":") }

func kindName(k app.Kind) string {
	if k == app.KindIncome {
		return "receita"
	}
	return "despesa"
}

// ---- /categorias ----

func (h *categoryHandlers) list(ctx context.Context, c *Ctx) error {
	r, err := h.home(ctx)
	if err != nil {
		return err
	}
	return c.Reply(ctx, r)
}

func (h *categoryHandlers) home(ctx context.Context) (Reply, error) {
	var b strings.Builder
	b.WriteString("Use a #tag no fim do comando, ex.: <code>/gasto 30 uber #appdetransporte</code>\n")
	for _, sec := range []struct {
		title string
		kind  app.Kind
	}{{"💸 Despesas", app.KindExpense}, {"💰 Receitas", app.KindIncome}} {
		cats, err := h.l.Categories(ctx, sec.kind)
		if err != nil {
			return Reply{}, err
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
	return Reply{
		Text: strings.TrimRight(b.String(), "\n"),
		Buttons: [][]Button{
			{{Text: "➕ Nova despesa", Data: catData("new", string(app.KindExpense))}, {Text: "➕ Nova receita", Data: catData("new", string(app.KindIncome))}},
			{{Text: "⚙️ Gerenciar despesas", Data: catData("list", string(app.KindExpense))}, {Text: "⚙️ Gerenciar receitas", Data: catData("list", string(app.KindIncome))}},
		},
	}, nil
}

// ---- botões ----

func (h *categoryHandlers) callback(ctx context.Context, c *Ctx) error {
	act, arg, _ := strings.Cut(strings.TrimPrefix(c.CallbackData, catPrefix+":"), ":")
	if act == "home" {
		r, err := h.home(ctx)
		if err != nil {
			return err
		}
		return c.Edit(ctx, r)
	}
	if act == "new" || act == "list" {
		kind := app.Kind(arg)
		if kind != app.KindExpense && kind != app.KindIncome {
			return Userf("Este botão não está mais disponível.")
		}
		if act == "new" {
			return h.askNew(ctx, c, kind, app.CategoryInfo{})
		}
		return h.showKind(ctx, c, kind)
	}

	id, err := strconv.ParseInt(arg, 10, 64)
	if err != nil {
		return Userf("Este botão não está mais disponível.")
	}
	cat, err := h.l.Category(ctx, id)
	if errors.Is(err, app.ErrNotFound) {
		return Userf("Essa categoria não existe mais.")
	}
	if err != nil {
		return err
	}

	switch act {
	case "open":
		return h.showCategory(ctx, c, cat)
	case "sub":
		if cat.ParentID != 0 {
			return Userf("Subcategorias só podem ficar em uma categoria principal.")
		}
		return h.askNew(ctx, c, cat.Kind, cat)
	case "ren":
		return c.Ask(ctx, Reply{
			Text:        fmt.Sprintf("✏️ Novo nome para <b>%s</b>:", html.EscapeString(cat.Name)),
			Placeholder: "novo nome",
		}, Input{Action: inputCatRename, TargetID: cat.ID})
	case "arc":
		return h.confirmArchive(ctx, c, cat)
	case "arcok":
		n, err := h.l.ArchiveCategory(ctx, cat.ID)
		if err != nil {
			return categoryError(err)
		}
		text := fmt.Sprintf("🗄️ <b>%s</b> arquivada.", html.EscapeString(cat.Name))
		if n > 1 {
			text = fmt.Sprintf("🗄️ <b>%s</b> e %d subcategorias arquivadas.", html.EscapeString(cat.Name), n-1)
		}
		text += " Os lançamentos antigos continuam com ela."
		if err := c.Edit(ctx, Reply{Text: text, Buttons: [][]Button{{{Text: "◀️ Categorias", Data: catData("list", string(cat.Kind))}}}}); err != nil {
			return err
		}
		return c.Answer(ctx, "Arquivada")
	}
	return Userf("Este botão não está mais disponível.")
}

func (h *categoryHandlers) showKind(ctx context.Context, c *Ctx, kind app.Kind) error {
	cats, err := h.l.Categories(ctx, kind)
	if err != nil {
		return err
	}
	var btns []Button
	for _, cat := range cats {
		if cat.ParentID == 0 {
			btns = append(btns, Button{Text: cat.Name, Data: catData("open", strconv.FormatInt(cat.ID, 10))})
		}
	}
	rows := grid2(btns)
	rows = append(rows, []Button{
		{Text: "➕ Nova", Data: catData("new", string(kind))},
		{Text: "◀️ Voltar", Data: catData("home")},
	})
	return c.Edit(ctx, Reply{Text: fmt.Sprintf("⚙️ <b>Categorias de %s</b>\nEscolha uma para renomear, arquivar ou criar subcategorias.", kindName(kind)), Buttons: rows})
}

func (h *categoryHandlers) showCategory(ctx context.Context, c *Ctx, cat app.CategoryInfo) error {
	id := strconv.FormatInt(cat.ID, 10)
	var b strings.Builder
	fmt.Fprintf(&b, "🏷️ <b>%s</b> <code>#%s</code> · %s", html.EscapeString(cat.Name), cat.Tag, kindName(cat.Kind))
	if cat.Parent != "" {
		fmt.Fprintf(&b, "\nSubcategoria de %s", html.EscapeString(cat.Parent))
	}

	var rows [][]Button
	if cat.ParentID == 0 {
		cats, err := h.l.Categories(ctx, cat.Kind)
		if err != nil {
			return err
		}
		var subs []Button
		for _, ch := range cats {
			if ch.ParentID == cat.ID {
				subs = append(subs, Button{Text: "└ " + ch.Name, Data: catData("open", strconv.FormatInt(ch.ID, 10))})
			}
		}
		if len(subs) > 0 {
			fmt.Fprintf(&b, "\n%d subcategorias", len(subs))
		}
		rows = append(rows, grid2(subs)...)
		rows = append(rows, []Button{{Text: "➕ Subcategoria", Data: catData("sub", id)}})
	}
	if !protected(cat) {
		rows = append(rows, []Button{{Text: "✏️ Renomear", Data: catData("ren", id)}, {Text: "🗄️ Arquivar", Data: catData("arc", id)}})
	} else {
		b.WriteString("\nÉ a categoria padrão: não pode ser renomeada nem arquivada.")
	}
	back := catData("list", string(cat.Kind))
	if cat.ParentID != 0 {
		back = catData("open", strconv.FormatInt(cat.ParentID, 10))
	}
	rows = append(rows, []Button{{Text: "◀️ Voltar", Data: back}})
	return c.Edit(ctx, Reply{Text: b.String(), Buttons: rows})
}

func (h *categoryHandlers) confirmArchive(ctx context.Context, c *Ctx, cat app.CategoryInfo) error {
	if protected(cat) {
		return Userf("A categoria Outros não pode ser arquivada.")
	}
	text := fmt.Sprintf("Arquivar <b>%s</b>?", html.EscapeString(cat.Name))
	if cat.ParentID == 0 {
		cats, err := h.l.Categories(ctx, cat.Kind)
		if err != nil {
			return err
		}
		n := 0
		for _, ch := range cats {
			if ch.ParentID == cat.ID {
				n++
			}
		}
		if n > 0 {
			text += fmt.Sprintf(" As %d subcategorias dela também serão arquivadas.", n)
		}
	}
	text += "\nEla some das sugestões e do seletor; os lançamentos antigos continuam com ela."
	id := strconv.FormatInt(cat.ID, 10)
	return c.Edit(ctx, Reply{Text: text, Buttons: [][]Button{{
		{Text: "🗄️ Sim, arquivar", Data: catData("arcok", id)},
		{Text: "Não", Data: catData("open", id)},
	}}})
}

func protected(cat app.CategoryInfo) bool {
	return cat.ParentID == 0 && cat.Name == app.DefaultCategoryName
}

// ---- perguntas ----

func (h *categoryHandlers) askNew(ctx context.Context, c *Ctx, kind app.Kind, parent app.CategoryInfo) error {
	text := fmt.Sprintf("➕ Nome da nova categoria de %s:", kindName(kind))
	if parent.ID != 0 {
		text = fmt.Sprintf("➕ Nome da nova subcategoria de <b>%s</b>:", html.EscapeString(parent.Name))
	}
	return c.Ask(ctx, Reply{Text: text, Placeholder: "ex.: Pets"},
		Input{Action: inputCatNew, TargetID: parent.ID, Payload: string(kind)})
}

func (h *categoryHandlers) replyNew(ctx context.Context, c *Ctx, in Input) error {
	cat, err := h.l.CreateCategory(ctx, app.Kind(in.Payload), c.Text, in.TargetID)
	if errors.Is(err, app.ErrNotFound) {
		return c.Reply(ctx, Reply{Text: "A categoria principal não existe mais. Veja /categorias."})
	}
	if err != nil {
		return categoryError(err)
	}
	return c.Reply(ctx, created(cat))
}

func (h *categoryHandlers) replyRename(ctx context.Context, c *Ctx, in Input) error {
	cat, err := h.l.RenameCategory(ctx, in.TargetID, c.Text)
	if errors.Is(err, app.ErrNotFound) {
		return c.Reply(ctx, Reply{Text: "Essa categoria não existe mais. Veja /categorias."})
	}
	if err != nil {
		return categoryError(err)
	}
	return c.Reply(ctx, Reply{Text: fmt.Sprintf("✏️ Renomeada para <b>%s</b> · use <code>#%s</code>", html.EscapeString(cat.Name), cat.Tag)})
}

func created(cat app.CategoryInfo) Reply {
	where := ""
	if cat.Parent != "" {
		where = " em " + html.EscapeString(cat.Parent)
	}
	return Reply{Text: fmt.Sprintf("✅ Categoria de %s criada%s: <b>%s</b> · use <code>#%s</code>",
		kindName(cat.Kind), where, html.EscapeString(cat.Name), cat.Tag)}
}

func categoryError(err error) error {
	var exists *app.CategoryExistsError
	switch {
	case errors.As(err, &exists):
		return Userf("Já existe a categoria <b>%s</b> com essa #tag. Escolha outro nome.", html.EscapeString(exists.Name))
	case errors.Is(err, app.ErrCategoryName):
		return Userf("O nome precisa ter letras ou números e até %d caracteres.", app.MaxCategoryNameLen)
	case errors.Is(err, app.ErrNestedCategory):
		return Userf("Subcategorias só podem ficar em uma categoria principal.")
	case errors.Is(err, app.ErrProtectedCategory):
		return Userf("A categoria Outros não pode ser renomeada nem arquivada.")
	case errors.Is(err, app.ErrNotFound):
		return Userf("Essa categoria não existe mais.")
	}
	return err
}

// ---- /categoria nova ----

// command: /categoria nova [receita|despesa] <nome> [#pai]
func (h *categoryHandlers) command(ctx context.Context, c *Ctx) error {
	words := strings.Fields(c.Args)
	if len(words) < 2 || !strings.EqualFold(words[0], "nova") {
		return Userf("Uso: <code>%s</code>\nPara renomear ou arquivar, use os botões do /categorias.", html.EscapeString(usageCategory))
	}
	words = words[1:]
	kind, explicit := app.KindExpense, false
	switch strings.ToLower(words[0]) {
	case "receita":
		kind, explicit, words = app.KindIncome, true, words[1:]
	case "despesa":
		explicit, words = true, words[1:]
	}
	var parentTag string
	if n := len(words); n > 0 && strings.HasPrefix(words[n-1], "#") {
		parentTag, words = strings.TrimPrefix(words[n-1], "#"), words[:n-1]
	}
	name := strings.Join(words, " ")
	if name == "" {
		return Userf("Faltou o nome. Ex.: <code>%s</code>", html.EscapeString(usageCategory))
	}

	var parentID int64
	if parentTag != "" {
		kinds := []app.Kind{kind}
		if !explicit {
			kinds = append(kinds, app.KindIncome)
		}
		for _, k := range kinds {
			if id, err := h.findRoot(ctx, k, parentTag); err != nil {
				return err
			} else if id != 0 {
				parentID = id
				break
			}
		}
		if parentID == 0 {
			return Userf("Não achei a categoria principal <code>#%s</code>. Veja /categorias.", html.EscapeString(parentTag))
		}
	}

	cat, err := h.l.CreateCategory(ctx, kind, name, parentID)
	if err != nil {
		return categoryError(err)
	}
	return c.Reply(ctx, created(cat))
}

func (h *categoryHandlers) findRoot(ctx context.Context, kind app.Kind, tag string) (int64, error) {
	cats, err := h.l.Categories(ctx, kind)
	if err != nil {
		return 0, err
	}
	for _, cat := range cats {
		if cat.ParentID == 0 && cat.Tag == app.Tag(tag) {
			return cat.ID, nil
		}
	}
	return 0, nil
}
