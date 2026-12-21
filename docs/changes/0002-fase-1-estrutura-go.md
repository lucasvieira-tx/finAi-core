# 0002 — Estrutura base do app em Go

- **Fase:** 1
- **Versão:** 0.2.0 (em andamento)
- **Branch:** `chore/f1-estrutura-go`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0003, 0004, 0005

## O que mudou
Criei o esqueleto executável do app: o entrypoint `cmd/finai`, a configuração por variáveis
de ambiente, o logger JSON que mascara segredos, o servidor HTTP com `/healthz` e o
encerramento limpo. Também entraram o Makefile e a configuração do lint. Ainda não há regra
de negócio.

## Por quê
É a base de todas as fases seguintes (Fase 1 do roadmap; RNF-01, RNF-05, RNF-08 do PRD).

## Como funciona
| Arquivo | Papel |
|---|---|
| `go.mod` | Go **1.27.5** (estável mais recente; ADR 0005) |
| `cmd/finai/main.go` | Carrega a config, cria o logger, sobe o HTTP e espera SIGINT/SIGTERM |
| `internal/config` | Env → struct (`caarlos0/env`), com validação que junta **todos** os erros de uma vez; converte `APP_TIMEZONE` em `*time.Location` |
| `internal/logger` | `slog` em JSON; mascara qualquer campo cujo nome contenha `token`, `secret`, `password`, `api_key`, `database_url`, `dsn`… |
| `internal/httpserver` | `net/http` puro (ADR 0003). `GET /healthz` responde `{status, version, checks}`, com 503 se algum `HealthChecker` falhar. Timeouts de leitura e escrita definidos |
| `internal/version` | Versão injetada via `-ldflags` a partir do arquivo `VERSION` |
| `Makefile` | `build`, `run`, `test` (com `-race`), `cover`, `lint`, `fmt`, `tidy`, `clean` |
| `.golangci.yml` | golangci-lint v2: linters padrão + gosec, errorlint, noctx, revive… |

O `HealthChecker` é uma interface para que o banco (próximo branch) se registre no `/healthz`
sem o servidor HTTP precisar conhecê-lo.

## Como testar
```bash
make test lint build
./bin/finai &
curl -s localhost:8080/healthz   # {"status":"ok","version":"0.1.0"}
kill %1                          # encerra limpo ("encerrado" no log)
```

## Configuração
Novas variáveis (ver `.env.example`): `APP_ENV`, `LOG_LEVEL`, `HTTP_ADDR`, `APP_TIMEZONE`,
`SHUTDOWN_TIMEOUT`. Todas têm valor padrão.

## Impactos e limitações
- Requer golangci-lint compilado com Go ≥ 1.27 (versões compiladas com Go mais antigo se recusam
  a analisar o código).
- O linter `misspell` ficou desligado, porque os comentários são em português.
