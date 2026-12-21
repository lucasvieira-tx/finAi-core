# 0038 — Senha do banco fora da URL de conexão

- **Fase:** 8 (correção depois da 1.0.0)
- **Versão:** a definir (correção da 1.0.0)
- **Branch:** `fix/f8-senha-banco`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0007

## O que mudou
Nos dois compose (`deploy/docker-compose.prod.yml` e `docker-compose.yml`), o app recebe a senha
do banco em `PGPASSWORD`, e `DATABASE_URL` fica sem senha
(`postgres://finai@db:5432/finai?sslmode=disable`).

## Por quê
Achado no primeiro teste local do dono: com um `@` no `POSTGRES_PASSWORD`, o compose montava
`postgres://finai:abc@3021@db:5432/…` e o pgx cortava no primeiro `@`. A senha virava `abc`, o
host virava `3021@db`, e o erro (`lookup 3021@db: no such host`) mostrava **um pedaço da senha no
log**. Um `/` também quebra a URL (`invalid port`) e um `%` some com caracteres.

## Como funciona
O pgx usa `PGPASSWORD` quando a URL não tem senha. Conferido com `pgxpool.ParseConfig`: com
`PGPASSWORD=abc@3021/x%y#z?`, o host fica `db` e a senha chega inteira. O serviço `backup` já usava
`PGPASSWORD`.

## Como testar
- `docker compose config` mostra `DATABASE_URL` sem senha e `PGPASSWORD` à parte.
- Subir com uma senha com `@ / % #` e conferir `docker compose logs app` (sem erro de conexão).

## Impactos e limitações
- Quem já tem um banco criado não precisa mudar nada: a senha do banco é a mesma.
- Rodar o app fora do Docker continua usando o `DATABASE_URL` do `.env`; senhas com caracteres
  especiais ali precisam ser codificadas (`@` → `%40`) ou ir em `PGPASSWORD`.
