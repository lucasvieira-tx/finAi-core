# 0045 — Plano da Fase 10: painel financeiro local

- **Fase:** 10
- **Versão:** 1.2.0 (planejada)
- **Branch:** `claude/gallant-fermi-a6b7dt` (escopo de `docs/f10-plano`)
- **Data:** 2026-12-22
- **ADRs relacionadas:** 0018 (Aceita em 2026-12-22), 0003, 0013, 0015

## O que mudou
ADR 0018 e o plano da Fase 10 no `ROADMAP.md`: um painel no navegador da sua máquina, só
leitura, com KPIs, para onde vai o dinheiro, compromissos futuros, pontos de atenção e
comentários da IA sob demanda. O mesmo painel também sai como arquivo HTML pelo bot. Sem código.

## Por quê
Com o histórico da importação (Fase 9), dá para ver a vida financeira de uma vez, e o Telegram
mostra isso em pedaços. O dono vai rodar o finAi na própria máquina, e isso permite um painel
sem expor nada na internet. O PRD tinha deixado o "dashboard web" de fora justamente por causa
da exposição.

## Como funciona
Ver a ADR 0018:
- rotas novas no servidor HTTP que já existe, ouvindo só em `127.0.0.1`;
- link com token pedido no `/painel`, que vira cookie no primeiro acesso;
- checagem de `Host`, CSP estrita, só leitura;
- gráficos em SVG gerados em Go, sem biblioteca de JavaScript;
- pontos de atenção por regras no código;
- IA só no botão "Gerar comentários", com agregados;
- `/painel arquivo` com os mesmos templates.

Nenhuma migration nem biblioteca nova.

## Como testar
Ler a ADR e o plano. Aprovados em 2026-12-22; a fase começou por `feat/f10-base`.

## Configuração
Nenhuma nesta etapa. A fase traz `DASHBOARD_ENABLED` (padrão `false`), `DASHBOARD_TOKEN` e
`DASHBOARD_URL`.

## Impactos e limitações
- O PRD mudou o "fora do escopo" na aprovação.
- A Fase 9 ainda espera a primeira importação real. O painel depende de dados bons, então vale
  importar e revisar os extratos antes de usar o painel de verdade.
