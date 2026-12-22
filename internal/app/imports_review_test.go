package app_test

import (
	"errors"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

func TestImportReview(t *testing.T) {
	now := time.Now().UTC()
	days := map[string]time.Time{"ifood": now.AddDate(0, 0, -6), "pix": now.AddDate(0, 0, -4), "uber": now.AddDate(0, 0, -2)}
	fake := &importAI{answer: answerByText(days)}
	im, l, store := newImporter(t, fake)
	ctx := t.Context()
	accs, _ := l.Accounts(ctx)

	// já no bot: um Uber igual (vai ficar de fora como "parecido")
	if _, err := l.Add(ctx, app.AddInput{Kind: app.KindExpense, AmountCents: 2310, Description: "uber", Source: app.SourceCommand,
		OccurredAt: days["uber"].Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	pdf := statementPDF(t, [][]string{
		{ddmm(days["ifood"]), "IFOOD *RESTAURANTE", "-89,90"},
		{ddmm(days["pix"]), "PIX ENVIADO MARIA DA SILVA", "-45,90"},
		{ddmm(days["pix"]), "PIX ENVIADO JOSE SOUZA", "-45,90"},
		{ddmm(days["uber"]), "UBER *TRIP", "-23,10"},
	})
	d, err := im.Read(ctx, app.ImportFile{Data: pdf, Caption: "@" + accs[0].Tag})
	if err != nil {
		t.Fatal(err)
	}
	s, err := im.Categorize(ctx, d.Key)
	if err != nil {
		t.Fatal(err)
	}
	if s.Count != 3 || s.Skipped != 1 || len(s.Duplicates) != 1 || !s.Duplicates[0].Similar {
		t.Fatalf("resumo = %+v", s)
	}

	groups, err := im.Groups(ctx, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 || groups[0].Label() != "Outros" || groups[0].Count != 2 || groups[0].Cents != 9180 ||
		groups[1].Label() != "Alimentação" {
		t.Fatalf("grupos = %+v", groups)
	}
	outros, alim := groups[0], groups[1]

	// uma linha: Alimentação → Delivery, e a regra fica aprendida
	g, lines, err := im.Group(ctx, s.ID, app.KindExpense, alim.CategoryID, 0)
	if err != nil || g.Count != 1 || len(lines) != 1 || lines[0].Description != "IFOOD *RESTAURANTE" || lines[0].AmountCents != 8990 {
		t.Fatalf("Group = %+v %+v %v", g, lines, err)
	}
	delivery := catID(t, l, app.KindExpense, "Delivery")
	v, err := im.SetLineCategory(ctx, s.ID, lines[0].ID, delivery)
	if err != nil || v.CategoryID != delivery {
		t.Fatalf("SetLineCategory = %+v, %v", v, err)
	}
	if r, err := store.GetCategoryRule(ctx, sqlcgen.GetCategoryRuleParams{Kind: "expense", Pattern: app.RulePattern("IFOOD *RESTAURANTE")}); err != nil || r.CategoryID != delivery {
		t.Errorf("regra do iFood = %+v, %v", r, err)
	}
	if g, lines, err := im.Group(ctx, s.ID, app.KindExpense, alim.CategoryID, 0); err != nil || g.Count != 0 || lines != nil {
		t.Errorf("Alimentação depois de mover a linha = %+v %+v %v", g, lines, err)
	}
	if _, err := im.SetLineCategory(ctx, s.ID+1000, lines[0].ID, delivery); !errors.Is(err, app.ErrNotFound) {
		t.Errorf("linha de outra importação: %v", err)
	}

	// a categoria inteira: Outros → Lazer, uma regra por descrição
	lazer := catID(t, l, app.KindExpense, "Lazer")
	if _, err := im.MoveCategory(ctx, s.ID, app.KindExpense, outros.CategoryID, catID(t, l, app.KindIncome, "Salário")); !errors.Is(err, app.ErrWrongCategory) {
		t.Errorf("mover para categoria de receita: %v", err)
	}
	n, err := im.MoveCategory(ctx, s.ID, app.KindExpense, outros.CategoryID, lazer)
	if err != nil || n != 2 {
		t.Fatalf("MoveCategory = %d, %v", n, err)
	}
	for _, desc := range []string{"PIX ENVIADO MARIA DA SILVA", "PIX ENVIADO JOSE SOUZA"} {
		if r, err := store.GetCategoryRule(ctx, sqlcgen.GetCategoryRuleParams{Kind: "expense", Pattern: app.RulePattern(desc)}); err != nil || r.CategoryID != lazer {
			t.Errorf("regra de %q = %+v, %v", desc, r, err)
		}
	}
	groups, _ = im.Groups(ctx, s.ID)
	if len(groups) != 2 || groups[0].Label() != "Lazer" || groups[0].Count != 2 || groups[1].Label() != "Alimentação › Delivery" {
		t.Errorf("grupos depois de mover = %+v", groups)
	}

	// o Uber repetido volta para a importação, uma vez só
	dup, err := im.IncludeDuplicate(ctx, s.ID, 0)
	if err != nil || !dup.Included || dup.AmountCents != 2310 {
		t.Fatalf("IncludeDuplicate = %+v, %v", dup, err)
	}
	if _, err := im.IncludeDuplicate(ctx, s.ID, 0); !errors.Is(err, app.ErrDuplicateGone) {
		t.Errorf("incluir de novo: %v", err)
	}
	s, _ = im.Summary(ctx, s.ID)
	if s.Count != 4 || s.Skipped != 0 || !s.Duplicates[0].Included {
		t.Errorf("resumo depois de incluir = %+v", s)
	}

	// confirmada: nada mais muda
	if _, err := im.Confirm(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := im.Groups(ctx, s.ID); !errors.Is(err, app.ErrImportNotPending) {
		t.Errorf("Groups depois de confirmar: %v", err)
	}
	if _, err := im.MoveCategory(ctx, s.ID, app.KindExpense, lazer, delivery); !errors.Is(err, app.ErrImportNotPending) {
		t.Errorf("MoveCategory depois de confirmar: %v", err)
	}
	if _, err := im.IncludeDuplicate(ctx, s.ID, 0); !errors.Is(err, app.ErrDuplicateGone) {
		t.Errorf("IncludeDuplicate depois de confirmar: %v", err)
	}
	bals, _ := l.Balances(ctx)
	if bals[0].Cents != -(8990 + 4590 + 4590 + 2310 + 2310) {
		t.Errorf("saldo = %d", bals[0].Cents)
	}
}

func TestImportReviewHashDuplicateStaysOut(t *testing.T) {
	now := time.Now().UTC()
	days := map[string]time.Time{"pix": now.AddDate(0, 0, -4), "ifood": now.AddDate(0, 0, -3)}
	im, l, _ := newImporter(t, &importAI{answer: answerByText(days)})
	ctx := t.Context()
	accs, _ := l.Accounts(ctx)
	caption := "@" + accs[0].Tag

	first := statementPDF(t, [][]string{{ddmm(days["pix"]), "PIX ENVIADO MARIA DA SILVA", "-45,90"}})
	d, _ := im.Read(ctx, app.ImportFile{Data: first, Caption: caption})
	s, err := im.Categorize(ctx, d.Key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := im.Confirm(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	second := statementPDF(t, [][]string{
		{ddmm(days["pix"]), "PIX ENVIADO MARIA DA SILVA", "-45,90"},
		{ddmm(days["ifood"]), "IFOOD *RESTAURANTE", "-89,90"},
	})
	d, _ = im.Read(ctx, app.ImportFile{Data: second, Caption: caption})
	s, err = im.Categorize(ctx, d.Key)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Duplicates) != 1 || s.Duplicates[0].Similar {
		t.Fatalf("repetidos = %+v", s.Duplicates)
	}
	if _, err := im.IncludeDuplicate(ctx, s.ID, 0); !errors.Is(err, app.ErrDuplicateGone) {
		t.Errorf("a mesma linha de outra importação voltou: %v", err)
	}
}
