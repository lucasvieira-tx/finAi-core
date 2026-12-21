# 0037 — Guia de operação e versão 1.0.0

- **Fase:** 8
- **Versão:** 1.0.0
- **Branch:** `docs/f8-operacao`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0007, 0016

## O que mudou
- **`docs/OPERATIONS.md`** (novo): visão rápida (onde fica cada coisa), instalar, atualizar
  (com a passagem da 0.8.x para a 1.0.0), voltar versão, backup, destino externo (R2, B2 e Google
  Drive), restaurar na mesma VPS e numa VPS nova, **o que cada aviso quer dizer e o que fazer**,
  e manutenção (disco, Dependabot, sistema, PostgreSQL de versão maior, segredos).
- **Revistos:** `README.md` (status 1.0.0 e links novos), `docs/ARCHITECTURE.md` (diagrama com o
  backup, a observabilidade e os limites; pastas atuais), `deploy/README.md` (versão do exemplo,
  `docker compose pull` baixa as duas imagens, `/healthz` com o agendador, links para o guia de
  operação), `CLAUDE.md`.
- **Versão 1.0.0:** `VERSION`, `CHANGELOG.md` (seção `[1.0.0]`), `FINAI_VERSION` no
  `deploy/.env.example`, ROADMAP e docs 0032–0036.

## Por quê
O "pronto quando" da Fase 8: qualquer pessoa (ou IA) consegue operar, atualizar e restaurar
seguindo um guia só.

## Como testar
- Os comandos do guia de restauração são os mesmos testados em `deploy/backup/test.sh` e no
  compose endurecido (0036).
- Depois da tag `v1.0.0`: o Release publica `finai-core` e `finai-backup` com as tags `1.0.0`,
  `1.0` e `latest`.

## Impactos e limitações
- Só documentação e versão; nenhum código muda.
