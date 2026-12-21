# 0005 — Plano da Fase 2 e ajustes de fluxo

- **Fase:** 2
- **Versão:** 0.3.0 (em andamento)
- **Branch:** `docs/f2-plano`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0006, 0007

## O que mudou
- ADR 0006 (long polling) e ADR 0007 (deploy via GHCR), aprovadas pelo dono em 2026-12-21
- Plano detalhado da Fase 2 no `docs/ROADMAP.md`
- `docs/WORKFLOW.md`: as tags passam a ser criadas pelo dono, e entrou um aviso sobre PRs
  empilhados (o problema da Fase 1)

## Por quê
O `CLAUDE.md` exige que mudanças de infraestrutura passem por ADR e aprovação antes da
implementação. O incidente dos PRs empilhados da Fase 1 virou regra documentada.

## Como testar
Não há código. Revise as ADRs 0006 e 0007 e o plano.

## Configuração
Nenhuma.

## Impactos e limitações
Nada da Fase 2 é implementado antes da aprovação das ADRs.
