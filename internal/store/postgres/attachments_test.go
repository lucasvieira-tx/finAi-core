package postgres_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

func TestAttachments(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	acc, _ := s.GetDefaultAccount(ctx)
	tx, err := s.CreateTransaction(ctx, sqlcgen.CreateTransactionParams{
		Kind: "expense", AmountCents: 8740, Description: "mercado", OccurredAt: time.Now(),
		AccountID: acc.ID, Status: "pending", Source: "photo",
	})
	if err != nil {
		t.Fatal(err)
	}
	sha := strings.Repeat("ab", 32)
	if _, err := s.GetTransactionAttachment(ctx, tx.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("sem anexo: %v", err)
	}
	id, err := s.CreateAttachment(ctx, sqlcgen.CreateAttachmentParams{
		TransactionID: tx.ID, Kind: "receipt", Mime: "image/jpeg", SizeBytes: 3, Sha256: sha,
		TelegramFileID: "file-1", Data: []byte{1, 2, 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetTransactionAttachment(ctx, tx.ID)
	if err != nil || got.ID != id || string(got.Data) != "\x01\x02\x03" || got.TelegramFileID != "file-1" {
		t.Fatalf("anexo: %+v %v", got, err)
	}
	if err := s.SetAttachmentFileID(ctx, sqlcgen.SetAttachmentFileIDParams{ID: id, TelegramFileID: "file-2"}); err != nil {
		t.Fatal(err)
	}
	if txID, err := s.FindAttachmentBySHA256(ctx, sha); err != nil || txID != tx.ID {
		t.Fatalf("por sha: %d %v", txID, err)
	}

	// mime inválido e bytes sem data
	if _, err := s.CreateAttachment(ctx, sqlcgen.CreateAttachmentParams{TransactionID: tx.ID, Kind: "receipt", Mime: "application/pdf", SizeBytes: 1, Sha256: sha, Data: []byte{1}}); err == nil {
		t.Error("PDF deveria ser recusado")
	}
	if _, err := s.CreateAttachment(ctx, sqlcgen.CreateAttachmentParams{TransactionID: tx.ID, Kind: "receipt", Mime: "image/png", SizeBytes: 1, Sha256: sha}); err == nil {
		t.Error("anexo sem bytes deveria ser recusado")
	}

	// lançamento excluído: some da leitura; os bytes só são apagados depois do prazo
	if _, err := s.SoftDeleteTransaction(ctx, tx.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetTransactionAttachment(ctx, tx.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("anexo de lançamento excluído: %v", err)
	}
	if _, err := s.FindAttachmentBySHA256(ctx, sha); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("sha de lançamento excluído: %v", err)
	}
	if n, err := s.PurgeDeletedAttachments(ctx, time.Now().Add(-30*24*time.Hour)); err != nil || n != 0 {
		t.Fatalf("purge antes do prazo: %d %v", n, err)
	}
	if n, err := s.PurgeDeletedAttachments(ctx, time.Now().Add(time.Minute)); err != nil || n != 1 {
		t.Fatalf("purge: %d %v", n, err)
	}
	var data []byte
	if err := s.Pool.QueryRow(ctx, "SELECT data FROM attachments WHERE id = $1", id).Scan(&data); err != nil || data != nil {
		t.Fatalf("bytes não apagados: %v %v", data, err)
	}
}
