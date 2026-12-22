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

// Revisão da importação pendente: 🏷️ por categoria (trocar uma linha, mover todas) e 🔁 repetidos.

const (
	impReview     = "rev" // imp:rev:<id>
	impGroup      = "grp" // imp:grp:<id>:<k>:<cat>:<pág>
	impLine       = "ln"  // imp:ln:<id>:<tx>:<cat>:<pág>   (escolher a categoria da linha)
	impLineRoot   = "lr"  // imp:lr:<id>:<tx>:<cat>:<pág>:<raiz>
	impLineSet    = "ls"  // imp:ls:<id>:<tx>:<cat>:<pág>:<nova>
	impMove       = "mv"  // imp:mv:<id>:<k>:<cat>
	impMoveRoot   = "mr"  // imp:mr:<id>:<k>:<cat>:<raiz>
	impMoveSet    = "ms"  // imp:ms:<id>:<k>:<cat>:<nova>
	impDups       = "dup" // imp:dup:<id>
	impDupInclude = "inc" // imp:inc:<id>:<n>
)

// ImportReviewer é a revisão (implementada por *app.Importer).
type ImportReviewer interface {
	Groups(ctx context.Context, id int64) ([]app.ImportGroup, error)
	Group(ctx context.Context, id int64, kind app.Kind, categoryID int64, page int) (app.ImportGroup, []app.ImportLine, error)
	LineKind(ctx context.Context, id, txID int64) (app.Kind, string, error)
	SetLineCategory(ctx context.Context, id, txID, categoryID int64) (app.TxView, error)
	MoveCategory(ctx context.Context, id int64, kind app.Kind, from, to int64) (int64, error)
	IncludeDuplicate(ctx context.Context, id int64, n int) (app.ImportDuplicate, error)
}

func kindCode(k app.Kind) string {
	if k == app.KindIncome {
		return "i"
	}
	return "e"
}

func kindFromCode(s string) (app.Kind, bool) {
	switch s {
	case "e":
		return app.KindExpense, true
	case "i":
		return app.KindIncome, true
	}
	return "", false
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

var errStaleButton = Userf("Este botão não está mais disponível.")

// ints converte os campos numéricos do botão.
func ints(parts []string) ([]int64, bool) {
	out := make([]int64, len(parts))
	for i, p := range parts {
		n, err := strconv.ParseInt(p, 10, 64)
		if err != nil {
			return nil, false
		}
		out[i] = n
	}
	return out, true
}

func (h *importHandlers) isReviewAction(act string) bool {
	switch act {
	case impReview, impGroup, impLine, impLineRoot, impLineSet, impMove, impMoveRoot, impMoveSet, impDups, impDupInclude:
		return true
	}
	return false
}

// reviewCallback: parts = [id, …] (sem a ação).
func (h *importHandlers) reviewCallback(ctx context.Context, c *Ctx, act string, parts []string) error {
	// os botões com tipo (grp, mv, mr, ms) têm a letra no 2º campo
	var kind app.Kind
	if act == impGroup || act == impMove || act == impMoveRoot || act == impMoveSet {
		if len(parts) < 2 {
			return errStaleButton
		}
		k, ok := kindFromCode(parts[1])
		if !ok {
			return errStaleButton
		}
		kind = k
		parts = append([]string{parts[0]}, parts[2:]...)
	}
	n, ok := ints(parts)
	want := map[string]int{impReview: 1, impGroup: 3, impLine: 4, impLineRoot: 5, impLineSet: 5,
		impMove: 2, impMoveRoot: 3, impMoveSet: 3, impDups: 1, impDupInclude: 2}[act]
	if !ok || len(n) != want {
		return errStaleButton
	}
	id := n[0]
	switch act {
	case impReview:
		return h.showGroups(ctx, c, id)
	case impGroup:
		return h.showGroup(ctx, c, id, kind, n[1], int(n[2]))
	case impLine:
		return h.pickLineRoot(ctx, c, id, n[1], n[2], int(n[3]))
	case impLineRoot:
		return h.pickLineChild(ctx, c, id, n[1], n[2], int(n[3]), n[4])
	case impLineSet:
		v, err := h.rv.SetLineCategory(ctx, id, n[1], n[4])
		if err != nil {
			return reviewError(err, h.opt)
		}
		// volta para a categoria de onde a linha saiu
		if err := h.showGroup(ctx, c, id, v.Kind, n[2], int(n[3])); err != nil {
			return err
		}
		return c.Answer(ctx, learnedMsg("Categoria alterada", v.Description))
	case impMove:
		return h.pickMoveRoot(ctx, c, id, kind, n[1])
	case impMoveRoot:
		return h.pickMoveChild(ctx, c, id, kind, n[1], n[2])
	case impMoveSet:
		moved, err := h.rv.MoveCategory(ctx, id, kind, n[1], n[2])
		if err != nil {
			return reviewError(err, h.opt)
		}
		if err := h.showGroups(ctx, c, id); err != nil {
			return err
		}
		verb := "movidas"
		if moved == 1 {
			verb = "movida"
		}
		return c.Answer(ctx, fmt.Sprintf("%s %s. Vou lembrar para as próximas.", countOf(int(moved), "linha", "linhas"), verb))
	case impDups:
		return h.showDuplicates(ctx, c, id)
	case impDupInclude:
		d, err := h.rv.IncludeDuplicate(ctx, id, int(n[1]))
		if err != nil {
			return reviewError(err, h.opt)
		}
		if err := h.showDuplicates(ctx, c, id); err != nil {
			return err
		}
		return c.Answer(ctx, "Incluída: "+d.Description)
	}
	return errStaleButton
}

func learnedMsg(prefix, desc string) string {
	if app.RulePattern(desc) == "" {
		return prefix
	}
	return prefix + ". Vou lembrar disso para \"" + desc + "\"."
}

func reviewError(err error, opt ImportOptions) error {
	switch {
	case errors.Is(err, app.ErrWrongCategory):
		return Userf("Essa categoria não está mais disponível.")
	case errors.Is(err, app.ErrDuplicateGone):
		return Userf("Essa linha não está mais disponível (já voltou, ou a lista saiu da memória).")
	case errors.Is(err, app.ErrNotPending), errors.Is(err, app.ErrNotFound):
		return Userf("Essa linha não está mais na importação pendente.")
	}
	return importError(err, opt)
}

// ---- 🏷️ lista de categorias ----

func groupButtonText(g app.ImportGroup) string {
	return fmt.Sprintf("%s %s · %d · %s", kindIcon(g.Kind), g.Label(), g.Count, money.Format(g.Cents))
}

func (h *importHandlers) showGroups(ctx context.Context, c *Ctx, id int64) error {
	groups, err := h.rv.Groups(ctx, id)
	if err != nil {
		return importError(err, h.opt)
	}
	var rows [][]Button
	for _, g := range groups {
		rows = append(rows, []Button{{Text: groupButtonText(g),
			Data: impData(impGroup, itoa(id), kindCode(g.Kind), itoa(g.CategoryID), "0")}})
	}
	rows = append(rows, []Button{{Text: "◀️ Resumo", Data: impID(impShow, id)}})
	return c.Edit(ctx, Reply{Text: "🏷️ <b>Revisar por categoria</b>\nToque numa categoria para ver as linhas, trocar a categoria de uma " +
		"ou mover todas. Cada troca ensina a regra para as próximas importações.", Buttons: rows})
}

// ---- 🏷️ uma categoria ----

func (h *importHandlers) showGroup(ctx context.Context, c *Ctx, id int64, kind app.Kind, cat int64, page int) error {
	g, lines, err := h.rv.Group(ctx, id, kind, cat, page)
	if err != nil {
		return importError(err, h.opt)
	}
	if g.Count == 0 {
		return h.showGroups(ctx, c, id) // ficou vazia
	}
	pages := (g.Count + app.ImportReviewPage - 1) / app.ImportReviewPage
	page = max(0, min(page, pages-1))
	var b strings.Builder
	fmt.Fprintf(&b, "🏷️ <b>%s</b> · %s · %s", html.EscapeString(g.Label()), countOf(g.Count, "linha", "linhas"), money.Format(g.Cents))
	if pages > 1 {
		fmt.Fprintf(&b, " · pág. %d/%d", page+1, pages)
	}
	b.WriteString("\n")
	var nums []Button
	for i, l := range lines {
		n := page*app.ImportReviewPage + i + 1
		fmt.Fprintf(&b, "\n%d. %s · %s · %s", n, l.Day.Format("02/01"), money.Format(l.AmountCents), html.EscapeString(l.Description))
		nums = append(nums, Button{Text: "✏️ " + strconv.Itoa(n), Data: impData(impLine, itoa(id), itoa(l.ID), itoa(cat), strconv.Itoa(page))})
	}
	b.WriteString("\n\nToque no número para trocar a categoria de uma linha.")
	var rows [][]Button
	for i := 0; i < len(nums); i += 4 {
		rows = append(rows, nums[i:min(i+4, len(nums))])
	}
	var nav []Button
	if page > 0 {
		nav = append(nav, Button{Text: "◀️ Anteriores", Data: impData(impGroup, itoa(id), kindCode(kind), itoa(cat), strconv.Itoa(page-1))})
	}
	if page < pages-1 {
		nav = append(nav, Button{Text: "Próximas ▶️", Data: impData(impGroup, itoa(id), kindCode(kind), itoa(cat), strconv.Itoa(page+1))})
	}
	if len(nav) > 0 {
		rows = append(rows, nav)
	}
	rows = append(rows, []Button{
		{Text: "🏷️ Mover todas", Data: impData(impMove, itoa(id), kindCode(kind), itoa(cat))},
		{Text: "◀️ Categorias", Data: impID(impReview, id)},
	})
	return c.Edit(ctx, Reply{Text: b.String(), Buttons: rows})
}

// ---- escolher a categoria de uma linha ----

func (h *importHandlers) pickLineRoot(ctx context.Context, c *Ctx, id, tx, cat int64, page int) error {
	kind, desc, err := h.rv.LineKind(ctx, id, tx)
	if err != nil {
		return reviewError(err, h.opt)
	}
	cats, err := h.l.Categories(ctx, kind)
	if err != nil {
		return err
	}
	base := []string{itoa(id), itoa(tx), itoa(cat), strconv.Itoa(page)}
	btns := categoryRootButtons(cats, cat,
		func(r int64) string { return impData(append([]string{impLineRoot}, append(base, itoa(r))...)...) },
		func(n int64) string { return impData(append([]string{impLineSet}, append(base, itoa(n))...)...) })
	rows := grid2(btns)
	rows = append(rows, []Button{{Text: "◀️ Voltar", Data: impData(impGroup, itoa(id), kindCode(kind), itoa(cat), strconv.Itoa(page))}})
	return c.Edit(ctx, Reply{Text: "🏷️ <b>Categoria de</b> " + html.EscapeString(desc), Buttons: rows})
}

func (h *importHandlers) pickLineChild(ctx context.Context, c *Ctx, id, tx, cat int64, page int, root int64) error {
	kind, desc, err := h.rv.LineKind(ctx, id, tx)
	if err != nil {
		return reviewError(err, h.opt)
	}
	cats, err := h.l.Categories(ctx, kind)
	if err != nil {
		return err
	}
	base := []string{itoa(id), itoa(tx), itoa(cat), strconv.Itoa(page)}
	btns, rootName := categoryChildButtons(cats, cat, root,
		func(n int64) string { return impData(append([]string{impLineSet}, append(base, itoa(n))...)...) })
	if rootName == "" {
		return Userf("Essa categoria não está mais disponível.")
	}
	rows := grid2(btns)
	rows = append(rows, []Button{{Text: "◀️ Voltar", Data: impData(append([]string{impLine}, base...)...)}})
	return c.Edit(ctx, Reply{Text: "🏷️ <b>" + html.EscapeString(rootName) + "</b> · " + html.EscapeString(desc), Buttons: rows})
}

// ---- mover a categoria inteira ----

func (h *importHandlers) pickMoveRoot(ctx context.Context, c *Ctx, id int64, kind app.Kind, cat int64) error {
	g, _, err := h.rv.Group(ctx, id, kind, cat, 0)
	if err != nil {
		return importError(err, h.opt)
	}
	if g.Count == 0 {
		return h.showGroups(ctx, c, id)
	}
	cats, err := h.l.Categories(ctx, kind)
	if err != nil {
		return err
	}
	k := kindCode(kind)
	btns := categoryRootButtons(cats, cat,
		func(r int64) string { return impData(impMoveRoot, itoa(id), k, itoa(cat), itoa(r)) },
		func(n int64) string { return impData(impMoveSet, itoa(id), k, itoa(cat), itoa(n)) })
	rows := grid2(btns)
	rows = append(rows, []Button{{Text: "◀️ Voltar", Data: impData(impGroup, itoa(id), k, itoa(cat), "0")}})
	what := "a linha"
	if g.Count > 1 {
		what = fmt.Sprintf("as %d linhas", g.Count)
	}
	return c.Edit(ctx, Reply{Text: fmt.Sprintf("🏷️ <b>Mover %s de %s para…</b>\nCada descrição vira uma regra para as próximas importações.",
		what, html.EscapeString(g.Label())), Buttons: rows})
}

func (h *importHandlers) pickMoveChild(ctx context.Context, c *Ctx, id int64, kind app.Kind, cat, root int64) error {
	cats, err := h.l.Categories(ctx, kind)
	if err != nil {
		return err
	}
	k := kindCode(kind)
	btns, rootName := categoryChildButtons(cats, cat, root,
		func(n int64) string { return impData(impMoveSet, itoa(id), k, itoa(cat), itoa(n)) })
	if rootName == "" {
		return Userf("Essa categoria não está mais disponível.")
	}
	rows := grid2(btns)
	rows = append(rows, []Button{{Text: "◀️ Voltar", Data: impData(impMove, itoa(id), k, itoa(cat))}})
	return c.Edit(ctx, Reply{Text: "🏷️ <b>Mover para " + html.EscapeString(rootName) + "</b>", Buttons: rows})
}

// ---- 🔁 repetidos ----

func (h *importHandlers) showDuplicates(ctx context.Context, c *Ctx, id int64) error {
	s, err := h.im.Summary(ctx, id)
	if err != nil {
		return importError(err, h.opt)
	}
	if len(s.Duplicates) == 0 {
		return c.Answer(ctx, "A lista saiu da memória (o bot reiniciou).")
	}
	var b strings.Builder
	b.WriteString("🔁 <b>Ficaram de fora por já estarem no bot</b>\n")
	var btns []Button
	for i, d := range s.Duplicates {
		state := "parecido com um lançamento"
		switch {
		case d.Included:
			state = "✅ incluída"
		case !d.Similar:
			state = "já importada antes"
		}
		fmt.Fprintf(&b, "\n%d. %s · %s · %s · %s", i+1, d.Day.Format("02/01"), money.Format(d.AmountCents),
			html.EscapeString(d.Description), state)
		if d.Similar && !d.Included && s.Status == "pending" {
			btns = append(btns, Button{Text: "➕ " + strconv.Itoa(i+1), Data: impData(impDupInclude, itoa(id), strconv.Itoa(i))})
		}
	}
	if len(btns) > 0 {
		b.WriteString("\n\nSe for mesmo outro lançamento (ex.: duas compras iguais), toque em ➕ para incluir.")
	}
	var rows [][]Button
	for i := 0; i < len(btns); i += 4 {
		rows = append(rows, btns[i:min(i+4, len(btns))])
	}
	rows = append(rows, []Button{{Text: "◀️ Resumo", Data: impID(impShow, id)}})
	return c.Edit(ctx, Reply{Text: b.String(), Buttons: rows})
}
