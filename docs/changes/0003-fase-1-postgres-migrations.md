# 0003 — PostgreSQL, migrations e Docker

- **Fase:** 1
- **Versão:** 0.2.0 (em andamento)
- **Branch:** `chore/f1-postgres-migrations`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0002, 0004

## O que mudou
O app passa a usar o PostgreSQL. As migrations são versionadas e embutidas no binário. A
camada de acesso usa queries tipadas geradas pelo `sqlc`. A primeira migration cria o schema
central, e a segunda cria os dados iniciais (conta e categorias padrão). Também entraram o
`Dockerfile`, o `docker-compose.yml` e os subcomandos `migrate`, `healthcheck` e `version`.

## Por quê
Fase 1 do roadmap. Atende PRD §8 (modelo de dados), RF-04 (categorias padrão), RNF-02
(centavos), RNF-06 (deploy com um comando), RNF-07 (testes com banco real) e RNF-09
(idempotência).

## Como funciona

### Schema (`migrations/00001_schema_inicial.sql`)
| Tabela | Destaques |
|---|---|
| `accounts` | tipos `checking/wallet/savings/credit_card`; `closing_day`/`due_day` só para cartão; no máximo **uma** conta padrão; nome único entre as ativas |
| `categories` | `kind` income/expense; subcategorias via `parent_id`; nome único entre irmãs ativas; arquivamento com `archived_at` (o histórico é preservado) |
| `transactions` | `amount_cents > 0` (o sinal vem do `kind`); `status` pending/confirmed; `source` (command/text/audio/photo/recurring); exclusão lógica via `deleted_at`; *checks* garantem o formato da transferência (destino ≠ origem, sem categoria) e das parcelas |
| `processed_updates` | `update_id` do Telegram como PK: `INSERT … ON CONFLICT DO NOTHING` diz se o update é novo |

As tabelas de orçamentos, recorrências, regras de categoria, anexos e `ai_calls` entram nas
fases em que forem usadas.

### Dados iniciais (`00002_dados_iniciais.sql`)
- Conta padrão **Carteira**.
- Despesas: Alimentação (Mercado, Restaurante, Delivery), Transporte (Combustível, App de
  transporte, Transporte público), Moradia (Aluguel, Contas da casa), Saúde, Lazer, Educação,
  Assinaturas, Compras, Outros.
- Receitas: Salário, Freelance, Rendimentos, Outros.

### Código
| Caminho | Papel |
|---|---|
| `migrations/embed.go` | `embed.FS` com os `.sql`, para o binário carregar as próprias migrations |
| `internal/store/postgres` | `Open` (pool pgx + ping), `Migrate(up/down/status)` com goose, e `Store` como `HealthChecker` do `/healthz` |
| `internal/store/postgres/queries/*.sql` | Queries escritas à mão |
| `internal/store/postgres/sqlcgen/` | Código **gerado** (`make sqlc`). Não edite à mão |
| `internal/store/postgres/pgtest` | Cria um banco novo e isolado por teste: usa `TEST_DATABASE_URL` ou sobe `postgres:17-alpine` via testcontainers; sem nenhum dos dois, o teste é pulado |
| `cmd/finai` | Subcomandos `serve` (padrão), `migrate up\|down\|status`, `healthcheck`, `version` |
| `Dockerfile` | Build multi-stage → imagem distroless, sem shell, usuário não-root, com `HEALTHCHECK` |
| `docker-compose.yml` | `db` (Postgres 17 com volume e healthcheck) + `app`. Portas expostas só em `127.0.0.1` |

Por padrão o app aplica as migrations pendentes ao subir (`MIGRATE_ON_START=true`).

## Como testar
```bash
cp .env.example .env          # ajuste POSTGRES_PASSWORD (e a mesma senha no DATABASE_URL)
make up                       # sobe app + banco
curl -s localhost:8080/healthz
# {"status":"ok","version":"0.1.0","checks":{"database":"ok"}}

make test                     # integração via Docker (testcontainers)
# ou, com um Postgres já rodando:
TEST_DATABASE_URL=postgres://postgres@localhost:5432/postgres?sslmode=disable make test
```
Os testes cobrem: migrations idempotentes e reversíveis, dados iniciais, criar e ler
transação, 7 violações de constraint, idempotência de updates, health check e o não vazamento
da senha em erro de URL.

## Configuração
Novas variáveis: `DATABASE_URL` (**obrigatória**), `DB_MAX_CONNS` (padrão 5),
`MIGRATE_ON_START` (padrão true), além de `POSTGRES_USER/PASSWORD/DB` para o compose.

## Impactos e limitações
- O build da imagem Docker e o `docker compose up` **não puderam ser executados** no ambiente
  de desenvolvimento desta sessão (não há Docker nele). O app e os testes foram validados
  contra um PostgreSQL 16 local. O CI (próximo branch) vai construir a imagem e rodar os testes
  com Postgres 17.
- Regra: uma migration mergeada em `main` **nunca** é editada. Crie outra (`make migration name=...`).
- O *down* da migration 00002 apaga a conta e as categorias. Ele falha de propósito se já
  existirem transações (FK), o que protege os dados.
