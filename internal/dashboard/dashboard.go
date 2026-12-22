// Package dashboard é o painel financeiro local, só leitura (ADR 0018): páginas HTML servidas
// pelo servidor HTTP do app, só na máquina, com token que vira cookie. Como o report, ele só
// recebe dados prontos do app: não acessa o banco nem a IA diretamente.
package dashboard

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"errors"
	"html/template"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

// Prefix é o caminho do painel.
const Prefix = "/painel"

const (
	cookieName = "finai_painel"
	cookieAge  = 12 * time.Hour
	// MinTokenLen é o tamanho mínimo de DASHBOARD_TOKEN.
	MinTokenLen = 32
)

//go:embed templates/*.html static/*
var files embed.FS

// Source são os dados do painel (implementado por *app.Ledger).
type Source interface {
	Dashboard(ctx context.Context, q app.DashboardQuery) (app.Dashboard, error)
	Accounts(ctx context.Context) ([]app.Account, error)
	Categories(ctx context.Context, kind app.Kind) ([]app.CategoryInfo, error)
	Find(ctx context.Context, f app.Filter, page, size int) ([]app.TxView, bool, error)
	Report(ctx context.Context, p app.Period) (app.Report, error)
	Now() time.Time
	Location() *time.Location
}

// Options configuram o painel.
type Options struct {
	Token string // vazio = um aleatório (NewToken)
	Log   *slog.Logger
	AI    app.StructuredAI // nil = sem o botão "Gerar comentários"
}

// Handler serve o painel.
type Handler struct {
	src   Source
	token string
	log   *slog.Logger
	mux   *http.ServeMux
	tmpl  *template.Template
	posts map[string]bool // os únicos caminhos que aceitam POST
	ai    app.StructuredAI
	csrf  string

	mu       sync.Mutex
	comments map[string]comments // por mês ("2026-11"), em memória
}

// NewToken gera um token aleatório de 32 bytes (64 caracteres hex).
func NewToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // crypto/rand não falha (Go 1.24+)
	return hex.EncodeToString(b)
}

// New monta o painel. Sem Token, gera um (Handler.Token devolve).
func New(src Source, opts Options) (*Handler, error) {
	if opts.Token == "" {
		opts.Token = NewToken()
	}
	if len(opts.Token) < MinTokenLen {
		return nil, errors.New("dashboard: token curto")
	}
	if opts.Log == nil {
		opts.Log = slog.New(slog.DiscardHandler)
	}
	tmpl, err := parseTemplates()
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte("csrf:" + opts.Token))
	h := &Handler{src: src, token: opts.Token, log: opts.Log, mux: http.NewServeMux(), tmpl: tmpl, posts: map[string]bool{},
		ai: opts.AI, csrf: hex.EncodeToString(sum[:]), comments: map[string]comments{}}
	static, _ := fs.Sub(files, "static")
	h.mux.Handle("GET "+Prefix+"/static/", http.StripPrefix(Prefix+"/static/", http.FileServerFS(static)))
	for _, t := range tabs {
		h.mux.HandleFunc("GET "+Prefix+t.Path, h.page(t))
	}
	if h.ai != nil {
		h.posts[Prefix+"/comentarios"] = true
		h.mux.HandleFunc("POST "+Prefix+"/comentarios", h.comment)
	}
	h.mux.HandleFunc(Prefix+"/", func(w http.ResponseWriter, _ *http.Request) { notFound(w) })
	return h, nil
}

// Token é o token de acesso (para o link do /painel).
func (h *Handler) Token() string { return h.token }

// URL é o link de acesso a partir da base (ex.: http://127.0.0.1:8080).
func (h *Handler) URL(base string) string {
	return strings.TrimRight(base, "/") + Prefix + "?t=" + h.token
}

// ServeHTTP aplica as proteções (ADR 0018 §2) e serve a página.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	setHeaders(w.Header())
	if !localHost(r.Host) || (r.URL.Path != Prefix && !strings.HasPrefix(r.URL.Path, Prefix+"/")) {
		notFound(w)
		return
	}
	if t := r.URL.Query().Get("t"); t != "" {
		if !h.valid(t) {
			notFound(w)
			return
		}
		// sem Secure: o painel é http://127.0.0.1 (ADR 0018 §1) e nem todo navegador aceita um
		// cookie Secure sem HTTPS
		http.SetCookie(w, &http.Cookie{ //nolint:gosec // ver acima

			Name: cookieName, Value: h.token, Path: Prefix, MaxAge: int(cookieAge / time.Second),
			HttpOnly: true, SameSite: http.SameSiteStrictMode,
		})
		q := r.URL.Query()
		q.Del("t")
		u := *r.URL
		u.RawQuery = q.Encode()
		// o mesmo caminho do painel (o servidor só chega aqui com ele), sem o token
		http.Redirect(w, r, u.RequestURI(), http.StatusSeeOther) //nolint:gosec // ver acima
		return
	}
	c, err := r.Cookie(cookieName)
	if err != nil || !h.valid(c.Value) {
		notFound(w)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead && !h.posts[r.URL.Path] {
		w.Header().Set("Allow", "GET")
		http.Error(w, "método não permitido", http.StatusMethodNotAllowed)
		return
	}
	h.mux.ServeHTTP(w, r)
}

func (h *Handler) valid(t string) bool {
	return subtle.ConstantTimeCompare([]byte(t), []byte(h.token)) == 1
}

// localHost aceita só 127.0.0.1, localhost e ::1, com qualquer porta (contra DNS rebinding).
func localHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	switch strings.ToLower(host) {
	case "127.0.0.1", "localhost", "::1":
		return true
	}
	return false
}

// CSP é a política do painel servido: nada de fora, nada inline.
const CSP = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; " +
	"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

func setHeaders(h http.Header) {
	h.Set("Content-Security-Policy", CSP)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
}

func notFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte("404 page not found\n"))
}
