# Roadmap

Cada fase tem **um ou mais branches de escopo**, termina com uma versão (SemVer) e só começa
depois que você aprova o plano dela. Legenda: ⬜ não iniciada · 🟨 em andamento · ✅ concluída · ⏸️ aguardando aprovação

| Fase | Status | Versão |
|---|---|---|
| 0 — Documentação e decisões | ✅ | v0.1.0 |
| 1 — Fundação | ✅ (em revisão nos PRs) | v0.2.0 |
| 2 — Bot Telegram + deploy | ⏸️ (plano a apresentar) | v0.3.0 |
| 3 — IA no texto | ⬜ | v0.4.0 |
| 4 — Categorias, contas, edição | ⬜ | v0.5.0 |
| 5 — Áudio e foto | ⬜ | v0.6.0 |
| 6 — Consultas e relatórios | ⬜ | v0.7.0 |
| 7 — Orçamentos e recorrências | ⬜ | v0.8.0 |
| 8 — Robustez → v1.0.0 | ⬜ | v1.0.0 |

---

## Fase 0 — Documentação e decisões
**Objetivo:** ter o contexto completo do projeto escrito, para qualquer pessoa ou IA continuar.
- PRD, roadmap, arquitetura proposta, ADRs, fluxo de trabalho, CLAUDE.md/AGENTS.md
- ✅ ADRs 0002–0005 aprovadas em 2026-12-21

## Fase 1 — Fundação
**Objetivo:** projeto Go compilando, com banco, migrations e Docker, sem funcionalidade de negócio.
- Atualizar Go, estrutura de pastas (`cmd/`, `internal/`), config por env, logger estruturado
- PostgreSQL via Docker Compose, migrations, camada de repositório
- Health check, Makefile, lint, CI (GitHub Actions: build + test + lint)
- **Pronto quando:** `docker compose up` sobe o app + banco e as migrations rodam
- ✅ Plano aprovado em 2026-12-21. Branches: `chore/f1-estrutura-go` ✅ · `chore/f1-postgres-migrations` ✅ · `chore/f1-ci` ✅

## Fase 2 — Bot Telegram + deploy
**Objetivo:** primeiro uso real, ainda sem IA.
- Bot com whitelist do usuário, `/start`, `/ajuda`
- `/gasto <valor> <descrição>`, `/receita ...`, `/saldo`, `/extrato`, `/desfazer`
- Categorias padrão (seed) e conta padrão
- Idempotência de updates
- Deploy na VPS (guia + compose de produção)
- **Aprovação necessária:** webhook (precisa de domínio/HTTPS) ou long polling

## Fase 3 — IA no texto
- Cliente OpenAI com structured outputs, extração de transação de texto livre
- Sugestão de categoria + regras aprendidas por correção
- Cartão de confirmação com botões inline
- Registro de custo por chamada (`ai_calls`)

## Fase 4 — Categorias, contas e edição
- CRUD de categorias e subcategorias pelo bot
- Contas e cartões de crédito (fechamento e vencimento), transferências, parcelamento
- Editar e excluir lançamentos

## Fase 5 — Áudio e foto
- Download de arquivos do Telegram, transcrição de voz
- Leitura de comprovante por vision, anexos guardados

## Fase 6 — Consultas e relatórios
- `/gastos`, perguntas em linguagem natural → filtros estruturados
- `/relatorio` com gráficos (PNG) + insights da IA
- `/exportar` CSV e PDF

## Fase 7 — Orçamentos e recorrências
- Orçamentos por categoria + alertas de 80% e 100%
- Recorrências com confirmação
- Scheduler: resumo semanal e mensal automático

## Fase 8 — Robustez (v1.0.0)
- Backup diário + cópia externa + guia de restauração
- Métricas e alertas de erro, rate limiting, revisão de segurança
- Documentação final de operação
