# 0001 — Documentação inicial, PRD e decisões

- **Fase:** 0
- **Versão:** 0.1.0
- **Branch:** `claude/gallant-volta-5gkrnf` (escopo `docs/f0-prd`; nome imposto pela sessão do Claude Code)
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0001–0005

## O que mudou
O repositório tinha só um README de visão (WhatsApp + MongoDB) e um `main.go` vazio. Esta
mudança cria toda a base documental: PRD, roadmap em fases, arquitetura proposta, ADRs, fluxo
de trabalho, templates e arquivos de contexto para IAs (`CLAUDE.md`, `AGENTS.md`).

## Por quê
- O projeto será desenvolvido em parceria com IA, então qualquer sessão nova precisa entender
  o contexto completo só lendo o repositório.
- A troca de WhatsApp por Telegram e a revisão da stack precisavam ficar registradas.

## Como funciona
| Arquivo | Papel |
|---|---|
| `CLAUDE.md` / `AGENTS.md` | Ponto de entrada para IAs: contexto, regras, onde está cada coisa |
| `docs/PRD.md` | O que o produto faz e por quê |
| `docs/ROADMAP.md` | Fases, status e versões |
| `docs/ARCHITECTURE.md` | Como o sistema é organizado |
| `docs/decisions/` | ADRs (decisões estruturais e status de aprovação) |
| `docs/WORKFLOW.md` | Branches, commits, versionamento, documentação obrigatória |
| `docs/changes/` | Explicação de cada mudança (este arquivo) |
| `CHANGELOG.md` + `VERSION` | Histórico resumido e versão atual |

Também foram removidos o `CHANGELOG` antigo (sem extensão), substituído por `CHANGELOG.md`,
e o `cmd/app/main.go` vazio (o entrypoint será criado em `cmd/finai/` na Fase 1). O README foi
reescrito.

## Como testar
Não há código. Revise os documentos, em especial o PRD e as ADRs.

## Configuração
Nenhuma.

## Impactos e limitações
- O `go.mod` continua em Go 1.18 até a Fase 1, quando será atualizado (ADR 0005).
- ADRs 0002–0005 aprovadas pelo dono em 2026-12-21; arquitetura e modelo de dados passam a valer.
