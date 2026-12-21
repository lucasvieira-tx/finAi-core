# 0027 — Plano da Fase 7 (orçamentos e recorrências)

- **Fase:** 7
- **Versão:** 0.8.0
- **Branch:** `docs/f7-plano`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0004, 0015

## O que mudou
- ADR 0015 (orçamentos, recorrências e agendador próprio), como **Proposta**
- Plano detalhado da Fase 7 no `docs/ROADMAP.md`
- Fase 6 marcada como concluída (v0.7.0 publicada)

## Por quê
Regra do `CLAUDE.md`: decisões estruturais passam por ADR e aprovação antes da implementação.
Aqui são três: tabelas novas (`job_runs`, `budgets`, `budget_alerts`, `recurrences`) e uma coluna
nova em `transactions`; um agendador próprio no lugar do `robfig/cron` da ADR 0004; e o bot
mandando mensagens sem ter sido chamado. A Fase 7 cobre o PRD RF-08, RF-09 e a parte automática
do RF-10.

## Como testar
Não há código. Revise a ADR 0015 e o plano.

## Configuração
Nenhuma ainda. A ADR propõe `SCHEDULER_ENABLED`, `RECURRING_AT`, `WEEKLY_SUMMARY_ENABLED`,
`WEEKLY_SUMMARY_AT`, `MONTHLY_SUMMARY_ENABLED` e `MONTHLY_SUMMARY_AT`, todas opcionais.

## Impactos e limitações
Nada da Fase 7 é implementado antes da aprovação.
