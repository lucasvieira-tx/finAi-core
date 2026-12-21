# Changelog

Todas as mudanças relevantes deste projeto são registradas aqui.
Formato: [Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/) · Versionamento: [SemVer](https://semver.org/lang/pt-BR/).
Explicações detalhadas de cada mudança: `docs/changes/`.

## [Não lançado]

## [0.1.0] - 2026-12-21 — Fase 0: Documentação
### Adicionado
- PRD do produto (`docs/PRD.md`), roadmap em 9 fases (`docs/ROADMAP.md`) e arquitetura proposta
- ADRs: 0001 Telegram (aceita); 0002 PostgreSQL, 0003 sem Gin/Airflow, 0004 bibliotecas,
  0005 Go e monólito modular (propostas)
- Fluxo de trabalho (`docs/WORKFLOW.md`), templates de ADR e de mudança
- Contexto para IAs: `CLAUDE.md` e `AGENTS.md`
- Arquivo `VERSION`

### Alterado
- Canal de mensagens: WhatsApp → **Telegram** (ADR 0001)
- README reescrito com a visão atual

### Removido
- `CHANGELOG` antigo (substituído por este arquivo)
- `cmd/app/main.go` vazio (entrypoint passa a ser `cmd/finai/` na Fase 1)
