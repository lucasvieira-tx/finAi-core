// Package backup lê o que o container finai-backup grava (ADR 0016 §1) e diz o que está errado.
// Não faz backup: o dump e a cópia externa são do container; o app só acompanha.
package backup

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// TimeLayout é o formato das datas do finai-backup (`date +%Y-%m-%dT%H:%M:%S%z`).
const TimeLayout = "2006-01-02T15:04:05-0700"

// RestoreMaxAge: o ensaio de restauração é mensal; mais que isto sem ensaio é um problema.
const RestoreMaxAge = 40 * 24 * time.Hour

// Situações da cópia externa.
const (
	RemoteOK     = "ok"
	RemoteFailed = "failed"
	RemoteOff    = "off"
)

// ErrNotConfigured: a pasta do status não existe (o app roda sem o container de backup).
var ErrNotConfigured = errors.New("backup não configurado")

// Status é o status.json (última execução) e o restore.json (último ensaio).
type Status struct {
	Ran      bool      // existe status.json
	OK       bool      // a última execução fez o dump
	At       time.Time // quando foi a última execução
	Error    string    // erro da última execução (dump ou cópia externa)
	LastOK   time.Time // último dump que deu certo (zero = nunca)
	LastFile string
	LastSize int64
	Remote   string // RemoteOK, RemoteFailed ou RemoteOff

	Restore *Restore // nil = nenhum ensaio ainda
}

// Restore é o último ensaio de restauração.
type Restore struct {
	OK    bool
	At    time.Time
	File  string
	Error string
}

type statusFile struct {
	OK       bool   `json:"ok"`
	At       string `json:"at"`
	Error    string `json:"error"`
	LastOK   string `json:"last_ok"`
	LastFile string `json:"last_file"`
	LastSize int64  `json:"last_size"`
	Remote   string `json:"remote"`
}

type restoreFile struct {
	OK    bool   `json:"ok"`
	At    string `json:"at"`
	File  string `json:"file"`
	Error string `json:"error"`
}

// Read lê o status.json em path e o restore.json da mesma pasta. ErrNotConfigured se a pasta não
// existe; Status{Ran: false} se a pasta existe, mas nenhum backup rodou ainda.
func Read(path string) (Status, error) {
	if path == "" {
		return Status{}, ErrNotConfigured
	}
	if _, err := os.Stat(filepath.Dir(path)); errors.Is(err, fs.ErrNotExist) {
		return Status{}, ErrNotConfigured
	}
	var st Status
	var sf statusFile
	switch err := readJSON(path, &sf); {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return Status{}, err
	default:
		st = Status{Ran: true, OK: sf.OK, Error: sf.Error, LastFile: sf.LastFile, LastSize: sf.LastSize, Remote: sf.Remote}
		st.At = parseTime(sf.At)
		st.LastOK = parseTime(sf.LastOK)
		if st.Remote == "" {
			st.Remote = RemoteOff
		}
	}
	var rf restoreFile
	switch err := readJSON(filepath.Join(filepath.Dir(path), "restore.json"), &rf); {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return Status{}, err
	default:
		st.Restore = &Restore{OK: rf.OK, At: parseTime(rf.At), File: rf.File, Error: rf.Error}
	}
	return st, nil
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path) //nolint:gosec // caminho vem da configuração
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("backup: %s inválido: %w", filepath.Base(path), err)
	}
	return nil
}

func parseTime(s string) time.Time {
	t, err := time.Parse(TimeLayout, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// Problem é algo que o dono precisa saber.
type Problem struct {
	Text  string // em português, sem HTML
	Error string // o erro da ferramenta, se houver
}

// Problems lista o que está errado em st, com o dump mais velho aceito sendo maxAge.
// A cópia externa desligada não é problema aqui (aparece no /status).
func Problems(st Status, now time.Time, maxAge time.Duration, loc *time.Location) []Problem {
	var out []Problem
	when := func(t time.Time) string { return t.In(loc).Format("02/01 15:04") }
	switch {
	case !st.Ran:
		out = append(out, Problem{Text: "nenhum backup registrado ainda"})
	case st.LastOK.IsZero():
		out = append(out, Problem{Text: "nenhum backup deu certo ainda", Error: st.Error})
	case now.Sub(st.LastOK) > maxAge:
		p := Problem{Text: "o último backup que deu certo foi em " + when(st.LastOK)}
		if !st.OK {
			p.Error = st.Error
		}
		out = append(out, p)
	}
	if st.Ran && st.OK && st.Remote == RemoteFailed {
		out = append(out, Problem{Text: "a cópia externa do backup de " + when(st.At) + " falhou (o backup local está ok)", Error: st.Error})
	}
	if r := st.Restore; r != nil {
		switch {
		case !r.OK:
			out = append(out, Problem{Text: "o ensaio de restauração de " + when(r.At) + " falhou", Error: r.Error})
		case now.Sub(r.At) > RestoreMaxAge:
			out = append(out, Problem{Text: "o último ensaio de restauração foi em " + when(r.At)})
		}
	}
	return out
}
