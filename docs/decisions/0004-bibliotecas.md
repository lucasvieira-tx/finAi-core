# 0004 — Bibliotecas principais

- **Status:** Aceita
- **Data:** 2026-12-21
- **Aprovado por:** João Lucas (2026-12-21)

## Decisão

| Necessidade | Escolha | Motivo |
|---|---|---|
| Telegram | `github.com/go-telegram/bot` | Sem dependências, cobre a Bot API atual, suporta webhook e long polling |
| OpenAI | `github.com/openai/openai-go` (SDK oficial) | Structured outputs, transcrição, vision |
| Driver Postgres | `github.com/jackc/pgx/v5` | Padrão de fato, performático |
| Queries | `sqlc` (gera Go tipado a partir de SQL) | SQL explícito, sem ORM, checado em build |
| Migrations | `github.com/pressly/goose/v3` | SQL puro, roda embutido no binário |
| Scheduler | `github.com/robfig/cron/v3` | Simples e estável |
| Logs | `log/slog` (stdlib) | Logs em JSON sem dependência |
| Config | `github.com/caarlos0/env/v11` | Env → struct, com validação |
| Gráficos | `gonum.org/v1/plot` | PNG para enviar no chat (decidido na ADR 0014) |
| PDF | `codeberg.org/go-pdf/fpdf` | exportação em PDF (decidido na ADR 0014) |
| Testes | `testing` + `testcontainers-go` (Postgres real) | Testes de integração confiáveis |

## Consequências
Versões exatas são fixadas no `go.mod` da Fase 1. Trocar alguma lib = nova ADR.
