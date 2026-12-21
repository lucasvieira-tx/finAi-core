# Arquitetura

> **Status:** Aceita (ADRs 0002–0005 aprovadas em 2026-12-21).

## Visão geral

Um único binário Go (monólito modular) rodando em Docker na VPS, com PostgreSQL ao lado.

```
                    ┌──────────────────────── Go app (finai) ────────────────────────┐
Telegram Bot API ──▶│ transport/telegram  →  app/ (casos de uso)  →  store/ (Postgres) │──▶ PostgreSQL
   (webhook ou      │        │                     │                                  │
    long polling)   │        │                     └──▶ ai/ (OpenAI)  ──────────────────▶ OpenAI API
                    │        └── scheduler/ (cron: recorrências, resumos, backup)      │
                    │ httpserver/ (/healthz, webhook)                                  │
                    └─────────────────────────────────────────────────────────────────┘
```

## Estrutura de pastas planejada

```
cmd/finai/main.go            # entrypoint: carrega config, injeta dependências, sobe tudo
internal/
  config/                    # leitura e validação de variáveis de ambiente
  domain/money/              # reais ↔ centavos (Parse/Format)
  app/                       # casos de uso (Ledger: lançar, extrato, saldo, desfazer…)
  store/postgres/            # pool pgx, migrations, queries (queries/*.sql → sqlcgen/ gerado)
    pgtest/                  # bancos isolados para testes de integração
  ai/                        # cliente OpenAI, prompts, schemas, registro de custo
  transport/telegram/        # long polling, Dispatcher (whitelist, idempotência, rotas), Client
  scheduler/                 # jobs agendados
  report/                    # geração de gráficos, CSV, PDF
migrations/                  # SQL versionado (goose), embutido no binário via embed.FS
deploy/                      # docker-compose.prod.yml, guia da VPS
docs/                        # toda a documentação
```

**Regra de dependência:** `transport` → `app` → `domain`; `app` usa as interfaces de `store` e
`ai`, definidas em `app`. O `domain` não importa nada de infraestrutura. Isso permite testar os
casos de uso com fakes.

## Fluxo principal: registrar um gasto por texto

1. O Telegram envia o update e o handler verifica a whitelist e a idempotência (`update_id`)
2. Comando (`/gasto`) → `app.Ledger.Add` confirmado. Texto livre → `app.FreeText.Interpret`:
   `ai.Client.Structured` (schema estrito) e validação de cada campo no código
3. Categoria: `#tag` digitada → regra aprendida (`category_rules`) → sugestão da IA → Outros
4. Texto livre cria a transação com `status=pending` e envia o cartão com botões (`lanc:*`)
5. Callback `✅` → `status=confirmed` (Fase 4+: verifica orçamento → alerta)
6. Callback `🏷️` → seletor (raiz → subcategoria) → atualiza e grava `category_rules`

## Decisões

Veja `docs/decisions/`.
