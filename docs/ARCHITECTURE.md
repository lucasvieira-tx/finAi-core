# Arquitetura

> **Status:** Aceita (ADRs 0002–0005 aprovadas em 2026-12-21; atualizada na 1.2.0).

## Visão geral

Um único binário Go (monólito modular) rodando em Docker na VPS, com PostgreSQL ao lado e um
contêiner de backup que só lê o banco.

```
                    ┌──────────────────────── app (finai, distroless) ──────────────────────┐
Telegram Bot API ◀─▶│ transport/telegram ─▶ app/ (casos de uso) ─▶ store/postgres ──────────┼─▶ PostgreSQL ◀── backup
 (long polling)     │   │  whitelist, chat privado,     │                                   │   (db)          (pg_dump diário,
                    │   │  limite/min, idempotência     └─▶ ai/ (limite/min, teto US$) ─────┼─▶ OpenAI API     rclone crypt ─▶ destino
                    │   ├── scheduler/ (recorrências, resumos, limpeza, backup_check)        │                 externo; status.json)
                    │   │      └─ lê ~/finai/backups/status.json (backup/) ◀────────────────┼───────────────────────┘
                    │   └── report/ (PNG, CSV, PDF)                                         │
                    │ httpserver/ (/healthz: banco + agendador; batimento ─▶ HEARTBEAT_URL) │
                    │   └── dashboard/ (/painel, só 127.0.0.1 + token; lê app.Ledger)      │
                    │ logger/ (JSON mascarado; Alerter: erro ─▶ 🚨 no Telegram)             │
                    └───────────────────────────────────────────────────────────────────────┘
```

## Estrutura de pastas

```
cmd/finai/main.go            # entrypoint: carrega config, injeta dependências, sobe tudo (runAll)
internal/
  config/                    # leitura e validação de variáveis de ambiente
  logger/                    # slog JSON com mascaramento; Alerter (aviso de erro no Telegram)
  httpserver/                # /healthz (HealthChecker) e Heartbeat (batimento externo)
  version/                   # versão via ldflags
  domain/money/              # reais ↔ centavos (Parse/Format)
  app/                       # casos de uso: Ledger, FreeText, períodos, relatórios, orçamentos,
                             # recorrências, resumos
  store/postgres/            # pool pgx, migrations, queries (queries/*.sql → sqlcgen/ gerado)
    pgtest/                  # bancos isolados para testes de integração
  ai/                        # cliente OpenAI: schema estrito, custo, teto mensal, limite por minuto
  ratelimit/                 # janela deslizante em memória
  transport/telegram/        # long polling, Dispatcher (whitelist, rotas, perguntas), handlers,
                             # /status
  scheduler/                 # agendador com job_runs (uma vez por período)
  report/                    # gráficos PNG, CSV, PDF
  backup/                    # lê o status.json/restore.json do contêiner de backup
  dashboard/                 # painel local (ADR 0018): segurança, abas, templates, arquivo HTML
    chart/                   # gráficos SVG (colunas, linha, barras, sparkline)
  statement/                 # texto do extrato em PDF → linhas de movimento mascaradas (ADR 0017)
migrations/                  # SQL versionado (goose), embutido no binário via embed.FS
deploy/                      # docker-compose.prod.yml, guia da VPS, .env.example
  backup/                    # imagem finai-backup (Dockerfile, script, teste de ponta a ponta)
docs/                        # toda a documentação (OPERATIONS e SECURITY incluídos)
```

**Regra de dependência:** `transport` → `app` → `domain`; `app` usa as interfaces de `store` e
`ai`, definidas em `app`. O `domain` não importa nada de infraestrutura. `report`, `statement`, `backup` e
`dashboard/chart` só recebem ou leem dados prontos (não acessam banco nem IA). Isso permite testar os casos de uso com
fakes.

## Fluxo principal: registrar um gasto por texto

1. O Telegram envia o update; o `Dispatcher` confere a whitelist e o chat privado, o limite por
   minuto e a idempotência (`update_id`)
2. Comando (`/gasto`) → `app.Ledger.Add` confirmado. Texto livre → `app.FreeText.Understand`:
   `ai.Client.Structured` (schema estrito) e validação de cada campo no código
3. Categoria: `#tag` digitada → regra aprendida (`category_rules`) → sugestão da IA → Outros
4. Texto livre cria a transação com `status=pending` e envia o cartão com botões
5. Callback `✅` → `status=confirmed` → alertas de orçamento (80/100%)
6. Callback `🏷️` → seletor (raiz → subcategoria) → atualiza e grava `category_rules`

## Fluxo da importação de um extrato (ADR 0017)

1. PDF no chat → `telegram/imports.go` baixa (até 10 MB) → `app.Importer.Read`: arquivo já
   importado? `@conta`/`#tag` da legenda → `statement.Read` (texto por posição, só linhas com data
   ou valor, cada uma mascarada). O rascunho fica só na memória; o PDF é descartado
2. Prévia com o que foi mascarado; 👁️ manda o `Prompt()` exato. Nada foi para a IA
3. 🤖 → `Categorize`: blocos de 100 linhas para a IA (finalidade `import`); o código confere cada
   movimento contra a linha original, escolhe a categoria (legenda → regra → IA → Outros), tira os
   repetidos e grava uma importação pendente numa transação só
4. Resumo → revisão por categoria, transferências entre contas (`import_merge_id`), repetidos →
   ✅ `Confirm` (o lado reaproveitado sai) → comparação com o saldo final do extrato
5. `/importacoes` → ↩️ `Undo` exclui o lote e devolve o que foi reaproveitado

## Painel (ADR 0018)

1. `/painel` → link `http://127.0.0.1:8080/painel?t=<token>` só no chat do dono
2. `dashboard.Handler.ServeHTTP`: `Host` local, token na URL → cookie + 303 sem o token; sem
   token ou errado → 404; só `GET` (o `POST` dos comentários tem CSRF próprio); CSP e cabeçalhos
3. `app.Ledger.Dashboard(DashboardQuery)` calcula tudo em Go a partir de três consultas
   (`queries/dashboard.sql`): 12 meses de lançamentos confirmados, saldos por mês e conta,
   parcelas futuras. Os pontos de atenção (`app/attention.go`) são uma função pura
4. Templates `html/template` + SVG do `chart` (sem JS de terceiros, sem estilo inline)
5. `/painel arquivo` → `RenderFile`: os mesmos templates num HTML único com CSS/JS dentro

## Operação

- **Agendador** (`internal/scheduler`): `purge_attachments` (03:00), `recurrences`
  (`RECURRING_AT`), `backup_check` (07:00), `weekly_summary`, `monthly_summary`.
- **Backup** (contêiner `backup`): dump às `BACKUP_AT`, cópia externa criptografada, ensaio no
  dia 2. O app só lê o resultado.
- **Quando algo quebra:** `/status`, aviso 🚨 no Telegram para cada erro do log (sem dados) e o
  batimento externo para quando o próprio bot cai. Detalhes em `docs/OPERATIONS.md`.

## Decisões

Veja `docs/decisions/`.
