// Package migrations embute os arquivos SQL de migration no binário (goose).
//
// Regras: arquivos nomeados NNNNN_descricao.sql, sempre com seções Up e Down,
// e uma migration já mergeada em main nunca é alterada: crie uma nova.
package migrations

import "embed"

// FS contém todos os arquivos .sql deste diretório.
//
//go:embed *.sql
var FS embed.FS
