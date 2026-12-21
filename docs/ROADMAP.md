# Roadmap

Cada fase tem **um ou mais branches de escopo**, termina com uma versão (SemVer) e só começa
depois que você aprova o plano dela. Legenda: ⬜ não iniciada · 🟨 em andamento · ✅ concluída · ⏸️ aguardando aprovação

| Fase | Status | Versão |
|---|---|---|
| 0 — Documentação e decisões | ✅ | v0.1.0 |
| 1 — Fundação | ✅ | v0.2.0 |
| 2 — Bot Telegram + deploy | ✅ (imagem publicada; deploy na VPS com o dono) | v0.3.0 |
| 3 — IA no texto | 🟨 (código pronto; PRs, tag e primeira chamada real com o dono) | v0.4.0 |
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
- ✅ Plano e ADRs 0006/0007 aprovados em 2026-12-21

| Branch | Entrega |
|---|---|
| `docs/f2-plano` ✅ | ADRs 0006/0007, este plano, ajustes no WORKFLOW (tags, PRs empilhados) |
| `feat/f2-telegram-bot` ✅ | Conexão com o bot (long polling), whitelist do `TELEGRAM_ALLOWED_USER_ID`, idempotência por `update_id`, `/start`, `/ajuda`, recuperação de pânico nos handlers |
| `feat/f2-comandos-lancamento` ✅ | `internal/domain/money` (parse/format BRL: `45`, `45,90`, `1.234,56`, `R$ 10`); `/gasto` e `/receita` com `#categoria` opcional; `/saldo`; `/extrato` (paginado com botões); `/desfazer`; `/categorias` (só leitura, adicionado) |
| `chore/f2-deploy-vps` ✅ | Publicação da imagem no GHCR ao criar tag; `deploy/docker-compose.prod.yml`; `deploy/README.md` (guia da VPS) |

**Exemplos de uso ao final da fase:**
```
/gasto 45,90 ifood #delivery   → 💸 R$ 45,90 · Delivery · Carteira · hoje
/receita 5000 salário #salario → 💰 R$ 5.000,00 · Salário
/saldo                         → Carteira: R$ 4.954,10
/extrato                       → últimos 10 lançamentos  [◀️] [▶️]
/desfazer                      → remove o último lançamento (com confirmação)
```
Sem `#categoria`, o lançamento vai para "Outros". A sugestão automática chega na Fase 3 com a IA.
Lançamentos por comando já entram **confirmados** (você digitou os dados; não há sugestão da IA).

**Pronto quando:** o bot responde no seu Telegram, rodando na VPS, e os lançamentos aparecem no
`/saldo` e no `/extrato`.

## Fase 3 — IA no texto
**Objetivo:** mandar "gastei 45,90 no ifood ontem" e confirmar com um toque.
- ✅ Plano e ADR 0008 aprovados em 2026-12-21
- ✅ `feat/f3-cliente-ia` ([0010](changes/0010-fase-3-cliente-ia.md))
- ✅ `feat/f3-texto-livre` ([0011](changes/0011-fase-3-texto-livre.md))

| Branch | Entrega |
|---|---|
| `docs/f3-plano` ✅ | ADR 0008 e este plano |
| `feat/f3-cliente-ia` ✅ | `internal/ai`: cliente OpenAI (structured outputs, timeout), tabela `ai_calls` com custo por chamada, teto mensal, `AI_ENABLED`, comando `/uso` |
| `feat/f3-texto-livre` ✅ | Extração de lançamento do texto livre; lançamento `pending` + cartão `[✅ Confirmar] [🏷️ Categoria] [❌ Cancelar]`; seletor de categoria por botões (categoria → subcategoria); tabela `category_rules` (aprende com as correções e vale também no `/gasto` sem tag); `VERSION` 0.4.0 |

**Como vai ficar:**
```
Você: gastei 45,90 no ifood ontem
Bot:  💸 R$ 45,90 · Delivery (Alimentação)
      ifood · Carteira · ontem
      [✅ Confirmar] [🏷️ Categoria] [❌ Cancelar]
Você: (toca em ✅)
Bot:  ✅ Despesa registrada …                         [↩️ Desfazer]

Você: recebi 1200 do freela do site
Bot:  💰 R$ 1.200,00 · Freelance …  [✅] [🏷️] [❌]

Você: /uso
Bot:  IA em dezembro: 37 chamadas · US$ 0,04 de US$ 5,00
```

**Fora desta fase (vai para as próximas):** perguntas ("quanto gastei com uber?") → Fase 6;
escolher a conta pelo texto ("no nubank") → Fase 4; áudio e foto → Fase 5. Se faltar o valor,
o bot pede para reenviar a mensagem com ele, sem conversa em várias etapas.

**Pronto quando:** texto livre vira um lançamento pendente com a categoria certa na maioria das
vezes, a confirmação e a correção funcionam por botões, e o custo aparece no `/uso`.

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
