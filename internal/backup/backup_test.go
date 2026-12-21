package backup

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRead(t *testing.T) {
	if _, err := Read(""); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("vazio: %v", err)
	}
	if _, err := Read("/nao/existe/status.json"); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("sem pasta: %v", err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "status.json")
	st, err := Read(path)
	if err != nil || st.Ran || st.Restore != nil {
		t.Fatalf("pasta vazia: %+v %v", st, err)
	}
	write(t, dir, "status.json", `{"ok":true,"at":"2026-12-21T03:30:05-0300","error":"","last_ok":"2026-12-21T03:30:05-0300","last_file":"finai-2026-12-21.dump","last_size":12345,"remote":"ok"}`)
	write(t, dir, "restore.json", `{"ok":false,"at":"2026-12-02T03:31:00-0300","file":"finai-2026-12-02.dump","error":"pg_restore: x"}`)
	st, err = Read(path)
	if err != nil || !st.Ran || !st.OK || st.LastSize != 12345 || st.Remote != RemoteOK || st.LastOK.UTC().Hour() != 6 ||
		st.Restore == nil || st.Restore.OK || st.Restore.Error != "pg_restore: x" {
		t.Fatalf("%+v %+v %v", st, st.Restore, err)
	}
	write(t, dir, "status.json", `{"ok":`)
	if _, err := Read(path); err == nil || !strings.Contains(err.Error(), "status.json inválido") {
		t.Errorf("JSON quebrado: %v", err)
	}
}

func TestProblems(t *testing.T) {
	loc, _ := time.LoadLocation("America/Sao_Paulo")
	now := time.Date(2026, 12, 21, 7, 0, 0, 0, loc)
	ok := now.Add(-3*time.Hour - 30*time.Minute)
	good := Status{Ran: true, OK: true, At: ok, LastOK: ok, Remote: RemoteOK, Restore: &Restore{OK: true, At: now.AddDate(0, 0, -19)}}
	texts := func(ps []Problem) string {
		var s []string
		for _, p := range ps {
			s = append(s, p.Text+"|"+p.Error)
		}
		return strings.Join(s, "\n")
	}
	cases := []struct {
		name string
		st   func(Status) Status
		want string
	}{
		{"tudo certo", func(s Status) Status { return s }, ""},
		{"sem cópia externa não é problema", func(s Status) Status { s.Remote = RemoteOff; return s }, ""},
		{"nunca rodou", func(Status) Status { return Status{} }, "nenhum backup registrado ainda|"},
		{"nunca deu certo", func(Status) Status { return Status{Ran: true, Error: "pg_dump: sem conexão"} },
			"nenhum backup deu certo ainda|pg_dump: sem conexão"},
		{"atrasado com erro", func(s Status) Status {
			s.LastOK = now.Add(-50 * time.Hour)
			s.OK, s.Error = false, "pg_dump: disco cheio"
			return s
		}, "o último backup que deu certo foi em 19/12 05:00|pg_dump: disco cheio"},
		{"cópia externa falhou", func(s Status) Status { s.Remote, s.Error = RemoteFailed, "cópia externa: 403"; return s },
			"a cópia externa do backup de 21/12 03:30 falhou (o backup local está ok)|cópia externa: 403"},
		{"ensaio falhou", func(s Status) Status {
			s.Restore = &Restore{At: now.AddDate(0, 0, -1), Error: "conferência"}
			return s
		},
			"o ensaio de restauração de 20/12 07:00 falhou|conferência"},
		{"ensaio velho", func(s Status) Status { s.Restore.At = now.AddDate(0, -2, 0); return s },
			"o último ensaio de restauração foi em 21/10 07:00|"},
	}
	for _, c := range cases {
		g := good
		r := *good.Restore
		g.Restore = &r
		if got := texts(Problems(c.st(g), now, 26*time.Hour, loc)); got != c.want {
			t.Errorf("%s:\n%q\nquero\n%q", c.name, got, c.want)
		}
	}
}
