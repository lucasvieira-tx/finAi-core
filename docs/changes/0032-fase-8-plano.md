# 0032 — Plano da Fase 8 (robustez e v1.0.0)

- **Fase:** 8
- **Versão:** 1.0.0 (em andamento)
- **Branch:** `docs/f8-plano`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0007, 0012, 0015, 0016

## O que mudou
- ADR 0016 (backup automático, observabilidade pelo bot e limites de uso) como **Proposta**
- Plano detalhado da Fase 8 no `docs/ROADMAP.md`
- Fase 7 marcada como concluída (v0.8.0 publicada)

## Por quê
Regra do `CLAUDE.md`: decisões estruturais passam por ADR e aprovação antes da implementação.
Aqui são uma imagem nova no deploy (`finai-backup`), um serviço externo para a cópia do backup,
ferramentas novas no CI (`govulncheck`, Dependabot) e mudanças no compose de produção. A Fase 8
cobre o PRD RNF-01, RNF-04 e RNF-05 e responde à questão em aberto do PRD sobre o destino da cópia
externa do backup.

## Como testar
Não há código. Revise a ADR 0016 e o plano.

## Configuração
Nenhuma ainda. A ADR propõe, no app, `BACKUP_STATUS_FILE`, `BACKUP_MAX_AGE`,
`ERROR_ALERTS_ENABLED`, `HEARTBEAT_URL`, `RATE_LIMIT_MESSAGES` e `RATE_LIMIT_AI`; no backup,
`BACKUP_AT`, `BACKUP_KEEP_DAYS`, `BACKUP_REMOTE` e as `RCLONE_CONFIG_*` do provedor.

## Impactos e limitações
A implementação segue nos branches `feat/f8-*`, `chore/f8-seguranca` e `docs/f8-operacao`, um por
escopo, e só começa com a ADR 0016 aceita. A cópia externa depende de o dono criar a conta no
provedor escolhido.
