package telegram

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBackupCheckJob(t *testing.T) {
	loc, _ := time.LoadLocation("America/Sao_Paulo")
	now := time.Date(2026, 12, 21, 7, 0, 0, 0, loc)
	c := &fakeClient{}
	d := NewDispatcher(owner, nil, quiet)
	d.SetClient(c)

	// sem a pasta: nada
	if err := BackupCheckJob(d, "/nao/existe/status.json", 26*time.Hour, loc, quiet)(t.Context(), now); err != nil || len(c.all()) != 0 {
		t.Fatalf("sem pasta: %v %+v", err, c.all())
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "status.json")
	job := BackupCheckJob(d, path, 26*time.Hour, loc, quiet)
	run := func() []sent {
		t.Helper()
		before := len(c.all())
		if err := job(t.Context(), now); err != nil {
			t.Fatal(err)
		}
		return c.all()[before:]
	}
	mustContain(t, one(t, run()).Reply.Text, "⚠️ <b>Backup</b>\n• nenhum backup registrado ainda")

	write := func(body string) {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"ok":true,"at":"2026-12-21T03:30:05-0300","error":"","last_ok":"2026-12-21T03:30:05-0300","last_file":"f","last_size":1,"remote":"ok"}`)
	if out := run(); len(out) != 0 {
		t.Errorf("tudo certo: %+v", out)
	}
	write(`{"ok":true,"at":"2026-12-21T03:30:05-0300","error":"cópia externa: <403>","last_ok":"2026-12-21T03:30:05-0300","last_file":"f","last_size":1,"remote":"failed"}`)
	r := one(t, run()).Reply.Text
	mustContain(t, r, "• a cópia externa do backup de 21/12 03:30 falhou (o backup local está ok)", "<code>cópia externa: &lt;403&gt;</code>", "docker compose logs backup")
	write(`{"ok":`)
	mustContain(t, one(t, run()).Reply.Text, "não consegui ler o status do backup")
}
