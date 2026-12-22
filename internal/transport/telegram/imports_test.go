package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"codeberg.org/go-pdf/fpdf"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

// extratoPDF gera um extrato falso com cabeçalho pessoal e as linhas dadas (data, descrição, valor).
func extratoPDF(t *testing.T, rows [][3]string) []byte {
	t.Helper()
	f := fpdf.New("P", "mm", "A4", "")
	f.AddUTF8FontFromBytes("go", "", goregular.TTF)
	f.AddPage()
	f.SetFont("go", "", 8)
	for _, h := range []string{"JOÃO LUCAS VIEIRA", "CPF 123.456.789-01", "Agência 0001 Conta 12345678-9", ""} {
		f.CellFormat(170, 4, h, "", 1, "", false, 0, "")
	}
	for _, r := range rows {
		f.CellFormat(25, 4, r[0], "", 0, "", false, 0, "")
		f.CellFormat(110, 4, r[1], "", 0, "", false, 0, "")
		f.CellFormat(35, 4, r[2], "", 1, "R", false, 0, "")
	}
	var b bytes.Buffer
	if err := f.Output(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// statementAI "lê" cada linha: o valor é o último da linha; "-" = despesa. Linhas com
// "ESQUECIDA" ficam de fora (vão para "não entendi").
type statementAI struct {
	day   time.Time
	calls int
	err   error
}

var reTestLine = regexp.MustCompile(`(?m)^L(\d+): (.*?)(-?)([\d.]+,\d{2})$`)

func (f *statementAI) Structured(_ context.Context, req ai.Request, out any) error {
	f.calls++
	if f.err != nil {
		return f.err
	}
	items := []map[string]any{}
	res := map[string]any{"closing_balance": "", "closing_balance_line": 0, "closing_balance_date": ""}
	for _, m := range reTestLine.FindAllStringSubmatch(req.User, -1) {
		if strings.Contains(m[2], "ESQUECIDA") {
			continue
		}
		if strings.Contains(m[2], "SALDO FINAL") { // o saldo final não é movimento
			n, _ := strconv.Atoi(m[1])
			res["closing_balance"], res["closing_balance_line"], res["closing_balance_date"] = m[3]+m[4], n, f.day.Format("2006-01-02")
			continue
		}
		n, _ := strconv.Atoi(m[1])
		kind := "income"
		if m[3] == "-" {
			kind = "expense"
		}
		items = append(items, map[string]any{"line": n, "date": f.day.Format("2006-01-02"), "amount": m[4], "kind": kind,
			"description": "x", "category_tag": "outros"})
	}
	res["movements"] = items
	b, _ := json.Marshal(res)
	return json.Unmarshal(b, out)
}

func (b *ledgerBot) withImports(t *testing.T, client app.StructuredAI) {
	t.Helper()
	im := app.NewImporter(b.l, b.store, client, b.loc, app.ImporterOptions{OwnerNames: []string{"João Lucas Vieira"}})
	RegisterImports(b.d, im, b.l, b.loc, ImportOptions{OwnerNamesSet: true, MaxLines: 1000})
}

// file manda um arquivo (documento) com a legenda.
func (b *ledgerBot) file(t *testing.T, fileID, name, mime, caption string, data []byte) []sent {
	t.Helper()
	b.client.addFile(fileID, data)
	b.nextID++
	before := len(b.client.all())
	b.d.Dispatch(t.Context(), Request{UpdateID: b.nextID, UserID: owner, ChatID: 99, MessageID: int(b.nextID), Caption: caption,
		Text: caption, Media: &Media{Kind: MediaFile, FileID: fileID, FileUniqueID: "u" + fileID, MIME: mime, FileName: name, Size: int64(len(data))}})
	return b.client.all()[before:]
}

func kinds(out []sent) string {
	k := make([]string, len(out))
	for i, s := range out {
		k[i] = s.Kind
	}
	return strings.Join(k, ",")
}

func TestImportPDFFlow(t *testing.T) {
	b := newLedgerBot(t)
	day := time.Now().In(b.loc).AddDate(0, 0, -3)
	fake := &statementAI{day: day}
	b.withImports(t, fake)
	dm := day.Format("02/01")
	pdf := extratoPDF(t, [][3]string{
		{dm, "PIX ENVIADO MARIA DA SILVA", "-45,90"},
		{dm, "IFOOD *RESTAURANTE", "-89,90"},
		{dm, "SALARIO EMPRESA X LTDA", "5.000,00"},
		{dm, "LINHA ESQUECIDA", "-7,50"},
	})

	// sem @conta: pergunta a conta
	r := one(t, b.file(t, "f1", "extrato.pdf", "application/pdf", "", pdf))
	mustContain(t, r.Reply.Text, "Li o extrato: 4 linhas de movimento em 1 página", "De qual conta ele é?")
	prev := edited(t, b.click(t, button(t, r.Reply, "Carteira")))
	mustContain(t, prev.Reply.Text, "Extrato · Carteira", "🚫 3 linhas sem data nem valor", "ficaram de fora",
		"Mascarei: nomes em Pix/TED (1×)", "Nada foi enviado para a IA ainda")
	if fake.calls != 0 {
		t.Fatalf("a IA foi chamada antes do 🤖: %d", fake.calls)
	}

	// 👁️: o texto exato que vai para a IA, como arquivo
	out := b.click(t, button(t, prev.Reply, "Ver o que vai"))
	if kinds(out) != "document,answer" || out[0].Doc.Name != "o-que-vai-para-a-ia.txt" {
		t.Fatalf("👁️: %s %+v", kinds(out), out)
	}
	txt := string(out[0].Doc.Data)
	mustContain(t, txt, "PIX ENVIADO [pessoa] -45,90", "IFOOD *RESTAURANTE -89,90")
	for _, secret := range []string{"MARIA", "JOÃO", "123.456.789", "12345678-9"} {
		if strings.Contains(txt, secret) {
			t.Errorf("o texto para a IA contém %q", secret)
		}
	}

	// 🤖: responde o botão, avisa que está lendo, e mostra o resumo
	out = b.click(t, button(t, prev.Reply, "Categorizar"))
	if kinds(out) != "answer,edit,edit" {
		t.Fatalf("🤖: %s %+v", kinds(out), out)
	}
	mustContain(t, out[1].Reply.Text, "Lendo 4 linhas com a IA")
	sum := out[2]
	mustContain(t, sum.Reply.Text, "Importação · Carteira", "(pendente)", "3 lançamentos", "saídas R$ 135,80",
		"entradas R$ 5.000,00", "⚠️ 1 linha não entendi", "Nada entra no saldo até você confirmar")
	mustContain(t, one(t, b.send(t, "/saldo")).Reply.Text, "R$ 0,00")

	out = b.click(t, button(t, sum.Reply, "Não entendi (1)"))
	if kinds(out) != "send,answer" {
		t.Fatalf("⚠️: %s", kinds(out))
	}
	mustContain(t, out[0].Reply.Text, "Linhas que não entraram", "LINHA ESQUECIDA -7,50")

	ok := edited(t, b.click(t, button(t, sum.Reply, "Importar tudo")))
	mustContain(t, ok.Reply.Text, "3 lançamentos importados", "Carteira", "/importacoes")
	mustContain(t, one(t, b.send(t, "/saldo")).Reply.Text, "R$ 4.864,20")
	mustContain(t, one(t, b.send(t, "/extrato")).Reply.Text, "PIX ENVIADO MARIA DA SILVA", "IFOOD *RESTAURANTE")

	// o mesmo arquivo de novo: recusado
	mustContain(t, one(t, b.file(t, "f2", "extrato.pdf", "application/pdf", "@carteira", pdf)).Reply.Text, "já foi importado")

	// /importacoes → ↩️ Desfazer
	list := one(t, b.send(t, "/importacoes"))
	mustContain(t, list.Reply.Text, "Importações", "1. Carteira", "3 lançamentos", "✅")
	undo := edited(t, b.click(t, button(t, list.Reply, "Desfazer 1")))
	mustContain(t, undo.Reply.Text, "Desfazer a importação?", "3 lançamentos")
	out = b.click(t, button(t, undo.Reply, "Sim, desfazer"))
	if kinds(out) != "edit,answer" || !strings.Contains(out[1].Text, "3 lançamentos excluídos") {
		t.Fatalf("desfazer: %s %+v", kinds(out), out)
	}
	mustContain(t, out[0].Reply.Text, "Nenhuma importação ainda")
	mustContain(t, one(t, b.send(t, "/saldo")).Reply.Text, "R$ 0,00")
}

func TestImportPDFCancelAndErrors(t *testing.T) {
	b := newLedgerBot(t)
	fake := &statementAI{day: time.Now().In(b.loc).AddDate(0, 0, -1)}
	b.withImports(t, fake)
	dm := fake.day.Format("02/01")
	pdf := extratoPDF(t, [][3]string{{dm, "UBER *TRIP", "-23,10"}})

	// ❌ antes da IA
	prev := one(t, b.file(t, "f1", "a.pdf", "application/pdf", "@carteira", pdf))
	mustContain(t, prev.Reply.Text, "Extrato · Carteira")
	mustContain(t, edited(t, b.click(t, button(t, prev.Reply, "Cancelar"))).Reply.Text, "nada foi enviado nem gravado")
	if out := b.click(t, button(t, prev.Reply, "Categorizar")); kinds(out) != "answer" || !strings.Contains(out[0].Text, "saiu da memória") {
		t.Errorf("botão velho: %+v", out) // o rascunho foi descartado: só o aviso no botão
	}
	if fake.calls != 0 {
		t.Errorf("IA chamada depois de cancelar: %d", fake.calls)
	}

	// IA fora do ar: a mensagem vira o erro com "Tentar de novo"
	prev = one(t, b.file(t, "f2", "a.pdf", "application/pdf", "@carteira", pdf))
	fake.err = ai.ErrUnavailable
	out := b.click(t, button(t, prev.Reply, "Categorizar"))
	if kinds(out) != "answer,edit,edit" {
		t.Fatalf("erro da IA: %s %+v", kinds(out), out)
	}
	retry := out[2]
	mustContain(t, retry.Reply.Text, "Não consegui falar com a IA")
	fake.err = nil
	out = b.click(t, button(t, retry.Reply, "Tentar de novo"))
	sum := out[len(out)-1]
	mustContain(t, sum.Reply.Text, "1 lançamento", "(pendente)")
	mustContain(t, edited(t, b.click(t, button(t, sum.Reply, "Cancelar"))).Reply.Text, "Importação cancelada")
	mustContain(t, one(t, b.send(t, "/importacoes")).Reply.Text, "Nenhuma importação ainda")

	// outros arquivos e PDFs inválidos
	mustContain(t, one(t, b.file(t, "f3", "planilha.xlsx", "application/vnd.ms-excel", "", []byte("x"))).Reply.Text, "Não sei ler esse tipo de arquivo")
	mustContain(t, one(t, b.file(t, "f4", "falso.pdf", "application/pdf", "", []byte("oi"))).Reply.Text, "não parece um PDF")
	mustContain(t, one(t, b.file(t, "f5", "a.pdf", "application/pdf", "@naoexiste", pdf)).Reply.Text, "Não achei a conta")
	scan := fpdf.New("P", "mm", "A4", "")
	scan.AddPage()
	scan.Rect(10, 10, 100, 100, "F")
	var sb bytes.Buffer
	_ = scan.Output(&sb)
	mustContain(t, one(t, b.file(t, "f6", "scan.pdf", "application/pdf", "", sb.Bytes())).Reply.Text, "não tem texto")
}
