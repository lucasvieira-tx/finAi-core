# 0033 — Backup automático com cópia externa criptografada e ensaio de restauração

- **Fase:** 8
- **Versão:** 1.0.0 (em andamento)
- **Branch:** `feat/f8-backup`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0012, 0016 (§1)

## O que mudou
- **Imagem nova `finai-backup`** (`deploy/backup/`): `postgres:17-alpine` + `rclone` + o script
  `finai-backup`. O Release publica junto com o app, com a mesma tag.
- **Serviço `backup` no compose de produção.** Todo dia às `BACKUP_AT` (03:30):
  - dump `pg_dump -Fc` em `~/finai/backups/finai-AAAA-MM-DD.dump`, conferido com
    `pg_restore --list`;
  - os dumps locais com mais de `BACKUP_KEEP_DAYS` (30) dias são apagados;
  - **cópia externa** com `rclone` para um remote `crypt` (o provedor não vê nem os nomes dos
    arquivos): 30 diários e 12 mensais;
  - `status.json` com o resultado.
- **Ensaio de restauração mensal** (dia 2): restaura o último dump em `finai_restore_test`,
  confere que `goose_db_version`, `accounts` e `categories` têm linhas e apaga o banco
  (`restore.json`).
- **Comandos:** `finai-backup now | list | test-restore | fetch ARQUIVO | restore ARQUIVO --yes |
  version`.
- **No app:** o compose monta `~/finai/backups` só leitura, e o job `backup_check` (07:00) avisa no
  Telegram se o último dump bom tiver mais de `BACKUP_MAX_AGE` (26h), ou se a cópia externa ou o
  ensaio falharam. Sem problema, não manda nada.
- **Guia:** `deploy/README.md` §7 (configurar o Cloudflare R2, outros provedores, restaurar, VPS nova).

## Por quê
PRD RNF-04 e o risco "Perda de dados na VPS". ADR 0016 §1.

## Como funciona
- **Rotina** (`finai-backup run`, o padrão do container): a cada minuto, se já passou de
  `BACKUP_AT` e o dump de hoje ainda não deu certo, tenta (no máximo uma vez por hora). Um dump
  local bom fecha o dia, mesmo se a cópia externa falhar (o status registra, e o app avisa).
  Ligar o container depois do horário faz o backup do dia na hora.
- **Retenção externa:** `rclone delete --min-age` em `daily/` (31 dias) e `monthly/` (12 × 31 + 1
  dias). O dump do dia 1 também vai para `monthly/`.
- **Status:** gravado de uma vez (`.tmp` + `mv`). Os erros das ferramentas vão sem aspas nem
  quebras e cortados em 300 caracteres. Nada do conteúdo do banco sai no log ou no status.
- **`internal/backup`:** `Read(path)` lê `status.json` e `restore.json` (`ErrNotConfigured` sem a
  pasta) e `Problems(st, now, maxAge, loc)` lista o que avisar. A cópia externa desligada não é
  aviso diário.
- **CI:** o job "Imagem de backup" roda `shellcheck`, monta a imagem e executa
  `deploy/backup/test.sh`: PostgreSQL 17 + migrations do app, backup com cópia externa num remote
  `crypt` local (confere que o nome não aparece em claro), ensaio, `fetch` e `restore` depois de
  mudar um dado.

| Arquivo | Papel |
|---|---|
| `deploy/backup/Dockerfile`, `deploy/backup/finai-backup` | a imagem e a rotina |
| `deploy/backup/test.sh` | teste de ponta a ponta (CI e local) |
| `deploy/docker-compose.prod.yml` | serviço `backup`, `./backups` no app (só leitura) |
| `.github/workflows/release.yml`, `ci.yml` | publica e testa a imagem nova |
| `internal/backup/backup.go` | leitura do status e problemas |
| `internal/transport/telegram/backup.go` | `BackupCheckJob` e o texto do aviso |
| `internal/config/config.go`, `cmd/finai/main.go` | `BACKUP_STATUS_FILE`, `BACKUP_MAX_AGE`, job |

## Como testar
```bash
make test
sh deploy/backup/test.sh finai-backup:dev   # depois de: docker build -t finai-backup:dev deploy/backup
```
O que os testes cobrem:
- **Go:** leitura do status (sem pasta, pasta vazia, JSON quebrado), cada problema (nunca rodou,
  nunca deu certo, atrasado, cópia externa, ensaio falhou ou velho) e o aviso no Telegram.
- **Script:** testado também nesta máquina contra um PostgreSQL local, com o rclone e um remote
  `crypt` local: dump, cópia (diário e mensal no dia 1), falha da cópia registrada, retenção
  local, rotina com `BACKUP_AT` inválido, ensaio, `fetch` e `restore`.

Na VPS: `docker compose exec backup finai-backup now` e `finai-backup list`.

## Configuração
| Variável | Onde | Padrão | Para quê |
|---|---|---|---|
| `BACKUP_AT` | backup | `03:30` | horário do backup diário |
| `BACKUP_KEEP_DAYS` | backup | `30` | dias de dumps na VPS |
| `BACKUP_REMOTE` | backup | vazio | remote `crypt` + pasta (vazio = só local) |
| `BACKUP_REMOTE_DAILY` / `_MONTHLY` | backup | `30` / `12` | retenção externa |
| `RCLONE_CONFIG_*` | backup | — | o provedor e a criptografia (segredos) |
| `BACKUP_STATUS_FILE` | app | `/backups/status.json` | onde ler o status |
| `BACKUP_MAX_AGE` | app | `26h` | idade máxima do último dump bom |

## Impactos e limitações
- A **senha do backup** precisa ficar guardada fora da VPS: sem ela, os backups externos não
  abrem.
- O dump não para o app; o `restore` precisa do app parado (o comando recusa sem `--yes`).
- O backup do dia é perdido se o banco estiver fora o dia inteiro; o app avisa no dia seguinte.
- **Rollback para 0.8.0:** é seguro; o serviço `backup` pode ficar (ele só lê o banco).
