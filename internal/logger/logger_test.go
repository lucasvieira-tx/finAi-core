package logger

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"
)

func TestRedactsSensitiveAttrs(t *testing.T) {
	var buf bytes.Buffer
	log := New(&buf, slog.LevelInfo)

	log.Info("teste",
		"telegram_bot_token", "123:abc",
		"OPENAI_API_KEY", "sk-xyz",
		slog.Group("db", slog.String("database_url", "postgres://u:p@h/db")),
		"user", "joao",
	)

	var got map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("log não é JSON: %v (%s)", err, buf.String())
	}
	if got["telegram_bot_token"] != Redacted || got["OPENAI_API_KEY"] != Redacted {
		t.Errorf("segredo vazou: %s", buf.String())
	}
	if db, _ := got["db"].(map[string]any); db["database_url"] != Redacted {
		t.Errorf("segredo em grupo vazou: %s", buf.String())
	}
	if got["user"] != "joao" {
		t.Errorf("campo comum foi alterado: %s", buf.String())
	}
}

func TestRespectsLevel(t *testing.T) {
	var buf bytes.Buffer
	New(&buf, slog.LevelWarn).Info("não deve aparecer")
	if buf.Len() != 0 {
		t.Errorf("log abaixo do nível foi escrito: %s", buf.String())
	}
}
