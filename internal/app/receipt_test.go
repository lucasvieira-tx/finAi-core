package app_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

func receiptOut(amount, date, merchant, tag string) map[string]any {
	return map[string]any{"is_receipt": true, "kind": "expense", "amount": amount, "date": date, "merchant": merchant,
		"category_tag": tag, "account": "", "installments": 1, "amount_per_installment": false}
}

func photo(data, caption string) app.Receipt {
	return app.Receipt{Data: []byte(data), MIME: "image/jpeg", Caption: caption, FileID: "f-" + data, FileUniqueID: "u-" + data}
}

func TestInterpretReceipt(t *testing.T) {
	ft, l, f, now := newFreeText(t)
	old := now.AddDate(0, -10, 0) // 10 meses: vale para foto (texto só aceita 60 dias)
	f.out = receiptOut("1.234,56", old.Format("2006-01-02"), "Padaria Pão Quente", "mercado")

	v, dup, err := ft.InterpretReceipt(t.Context(), photo("img1", "  café da manhã "))
	if err != nil {
		t.Fatal(err)
	}
	if dup != nil {
		t.Errorf("não deveria ter repetido: %+v", dup)
	}
	if !v.Pending() || v.AmountCents != 123456 || v.Description != "Padaria Pão Quente" || !v.HasAttachment {
		t.Errorf("lançamento: %+v", v)
	}
	if got := v.OccurredAt.In(sp).Format("2006-01-02"); got != old.Format("2006-01-02") {
		t.Errorf("data = %s", got)
	}
	if f.last.Purpose != ai.PurposeReadReceipt || f.last.Image == nil || f.last.Image.MIME != "image/jpeg" ||
		!strings.Contains(f.last.User, "Dica do usuário (tem prioridade sobre a imagem): café da manhã") {
		t.Errorf("requisição: %+v", f.last)
	}
	got, err := l.Get(t.Context(), v.ID)
	if err != nil || got.Source != app.SourcePhoto || !got.HasAttachment {
		t.Errorf("Get: %v %+v", err, got)
	}

	// anexo: devolve os bytes e o file_id; troca o file_id
	a, err := l.Attachment(t.Context(), v.ID)
	if err != nil || !bytes.Equal(a.Data, []byte("img1")) || a.FileID != "f-img1" || a.MIME != "image/jpeg" {
		t.Fatalf("Attachment: %v %+v", err, a)
	}
	if err := l.SetAttachmentFileID(t.Context(), a.ID, "novo"); err != nil {
		t.Fatal(err)
	}
	if a, _ = l.Attachment(t.Context(), v.ID); a.FileID != "novo" {
		t.Errorf("file_id = %q", a.FileID)
	}

	// a mesma imagem de novo: aviso de repetido (mas grava)
	v2, dup, err := ft.InterpretReceipt(t.Context(), photo("img1", ""))
	if err != nil || dup == nil || !dup.SameImage || dup.ID != v.ID || dup.AmountCents != 123456 || v2.ID == v.ID {
		t.Errorf("repetido por imagem: %v %+v", err, dup)
	}

	// outra imagem, mesmo valor e dia, descrição parecida
	_, dup, err = ft.InterpretReceipt(t.Context(), photo("img2", ""))
	if err != nil || dup == nil || dup.SameImage {
		t.Errorf("repetido por valor/data: %v %+v", err, dup)
	}

	// mesmo valor e dia, descrição diferente: não avisa
	f.out = receiptOut("1.234,56", old.Format("2006-01-02"), "Posto Shell", "")
	if _, dup, err = ft.InterpretReceipt(t.Context(), photo("img3", "")); err != nil || dup != nil {
		t.Errorf("não deveria avisar: %v %+v", err, dup)
	}

	// cancelado: o anexo some junto
	if err := l.Cancel(t.Context(), v.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Attachment(t.Context(), v.ID); !errors.Is(err, app.ErrNoAttachment) {
		t.Errorf("anexo de cancelado: %v", err)
	}
	if n, err := l.PurgeAttachments(t.Context()); err != nil || n != 0 {
		t.Errorf("purge recente: %d %v", n, err)
	}
}

func TestReceiptCaptionWins(t *testing.T) {
	ft, l, f, now := newFreeText(t)
	if _, err := l.CreateAccount(t.Context(), app.NewAccount{Type: app.AccountCard, Name: "Nubank", ClosingDay: 1, DueDay: 10}); err != nil {
		t.Fatal(err)
	}
	f.out = receiptOut("300,00", now.Format("2006-01-02"), "Loja X", "outros")
	v, _, err := ft.InterpretReceipt(t.Context(), photo("img", "#lazer @nubank 3x presente"))
	if err != nil {
		t.Fatal(err)
	}
	if v.Category != "Lazer" || v.Account != "Nubank" || v.InstallmentTotal != 3 || v.GroupTotalCents != 30000 {
		t.Errorf("legenda não venceu: %+v", v)
	}
	if !strings.HasSuffix(f.last.User, ": presente") {
		t.Errorf("dica = %q", f.last.User)
	}
	// parcelas: o anexo vale para qualquer parcela
	if a, err := l.Attachment(t.Context(), v.ID); err != nil || len(a.Data) == 0 {
		t.Errorf("anexo: %v", err)
	}
}

func TestReceiptErrors(t *testing.T) {
	ft, _, f, now := newFreeText(t)
	f.out = map[string]any{"is_receipt": false, "kind": "expense", "amount": "", "date": "", "merchant": "",
		"category_tag": "", "account": "", "installments": 1, "amount_per_installment": false}
	if _, _, err := ft.InterpretReceipt(t.Context(), photo("gato", "")); !errors.Is(err, app.ErrNotAReceipt) {
		t.Errorf("não comprovante: %v", err)
	}
	f.out = receiptOut("", now.Format("2006-01-02"), "Loja", "")
	if _, _, err := ft.InterpretReceipt(t.Context(), photo("x", "")); !errors.Is(err, app.ErrMissingAmount) {
		t.Errorf("sem valor: %v", err)
	}
	r := photo("x", "")
	r.MIME = "application/pdf"
	if _, _, err := ft.InterpretReceipt(t.Context(), r); !errors.Is(err, app.ErrPhotoFormat) {
		t.Errorf("pdf: %v", err)
	}
	calls := f.calls
	f.noImages = true
	if _, _, err := ft.InterpretReceipt(t.Context(), photo("x", "")); !errors.Is(err, app.ErrPhotoOff) || f.calls != calls {
		t.Errorf("desligado: %v", err)
	}
}
