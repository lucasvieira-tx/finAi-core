// Package statement lê o texto de um extrato em PDF e prepara o que pode ir para a IA
// (ADR 0017 §2 e §3): só as linhas de movimento, numeradas, com os dados pessoais mascarados.
// Não acessa banco nem IA, e nada daqui é logado: o texto do extrato é dado financeiro.
package statement

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/ledongthuc/pdf"
)

// Erros de leitura. O bot traduz cada um em uma mensagem.
var (
	ErrNotPDF       = errors.New("statement: o arquivo não é um PDF")
	ErrEncrypted    = errors.New("statement: o PDF tem senha")
	ErrUnreadable   = errors.New("statement: não foi possível ler o PDF")
	ErrTooManyPages = errors.New("statement: páginas demais")
	ErrTooManyLines = errors.New("statement: linhas demais")
	ErrNoText       = errors.New("statement: o PDF não tem texto (escaneado?)")
	ErrNoMovements  = errors.New("statement: nenhuma linha de movimento")
)

// Limites padrão.
const (
	DefaultMaxPages  = 50
	DefaultMaxLines  = 3000
	minTextRunesPage = 20 // abaixo disso, na média, o PDF é considerado sem texto
)

// Options configura a leitura. Zero usa os padrões.
type Options struct {
	OwnerNames []string // seus nomes como aparecem nos extratos (viram "[você]")
	MaxPages   int      // padrão DefaultMaxPages
	MaxLines   int      // linhas de movimento; padrão DefaultMaxLines
}

// Line é uma linha de movimento do extrato.
type Line struct {
	N        int    // número da linha enviado à IA ("L17")
	Page     int    // página, a partir de 1
	Text     string // texto original (fica só no bot)
	Redacted string // texto mascarado (o que vai para a IA)
}

// Statement é o extrato lido.
type Statement struct {
	Pages   int
	Lines   []Line
	Dropped int // linhas sem data nem valor (cabeçalho, rodapé): não saem do bot
	Masked  Counts
}

// Read lê o PDF, monta as linhas pela posição do texto na página, guarda só as de movimento
// (com data ou valor em reais) e mascara cada uma.
func Read(data []byte, opt Options) (st Statement, err error) {
	if !bytes.HasPrefix(bytes.TrimLeft(data[:min(len(data), 1024)], "\x00\t\r\n "), []byte("%PDF-")) {
		return Statement{}, ErrNotPDF
	}
	if opt.MaxPages <= 0 {
		opt.MaxPages = DefaultMaxPages
	}
	if opt.MaxLines <= 0 {
		opt.MaxLines = DefaultMaxLines
	}
	// A biblioteca entra em pânico com alguns arquivos malformados.
	defer func() {
		if r := recover(); r != nil {
			st, err = Statement{}, ErrUnreadable
		}
	}()

	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	switch {
	case errors.Is(err, pdf.ErrInvalidPassword):
		return Statement{}, ErrEncrypted
	case err != nil:
		return Statement{}, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	pages := r.NumPage()
	if pages > opt.MaxPages {
		return Statement{}, ErrTooManyPages
	}

	red := NewRedactor(opt.OwnerNames)
	st = Statement{Pages: pages, Masked: Counts{}}
	textRunes := 0
	for i := 1; i <= pages; i++ {
		p := r.Page(i)
		if p.V.IsNull() {
			continue
		}
		var glyphs []glyph
		for _, t := range p.Content().Text {
			glyphs = append(glyphs, glyph{S: t.S, X: t.X, Y: t.Y, W: t.W, FontSize: t.FontSize})
		}
		for _, row := range rows(glyphs) {
			textRunes += len([]rune(row))
			if !IsMovement(row) {
				st.Dropped++
				continue
			}
			if len(st.Lines) == opt.MaxLines {
				return Statement{}, ErrTooManyLines
			}
			masked, counts := red.Redact(row)
			st.Masked.Add(counts)
			st.Lines = append(st.Lines, Line{N: len(st.Lines) + 1, Page: i, Text: row, Redacted: masked})
		}
	}
	if pages == 0 || textRunes < minTextRunesPage*pages {
		return Statement{}, ErrNoText
	}
	if len(st.Lines) == 0 {
		return Statement{}, ErrNoMovements
	}
	return st, nil
}

// Prompt é exatamente o texto que vai para a IA: uma linha mascarada por linha, "L<n>: …".
// O 👁️ do bot mostra este mesmo texto.
func (s Statement) Prompt() string {
	var b strings.Builder
	for _, l := range s.Lines {
		fmt.Fprintf(&b, "L%d: %s\n", l.N, l.Redacted)
	}
	return b.String()
}

// Line devolve a linha de número n (como a IA a cita) e se ela existe.
func (s Statement) Line(n int) (Line, bool) {
	if n < 1 || n > len(s.Lines) {
		return Line{}, false
	}
	return s.Lines[n-1], true
}
