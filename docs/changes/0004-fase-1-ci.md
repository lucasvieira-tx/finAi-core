# 0004 — Integração contínua (GitHub Actions)

- **Fase:** 1
- **Versão:** 0.2.0
- **Branch:** `chore/f1-ci`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0004

## O que mudou
Criei o workflow `.github/workflows/ci.yml`, que roda em todo PR e em todo push na `main`.
Este branch também fecha a Fase 1: a versão sobe para **0.2.0**.

## Por quê
RNF-07 (testes) e a definição de pronto do `docs/WORKFLOW.md`: nenhum PR entra sem build,
testes e lint passando.

## Como funciona
| Job | O que faz |
|---|---|
| **Lint** | Compila o golangci-lint v2.16.0 **com o Go do projeto** (os binários prontos podem ter sido compilados com Go mais antigo e recusam código 1.27), roda o lint e confere se o `go mod tidy` não altera nada |
| **Testes** | `go test -race` com cobertura. Os testes de integração sobem o `postgres:17-alpine` via testcontainers (o runner tem Docker) |
| **sqlc atualizado** | `sqlc diff`: falha se alguém editou `queries/*.sql` ou uma migration sem rodar `make sqlc` |
| **Build da imagem** | Constrói o `Dockerfile` (com cache do GitHub Actions) e roda `finai version` na imagem como smoke test |

Os jobs rodam em paralelo. Um push novo no mesmo branch cancela a execução anterior.
Permissões mínimas (`contents: read`).

## Como testar
Abra um PR: os 4 checks aparecem nele. Para reproduzir localmente:
```bash
make lint test sqlc-check && docker build -t finai:local .
```

## Configuração
Nenhuma. Opcional (recomendado): na `main`, ativar *branch protection* exigindo os 4 checks.

## Impactos e limitações
- Na primeira execução, o job de lint leva ~2 min a mais para compilar o golangci-lint; nas
  seguintes, usa o cache.
- As versões do golangci-lint e do sqlc ficam fixadas em `env:` no workflow. Atualizá-las é uma
  mudança de dependência (ADR 0004).
