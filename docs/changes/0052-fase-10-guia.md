# 0052 — Fase 10: guia, operação, segurança e versão 1.2.0

- **Fase:** 10
- **Versão:** 1.2.0
- **Branch:** `claude/gallant-fermi-a6b7dt` (escopo de `docs/f10-guia`)
- **Data:** 2026-12-22
- **ADRs relacionadas:** 0018

## O que mudou
- `docs/GUIA-DE-USO.md`: nova seção 12 "Painel financeiro" (`/painel`, abas, pontos de atenção,
  comentários da IA, `/painel arquivo`), com as seções seguintes renumeradas, e a referência
  rápida.
- `docs/OPERATIONS.md`:
  - seção "Painel": ligar, rodar local, túnel SSH na VPS, link fixo, problemas comuns;
  - "Da 1.1.0 para a 1.2.0" e o rollback.
- `docs/SECURITY.md`: linha do painel na revisão.
- `docs/ARCHITECTURE.md`: `dashboard/` e o fluxo do painel.
- README e CLAUDE.md atualizados.
- `VERSION` 1.2.0, `CHANGELOG` `[1.2.0]`, `deploy/.env.example` e `deploy/README.md` com a 1.2.0.

## Por quê
CLAUDE.md, regra 4: toda mudança documentada, e o guia do usuário acompanha o bot.

## Como testar
Ler o guia e seguir "Painel" em `docs/OPERATIONS.md` numa máquina com o app rodando.

## Configuração
Nenhuma além da 0046 (`DASHBOARD_*`).

## Impactos e limitações
Nenhum no código.
