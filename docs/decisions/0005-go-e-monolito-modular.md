# 0005 — Go 1.24+ e monólito modular

- **Status:** Aceita
- **Data:** 2026-12-21
- **Aprovado por:** João Lucas (2026-12-21)

## Contexto
O `go.mod` atual declara Go 1.18 (2022). Recursos importantes (roteador novo do `net/http`,
`log/slog`, `range` sobre inteiros, iteradores) vieram depois.

## Decisão
- Manter **Go** como linguagem e subir para a **versão estável mais recente** (mínimo 1.24).
- **Monólito modular:** um binário, pacotes em `internal/` com fronteiras claras
  (ver `docs/ARCHITECTURE.md`). Nada de microsserviços.
- Renomear o entrypoint para `cmd/finai/`.

## Consequências
- Deploy simples (1 container de app + 1 de banco)
- Fronteiras internas permitem extrair partes no futuro, se necessário
