# 0008 — Deploy na VPS: imagem no GHCR, compose de produção e guia

- **Fase:** 2
- **Versão:** 0.3.0
- **Branch:** `chore/f2-deploy-vps`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0006, 0007

## O que mudou
- Workflow **Release** (`.github/workflows/release.yml`): ao criar uma tag `vX.Y.Z`, publica
  `ghcr.io/lucasvieira-tx/finai-core:X.Y.Z`, `:X.Y` e `:latest` para **linux/amd64 e
  linux/arm64**.
- `Dockerfile` com compilação cruzada (`BUILDPLATFORM` → `TARGETOS/TARGETARCH`): o build
  multi-arquitetura não usa emulação.
- `deploy/docker-compose.prod.yml` e `deploy/.env.example`.
- `deploy/README.md`: guia completo da VPS.
- Fecha a Fase 2: `VERSION` = **0.3.0**.

## Por quê
RNF-06 (deploy com um comando) e o critério de pronto da Fase 2 (bot rodando na VPS).

## Como funciona
| Ponto | Decisão |
|---|---|
| Versão rodando | Fixada no `.env` (`FINAI_VERSION`). Atualizar ou reverter = trocar o número + `pull` + `up -d` |
| Consistência | O Release **falha** se a tag não bater com o arquivo `VERSION` |
| Rede | O banco sem porta exposta; o app expõe só `127.0.0.1:8080` (`/healthz`); nenhuma porta aberta para a internet (long polling) |
| Segredos | Só no `deploy/.env` da VPS (`chmod 600`), lidos via `env_file` |
| Recursos | `mem_limit: 256m` no app; logs rotacionados (5 × 10 MB por container) |
| Migrations | Rodam sozinhas na subida (`MIGRATE_ON_START=true`, padrão) |
| Permissões do CI | `packages: write` só no job de release; o token é o `GITHUB_TOKEN` efêmero |

## Como testar
- `docker compose config` validou os dois composes (dev e prod), inclusive o erro quando falta
  `POSTGRES_PASSWORD`. O build da imagem é verificado pelo CI deste PR.
- O workflow Release só roda ao criar a tag `v0.3.0`. Depois disso, siga o `deploy/README.md`.

## Configuração
Na VPS, `deploy/.env`: `FINAI_VERSION`, `TELEGRAM_BOT_TOKEN`, `TELEGRAM_ALLOWED_USER_ID`,
`POSTGRES_PASSWORD` (e, opcionalmente, `POSTGRES_USER`, `LOG_LEVEL`, `APP_TIMEZONE`).

Uma vez no GitHub: deixar o pacote `finai-core` público (ou usar um token `read:packages`).

## Impactos e limitações
- **Não executado de verdade nesta sessão:** o workflow Release (precisa da tag), o pull da
  imagem e a subida na VPS. São os passos que você vai executar com o guia.
- O backup ainda é manual (comando no guia); a automação é a Fase 8.
- Esta versão **não** traz migrations novas: o rollback para 0.2.0 é seguro.
