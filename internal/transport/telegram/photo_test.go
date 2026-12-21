package telegram

import (
	"strings"
	"testing"
	"time"
)

// photo manda uma foto com o arquivo fileID e a legenda.
func (b *ledgerBot) photo(t *testing.T, fileID, caption string) []sent {
	t.Helper()
	b.nextID++
	before := len(b.client.all())
	b.d.Dispatch(t.Context(), Request{UpdateID: b.nextID, UserID: owner, ChatID: 99, MessageID: int(b.nextID), Caption: caption,
		Text: caption, Media: &Media{Kind: MediaPhoto, FileID: fileID, FileUniqueID: "u" + fileID, MIME: "image/jpeg", Size: 2000}})
	return b.client.all()[before:]
}

func (b *ledgerBot) receiptSays(amount, merchant string) {
	b.ai.err = nil
	b.ai.out = map[string]any{"is_receipt": true, "kind": "expense", "amount": amount, "date": time.Now().Format("2006-01-02"),
		"merchant": merchant, "category_tag": "", "account": "", "installments": 1, "amount_per_installment": false}
}

func photosSent(out []sent) []sent {
	var p []sent
	for _, s := range out {
		if s.Kind == "photo" {
			p = append(p, s)
		}
	}
	return p
}

func TestPhotoCreatesPendingWithAttachment(t *testing.T) {
	b := newLedgerBot(t)
	b.client.addFile("p1", []byte("\xff\xd8foto1"))
	b.receiptSays("45,90", "Padaria <Pão>")

	r := one(t, b.photo(t, "p1", "café"))
	mustContain(t, r.Reply.Text, "🧾 <b>Li o comprovante</b>", "Confirma este lançamento?", "R$ 45,90", "Padaria &lt;Pão&gt;")
	if strings.Contains(r.Reply.Text, "Parece repetido") {
		t.Errorf("aviso indevido: %q", r.Reply.Text)
	}
	if b.ai.last.Image == nil || !strings.Contains(b.ai.last.User, "café") {
		t.Errorf("requisição: %+v", b.ai.last)
	}

	ok := edited(t, b.click(t, button(t, r.Reply, "Confirmar")))
	anx := button(t, ok.Reply, "Comprovante")
	mustContain(t, one(t, b.send(t, "/extrato")).Reply.Text, "R$ 45,90", "📎")

	// 📎 reenvia pelo file_id
	ph := photosSent(b.click(t, anx))
	if len(ph) != 1 || ph[0].Photo.FileID != "p1" {
		t.Fatalf("reenvio: %+v", ph)
	}

	// file_id recusado: manda os bytes e guarda o file_id novo
	b.client.badIDs = map[string]bool{"p1": true}
	ph = photosSent(b.click(t, anx))
	if len(ph) != 1 || ph[0].Photo.FileID != "" || string(ph[0].Photo.Data) != "\xff\xd8foto1" || ph[0].Photo.MIME != "image/jpeg" {
		t.Fatalf("reenvio pelos bytes: %+v", ph)
	}
	ph = photosSent(b.click(t, anx))
	if len(ph) != 1 || !strings.HasPrefix(ph[0].Photo.FileID, "sent-") {
		t.Fatalf("file_id novo não foi guardado: %+v", ph)
	}

	// ✏️ Editar também tem o 📎
	menu := edited(t, b.click(t, button(t, ok.Reply, "Editar")))
	button(t, menu.Reply, "Comprovante")

	// a mesma foto de novo: avisa, mas cria
	b.client.addFile("p2", []byte("\xff\xd8foto1"))
	r = one(t, b.photo(t, "p2", ""))
	mustContain(t, r.Reply.Text, "⚠️ Parece repetido: R$ 45,90 em", "(mesma foto)", "Confirma este lançamento?")
}

func TestPhotoErrors(t *testing.T) {
	b := newLedgerBot(t)
	b.client.addFile("p1", []byte("img"))

	b.ai.out = map[string]any{"is_receipt": false, "kind": "expense", "amount": "", "date": "", "merchant": "",
		"category_tag": "", "account": "", "installments": 1, "amount_per_installment": false}
	mustContain(t, one(t, b.photo(t, "p1", "")).Reply.Text, "Não achei um comprovante")

	b.receiptSays("", "Loja")
	mustContain(t, one(t, b.photo(t, "p1", "")).Reply.Text, "Não consegui ler o valor")

	b.ai.noImages = true
	mustContain(t, one(t, b.photo(t, "p1", "")).Reply.Text, "leitura de comprovantes está desligada")
	b.ai.noImages = false

	// PDF como arquivo continua sem suporte
	b.nextID++
	b.d.Dispatch(t.Context(), Request{UpdateID: b.nextID, UserID: owner, ChatID: 99, Media: &Media{Kind: MediaFile, MIME: "application/pdf"}})
	out := b.client.all()
	mustContain(t, out[len(out)-1].Reply.Text, "Ainda não leio PDF")

	// imagem grande demais: nem baixa
	b.nextID++
	b.d.Dispatch(t.Context(), Request{UpdateID: b.nextID, UserID: owner, ChatID: 99,
		Media: &Media{Kind: MediaImage, FileID: "p1", MIME: "image/png", Size: 11 << 20}})
	out = b.client.all()
	mustContain(t, out[len(out)-1].Reply.Text, "Imagem grande demais")
}
