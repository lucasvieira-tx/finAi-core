package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"codeberg.org/go-pdf/fpdf"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
	"github.com/lucasvieira-tx/finAi-core/internal/app"
	"github.com/lucasvieira-tx/finAi-core/internal/statement"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// statementPDF gera um extrato falso: cabeçalho com dados pessoais, uma linha por item de rows
// (cada item: colunas data, descrição, valor) e rodapé.
func statementPDF(t *testing.T, rows [][]string) []byte {
	t.Helper()
	f := fpdf.New("P", "mm", "A4", "")
	f.AddUTF8FontFromBytes("go", "", goregular.TTF)
	f.SetAutoPageBreak(true, 15)
	f.AddPage()
	f.SetFont("go", "", 8)
	for _, h := range []string{"Banco Exemplo S.A.", "JOÃO LUCAS VIEIRA", "CPF 123.456.789-01", "Agência 0001 Conta 12345678-9", ""} {
		f.CellFormat(170, 4, h, "", 1, "", false, 0, "")
	}
	for _, r := range rows {
		f.CellFormat(25, 4, r[0], "", 0, "", false, 0, "")
		f.CellFormat(110, 4, r[1], "", 0, "", false, 0, "")
		f.CellFormat(35, 4, r[2], "", 1, "R", false, 0, "")
	}
	f.CellFormat(170, 4, "SAC 0800 123 4567", "", 1, "", false, 0, "")
	var b bytes.Buffer
	if err := f.Output(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// importAI responde a cada bloco com o que answer devolver para cada linha a importar.
type importAI struct {
	calls  int
	users  []string
	answer func(n int, text string) map[string]any   // nil: a IA ignora a linha
	extra  func(lines map[int]string) map[string]any // campos de topo (saldo final); nil = nenhum
	err    error
}

var reLine = regexp.MustCompile(`(?m)^L(\d+): (.*)$`)

func (f *importAI) Structured(_ context.Context, req ai.Request, out any) error {
	f.calls++
	f.users = append(f.users, req.User)
	if f.err != nil {
		return f.err
	}
	if req.Purpose != ai.PurposeImport || req.Timeout == 0 {
		return fmt.Errorf("requisição inesperada: %q, timeout %v", req.Purpose, req.Timeout)
	}
	body := req.User
	if _, after, ok := strings.Cut(body, "Linhas a importar:\n"); ok {
		body = after
	}
	items := []map[string]any{}
	lines := map[int]string{}
	for _, m := range reLine.FindAllStringSubmatch(body, -1) {
		n, _ := strconv.Atoi(m[1])
		lines[n] = m[2]
		if it := f.answer(n, m[2]); it != nil {
			it["line"] = n
			items = append(items, it)
		}
	}
	res := map[string]any{"movements": items, "closing_balance": "", "closing_balance_line": 0, "closing_balance_date": ""}
	if f.extra != nil {
		for k, v := range f.extra(lines) {
			res[k] = v
		}
	}
	b, _ := json.Marshal(res)
	return json.Unmarshal(b, out)
}

func item(date time.Time, amount, kind, desc, tag string) map[string]any {
	return map[string]any{"date": date.Format("2006-01-02"), "amount": amount, "kind": kind, "description": desc, "category_tag": tag}
}

// answerByText: a IA "lê" a linha e devolve o movimento certo para os textos conhecidos.
func answerByText(days map[string]time.Time) func(int, string) map[string]any {
	return func(_ int, text string) map[string]any {
		switch {
		case strings.Contains(text, "SALDO"):
			return nil
		case strings.Contains(text, "IFOOD"):
			return item(days["ifood"], "89,90", "expense", "iFood", "alimentacao")
		case strings.Contains(text, "PIX ENVIADO"):
			return item(days["pix"], "45,90", "expense", "Pix enviado", "outros")
		case strings.Contains(text, "SALARIO"):
			return item(days["salario"], "5.000,00", "income", "Salário", "salario")
		case strings.Contains(text, "UBER"):
			return item(days["uber"], "23,10", "expense", "Uber", "transporte")
		case strings.Contains(text, "INVENTADO"):
			return item(days["uber"], "999,99", "expense", "?", "outros") // valor que não está na linha
		case strings.Contains(text, "FUTURO"):
			return item(days["futuro"], "10,00", "expense", "?", "outros")
		}
		return nil
	}
}

func newImporter(t *testing.T, client app.StructuredAI) (*app.Importer, *app.Ledger, *postgres.Store) {
	t.Helper()
	l, s := newLedger(t)
	return app.NewImporter(l, s, client, time.UTC, app.ImporterOptions{OwnerNames: []string{"João Lucas Vieira"}}), l, s
}

func ddmm(t time.Time) string { return t.Format("02/01") }

func TestImportFlow(t *testing.T) {
	now := time.Now().UTC()
	days := map[string]time.Time{
		"ifood": now.AddDate(0, 0, -20), "pix": now.AddDate(0, 0, -15), "salario": now.AddDate(0, 0, -10),
		"uber": now.AddDate(0, 0, -5), "futuro": now.AddDate(0, 0, 3),
	}
	fake := &importAI{answer: answerByText(days)}
	im, l, store := newImporter(t, fake)
	ctx := t.Context()

	// regra aprendida "uber trip" → Lazer: vence a sugestão da IA (Transporte)
	cats, err := l.Categories(ctx, app.KindExpense)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cats {
		if c.Tag == "lazer" {
			if err := store.UpsertCategoryRule(ctx, sqlcgen.UpsertCategoryRuleParams{Kind: "expense", Pattern: app.RulePattern("UBER *TRIP"), CategoryID: c.ID}); err != nil {
				t.Fatal(err)
			}
		}
	}

	pdf := statementPDF(t, [][]string{
		{ddmm(days["ifood"].AddDate(0, 0, -1)), "SALDO ANTERIOR", "1.000,00"},
		{ddmm(days["ifood"]), "COMPRA CARTAO **** 1234 IFOOD *RESTAURANTE", "-89,90"},
		{ddmm(days["pix"]), "PIX ENVIADO MARIA DA SILVA", "-45,90"},
		{ddmm(days["salario"]), "SALARIO EMPRESA X LTDA", "5.000,00"},
		{ddmm(days["uber"]), "UBER *TRIP", "-23,10"},
		{ddmm(days["uber"]), "LINHA COM VALOR INVENTADO", "-12,00"},
		{ddmm(days["uber"]), "LINHA FUTURO", "-10,00"},
		{ddmm(days["uber"]), "TARIFA QUE A IA ESQUECEU", "-7,50"},
		{ddmm(days["uber"]), "SALDO FINAL", "5.828,70"},
	})

	d, err := im.Read(ctx, app.ImportFile{Data: pdf, Caption: "@carteira"})
	if err != nil {
		t.Fatal(err)
	}
	if d.Account == nil || d.Account.Tag != "carteira" || len(d.Statement.Lines) != 9 || fake.calls != 0 {
		t.Fatalf("draft: conta %+v, %d linhas, %d chamadas à IA", d.Account, len(d.Statement.Lines), fake.calls)
	}

	sum, err := im.Categorize(ctx, d.Key)
	if err != nil {
		t.Fatal(err)
	}
	if fake.calls != 1 {
		t.Errorf("chamadas à IA = %d", fake.calls)
	}
	// o que foi para a IA: sem nome, CPF, conta, cartão nem o nome de quem recebeu o Pix
	for _, secret := range []string{"JOÃO", "VIEIRA", "123.456.789", "12345678-9", "MARIA", "1234 ", "0800"} {
		if strings.Contains(fake.users[0], secret) {
			t.Errorf("a IA recebeu %q", secret)
		}
	}
	if sum.ID == 0 || sum.Status != "pending" || sum.Count != 4 || sum.ExpenseCts != 8990+4590+2310 || sum.IncomeCts != 500000 {
		t.Fatalf("resumo = %+v", sum)
	}
	if sum.FailedCount != 3 || len(sum.Failed) != 3 {
		t.Fatalf("não entendidas = %d %+v", sum.FailedCount, sum.Failed)
	}
	for i, want := range []string{"INVENTADO", "FUTURO", "ESQUECEU"} {
		if !strings.Contains(sum.Failed[i].Text, want) {
			t.Errorf("Failed[%d] = %q, want …%s…", i, sum.Failed[i].Text, want)
		}
	}
	byCat := map[string]int64{}
	for _, c := range sum.Categories {
		byCat[c.Name] = c.Cents
	}
	if byCat["Lazer"] != 2310 || byCat["Alimentação"] != 8990 || byCat["Salário"] != 500000 || byCat["Outros"] != 4590 {
		t.Errorf("categorias = %+v", sum.Categories)
	}

	// pendente: fora do saldo e do extrato
	bal := func() int64 {
		bs, err := l.Balances(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var total int64
		for _, b := range bs {
			total += b.Cents
		}
		return total
	}
	if got := bal(); got != 0 {
		t.Errorf("saldo com a importação pendente = %d", got)
	}

	// a descrição gravada é a original, sem a data e o valor (e sem máscara)
	if items, _, err := l.Statement(ctx, 0, 50); err != nil || len(items) != 0 {
		t.Errorf("extrato com a importação pendente: %d itens, %v", len(items), err)
	}

	if n, err := im.Confirm(ctx, sum.ID); err != nil || n != 4 {
		t.Fatalf("Confirm = %d, %v", n, err)
	}
	if _, err := im.Confirm(ctx, sum.ID); !errors.Is(err, app.ErrImportNotPending) {
		t.Errorf("Confirm de novo: %v", err)
	}
	if got, want := bal(), int64(500000-8990-4590-2310); got != want {
		t.Errorf("saldo = %d, want %d", got, want)
	}
	items, _, err := l.Statement(ctx, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	descs := map[string]bool{}
	for _, it := range items {
		descs[it.Description] = true
	}
	for _, want := range []string{"COMPRA CARTAO **** 1234 IFOOD *RESTAURANTE", "PIX ENVIADO MARIA DA SILVA", "SALARIO EMPRESA X LTDA", "UBER *TRIP"} {
		if !descs[want] {
			t.Errorf("extrato sem %q: %v", want, descs)
		}
	}

	// mesmo arquivo: recusado
	var already *app.AlreadyImportedError
	if _, err := im.Read(ctx, app.ImportFile{Data: pdf}); !errors.As(err, &already) || already.ID != sum.ID {
		t.Errorf("Read de novo: %v", err)
	}

	list, err := im.Imports(ctx)
	if err != nil || len(list) != 1 || list[0].Count != 4 || list[0].Status != "confirmed" || list[0].AccountName != "Carteira" {
		t.Fatalf("Imports = %+v, %v", list, err)
	}

	if n, err := im.Undo(ctx, sum.ID); err != nil || n != 4 {
		t.Fatalf("Undo = %d, %v", n, err)
	}
	if got := bal(); got != 0 {
		t.Errorf("saldo depois de desfazer = %d", got)
	}
	if _, err := im.Undo(ctx, sum.ID); !errors.Is(err, app.ErrImportNotUndoable) {
		t.Errorf("Undo de novo: %v", err)
	}
	// desfeita, o arquivo pode entrar de novo
	if _, err := im.Read(ctx, app.ImportFile{Data: pdf, Caption: "@carteira"}); err != nil {
		t.Errorf("Read depois de desfazer: %v", err)
	}
}

func TestImportDedupeAndCancel(t *testing.T) {
	now := time.Now().UTC()
	days := map[string]time.Time{"ifood": now.AddDate(0, 0, -6), "pix": now.AddDate(0, 0, -4), "uber": now.AddDate(0, 0, -2)}
	fake := &importAI{answer: answerByText(days)}
	im, l, _ := newImporter(t, fake)
	ctx := t.Context()

	first := statementPDF(t, [][]string{
		{ddmm(days["ifood"]), "IFOOD *RESTAURANTE", "-89,90"},
		{ddmm(days["pix"]), "PIX ENVIADO MARIA DA SILVA", "-45,90"},
	})
	d, err := im.Read(ctx, app.ImportFile{Data: first})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := im.Categorize(ctx, d.Key); !errors.Is(err, app.ErrImportNoAccount) {
		t.Fatalf("sem conta: %v", err)
	}
	accs, _ := l.Accounts(ctx)
	if _, err := im.SetDraftAccount(ctx, d.Key, accs[0].ID); err != nil {
		t.Fatal(err)
	}
	s1, err := im.Categorize(ctx, d.Key)
	if err != nil || s1.Count != 2 {
		t.Fatalf("1ª importação: %+v, %v", s1, err)
	}
	if _, err := im.Categorize(ctx, d.Key); !errors.Is(err, app.ErrDraftNotFound) {
		t.Errorf("rascunho depois de categorizar: %v", err)
	}
	if _, err := im.Confirm(ctx, s1.ID); err != nil {
		t.Fatal(err)
	}

	// um gasto lançado à mão no bot, no mesmo dia e valor, com descrição parecida
	if _, err := l.Add(ctx, app.AddInput{Kind: app.KindExpense, AmountCents: 2310, Description: "uber", Source: app.SourceCommand,
		OccurredAt: days["uber"].Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}

	// 2º extrato sobreposto: o Pix já veio na 1ª, o Uber já estava no bot; duas compras iguais no
	// mesmo dia contam como duas
	second := statementPDF(t, [][]string{
		{ddmm(days["pix"]), "PIX ENVIADO MARIA DA SILVA", "-45,90"},
		{ddmm(days["uber"]), "UBER *TRIP", "-23,10"},
		{ddmm(days["uber"]), "UBER *TRIP", "-23,10"},
	})
	d2, err := im.Read(ctx, app.ImportFile{Data: second, Caption: "@" + accs[0].Tag + " #lazer"})
	if err != nil {
		t.Fatal(err)
	}
	s2, err := im.Categorize(ctx, d2.Key)
	if err != nil {
		t.Fatal(err)
	}
	if s2.Count != 1 || s2.Skipped != 2 || len(s2.Categories) != 1 || s2.Categories[0].Name != "Lazer" {
		t.Fatalf("2ª importação = %+v", s2)
	}

	if err := im.Cancel(ctx, s2.ID); err != nil {
		t.Fatal(err)
	}
	if err := im.Cancel(ctx, s2.ID); !errors.Is(err, app.ErrImportNotPending) {
		t.Errorf("Cancel de novo: %v", err)
	}
	if list, _ := im.Imports(ctx); len(list) != 1 {
		t.Errorf("Imports depois de cancelar: %+v", list)
	}
	// cancelada, o mesmo arquivo entra de novo
	if _, err := im.Read(ctx, app.ImportFile{Data: second}); err != nil {
		t.Errorf("Read depois de cancelar: %v", err)
	}
}

func TestImportChunks(t *testing.T) {
	now := time.Now().UTC()
	day := now.AddDate(0, 0, -3)
	var rows [][]string
	for i := range 230 {
		rows = append(rows, []string{ddmm(day), fmt.Sprintf("COMPRA LOJA%03d", i), fmt.Sprintf("-%d,00", i+1)})
	}
	fake := &importAI{}
	fake.answer = func(_ int, text string) map[string]any {
		amount := text[strings.LastIndex(text, "-")+1:]
		return item(day, amount, "expense", "loja", "compras")
	}
	im, _, _ := newImporter(t, fake)
	ctx := t.Context()
	d, err := im.Read(ctx, app.ImportFile{Data: statementPDF(t, rows), Caption: "@carteira"})
	if err != nil {
		t.Fatal(err)
	}
	sum, err := im.Categorize(ctx, d.Key)
	if err != nil {
		t.Fatal(err)
	}
	if fake.calls != 3 || sum.Count != 230 || sum.FailedCount != 0 {
		t.Fatalf("chamadas %d, resumo %+v", fake.calls, sum)
	}
	if !strings.Contains(fake.users[1], "Contexto (não devolva estas linhas):\nL93:") {
		t.Errorf("2º bloco sem o contexto esperado:\n%.300s", fake.users[1])
	}
}

func TestImportErrors(t *testing.T) {
	im, _, _ := newImporter(t, &importAI{answer: func(int, string) map[string]any { return nil }})
	ctx := t.Context()
	if _, err := im.Read(ctx, app.ImportFile{Data: []byte("não é pdf")}); !errors.Is(err, statement.ErrNotPDF) {
		t.Errorf("não PDF: %v", err)
	}
	if _, err := im.Read(ctx, app.ImportFile{Data: make([]byte, app.MaxImportBytes+1)}); !errors.Is(err, app.ErrImportTooBig) {
		t.Errorf("grande: %v", err)
	}
	pdf := statementPDF(t, [][]string{{"01/12", "X", "-1,00"}})
	var nf *app.AccountNotFoundError
	if _, err := im.Read(ctx, app.ImportFile{Data: pdf, Caption: "@naoexiste"}); !errors.As(err, &nf) {
		t.Errorf("conta inexistente: %v", err)
	}
	var cnf *app.CategoryNotFoundError
	if _, err := im.Read(ctx, app.ImportFile{Data: pdf, Caption: "#naoexiste"}); !errors.As(err, &cnf) {
		t.Errorf("categoria inexistente: %v", err)
	}
	if _, err := im.Categorize(ctx, "nada"); !errors.Is(err, app.ErrDraftNotFound) {
		t.Errorf("rascunho inexistente: %v", err)
	}

	// a IA não devolve nada: nenhuma importação é criada, e a linha vai para "não entendi"
	d, err := im.Read(ctx, app.ImportFile{Data: pdf, Caption: "@carteira"})
	if err != nil {
		t.Fatal(err)
	}
	sum, err := im.Categorize(ctx, d.Key)
	if err != nil || sum.ID != 0 || sum.FailedCount != 1 {
		t.Errorf("nada a importar: %+v, %v", sum, err)
	}

	off := app.NewImporter(nil, nil, nil, time.UTC, app.ImporterOptions{})
	if _, err := off.Read(ctx, app.ImportFile{Data: pdf}); !errors.Is(err, app.ErrImportOff) {
		t.Errorf("sem IA: %v", err)
	}
}
