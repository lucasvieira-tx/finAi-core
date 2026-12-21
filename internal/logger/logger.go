// Package logger cria o logger estruturado (JSON) do app, mascarando dados sensíveis.
package logger

import (
	"io"
	"log/slog"
	"strings"
)

// Redacted é o valor exibido no lugar de campos sensíveis.
const Redacted = "[REDACTED]"

// sensitiveKeys: qualquer atributo cujo nome contenha um destes trechos é mascarado.
var sensitiveKeys = []string{
	"token", "secret", "password", "passwd", "api_key", "apikey",
	"authorization", "database_url", "dsn",
}

// New cria um logger JSON com o nível dado, que mascara atributos sensíveis.
func New(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(NewHandler(w, level))
}

// NewHandler é o handler JSON de New, para embrulhar (ex.: Alerter.Wrap).
func NewHandler(w io.Writer, level slog.Level) slog.Handler {
	return slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level:       level,
		ReplaceAttr: redact,
	})
}

func redact(_ []string, a slog.Attr) slog.Attr {
	if IsSensitive(a.Key) {
		return slog.String(a.Key, Redacted)
	}
	return a
}

// IsSensitive indica se o nome de um campo deve ser mascarado nos logs.
func IsSensitive(key string) bool {
	k := strings.ToLower(key)
	for _, s := range sensitiveKeys {
		if strings.Contains(k, s) {
			return true
		}
	}
	return false
}
