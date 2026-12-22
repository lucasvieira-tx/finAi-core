# Guia de operação

Como manter o finAi rodando na VPS: instalar, atualizar, voltar versão, backup e restauração, e o
que fazer com cada aviso. O passo a passo da instalação está no [guia de deploy](../deploy/README.md);
este guia é o "como eu…" do dia a dia. Segurança e troca de segredos: [SECURITY.md](SECURITY.md).

> Todos os comandos rodam em `~/finai` na VPS, com `export COMPOSE_FILE=docker-compose.prod.yml`
> (deploy §5). Nenhum comando aqui precisa de `-v`: **nunca** rode `docker compose down -v`.

## Visão rápida

| O quê | Onde |
|---|---|
| Serviços | `db` (PostgreSQL 17), `app` (o bot), `backup` (dump diário e cópia externa) |
| Configuração e segredos | `~/finai/.env` (`chmod 600`); modelo: `deploy/.env.example` da versão |
| Dados | volume Docker `finai_pgdata` (inclui as fotos dos comprovantes) |
| Backups na VPS | `~/finai/backups/` (dumps `600`, `status.json`, `restore.json`) |
| Backups externos | o remote do `BACKUP_REMOTE` (criptografado), `daily/` e `monthly/` |
| Painel | `/painel` no bot (com `DASHBOARD_ENABLED=true`); abre em `127.0.0.1:8080` (na VPS, por túnel SSH) |
| Saúde | `/status` no bot; `curl -s 127.0.0.1:8080/healthz`; `docker compose ps` |
| Logs | `docker compose logs --tail 100 app` (ou `db`, `backup`) |

**Rotina do dono:** nenhuma, se tudo der certo. O bot só fala quando algo precisa de você. Uma vez
por mês, vale olhar o `/status` e aprovar (ou não) os PRs do Dependabot no GitHub.

## Instalar

Siga o [guia de deploy](../deploy/README.md) §1 a §5. Para a 1.0.0 completa, depois da §5:
1. configure a cópia externa do backup (deploy §7, "Configurar a cópia externa");
2. opcional, configure o batimento externo (deploy §8);
3. mande `/status` no bot e confira banco, backup e agendador.

## Atualizar

```bash
cd ~/finai
V=1.2.0   # a versão nova (veja as Releases no GitHub)
sed -i "s/^FINAI_VERSION=.*/FINAI_VERSION=$V/" .env
curl -fsSLO https://raw.githubusercontent.com/lucasvieira-tx/finAi-core/v$V/deploy/docker-compose.prod.yml
curl -fsSL  https://raw.githubusercontent.com/lucasvieira-tx/finAi-core/v$V/deploy/.env.example -o .env.example.novo
diff <(grep -o '^[A-Z_]*=' .env | sort) <(grep -o '^[A-Z_]*=' .env.example.novo | sort)   # variáveis novas
docker compose exec backup finai-backup now   # backup antes de atualizar
docker compose pull && docker compose up -d
docker compose logs --tail 50 app             # as migrations novas rodam sozinhas na subida
```

Antes, leia a seção da versão no `CHANGELOG.md`: ela diz se há migration e se a volta é segura.

### Da 0.8.x para a 1.0.0

A 1.0.0 não tem migration. O que muda:
1. **Serviço novo `backup`** (imagem `finai-backup`, mesma tag): vem no compose novo. O
   `docker compose pull` baixa as duas imagens.
2. **Variáveis novas** (todas opcionais, com padrão): `BACKUP_AT`, `BACKUP_KEEP_DAYS`,
   `BACKUP_REMOTE` e as `RCLONE_CONFIG_*` (backup); `BACKUP_MAX_AGE`, `ERROR_ALERTS_ENABLED`,
   `HEARTBEAT_URL`, `RATE_LIMIT_MESSAGES`, `RATE_LIMIT_AI` (app). Copie os blocos do
   `.env.example` novo.
3. **Compose endurecido:** o app roda com o disco só leitura e sem capacidades. Nada a fazer.
4. Sem `BACKUP_REMOTE`, o backup fica só na VPS (e o `/status` mostra "cópia externa desligada").
   Configure a cópia externa logo depois (deploy §7).

Depois de subir: `docker compose exec backup finai-backup now` e `/status`.

### Da 1.0.0 para a 1.1.0

A 1.1.0 traz a importação de extratos em PDF e **uma migration** (`00010`: tabela `imports` e
três colunas novas em `transactions`). Ela roda sozinha na subida. O que muda:
1. **Variáveis novas** (todas com padrão): `IMPORT_ENABLED=true`, `IMPORT_OWNER_NAMES=` e
   `IMPORT_MAX_LINES=1000`. Vale preencher `IMPORT_OWNER_NAMES` com o seu nome como aparece nos
   extratos, separado por vírgula (ex.: `João Lucas Vieira,JOAO L VIEIRA`). Assim ele vira
   `[você]` antes de ir para a IA, e o bot acha as transferências entre as suas contas.
2. A importação usa a IA (`OPENAI_MODEL`, finalidade "importação de extratos" no `/uso`). Um
   extrato de 3 meses costuma custar alguns centavos de dólar; ele conta no mesmo teto mensal.
3. Nada a fazer no compose.

Depois de subir: `docker compose logs --tail 50 app` (procure a migration 00010) e `/status`.

### Da 1.1.0 para a 1.2.0

A 1.2.0 traz o painel financeiro (ADR 0018) e **não tem migration**. O que muda:
1. **Variáveis novas:** `DASHBOARD_ENABLED=false`, `DASHBOARD_TOKEN=` e
   `DASHBOARD_URL=http://127.0.0.1:8080`. O painel vem **desligado**: ligue com
   `DASHBOARD_ENABLED=true` e veja a seção [Painel](#painel).
2. O compose novo deixa explícito `HTTP_ADDR: ":8080"` dentro do container. A porta continua
   publicada só em `127.0.0.1`. Baixe o compose da versão, como em todo update.
3. Os comentários da IA no painel só rodam quando você clica (finalidade `insights` no `/uso`).

Depois de subir: `/painel` no bot e o túnel abaixo.

## Painel

O painel é servido pelo próprio app, na mesma porta do `/healthz`, e só aceita conexões de
`127.0.0.1`/`localhost`. Para ligar:

```bash
sed -i 's/^DASHBOARD_ENABLED=.*/DASHBOARD_ENABLED=true/' .env
docker compose up -d app
```

**Rodando na sua máquina** (`make run` ou `make up`): mande `/painel` no bot e abra o link.

**Rodando na VPS:** a porta não está aberta para a internet (e não deve estar). Abra um túnel
SSH a partir do seu computador e deixe o terminal aberto enquanto usa o painel:

```bash
ssh -N -L 8080:127.0.0.1:8080 usuario@sua-vps
```

Depois abra o link do `/painel` no navegador do seu computador. Se a porta 8080 já estiver em
uso aí, troque o primeiro número (ex.: `-L 9090:127.0.0.1:8080`) e use `DASHBOARD_URL` com a
mesma porta, ou só troque a porta no link.

**Link fixo:** sem `DASHBOARD_TOKEN`, cada reinício gera um link novo (o antigo para de
funcionar). Para guardar nos favoritos, fixe um token no `.env` e reinicie o app:

```bash
openssl rand -hex 32
```

**Longe do computador:** `/painel arquivo` (ou o botão 📄) manda o painel do mês como arquivo
HTML. Ele abre no celular, sem túnel.

| Sintoma | O que fazer |
|---|---|
| "Página não encontrada" | O link é de antes do último reinício (peça `/painel` de novo) ou o cookie expirou (12 h): abra o link do bot de novo |
| O navegador não conecta | Na VPS, o túnel não está aberto. Na sua máquina, veja se o app está no ar (`curl -s 127.0.0.1:8080/healthz`) |
| Abriu por um IP da rede ou um nome que não é `localhost`/`127.0.0.1` | Recusado de propósito (ADR 0018): use o túnel |
| Aviso no log "painel ligado com HTTP_ADDR aceitando a rede" | Fora do Docker, use `HTTP_ADDR=127.0.0.1:8080`. No Docker é esperado (a porta é publicada só em `127.0.0.1`) |

## Voltar versão (rollback)

```bash
sed -i 's/^FINAI_VERSION=.*/FINAI_VERSION=0.8.0/' .env   # a versão anterior
curl -fsSLO https://raw.githubusercontent.com/lucasvieira-tx/finAi-core/v0.8.0/deploy/docker-compose.prod.yml
docker compose up -d --remove-orphans
```

- **Sem migration entre as duas versões** (veja o `CHANGELOG.md`): é só isso.
- **Com migration:** a versão antiga pode não entender o banco novo. Volte o banco também:
  restaure o backup feito antes de atualizar (abaixo) e então suba a versão antiga. O que foi
  lançado depois do backup se perde.
- Da 1.2.0 para a 1.1.0: seguro (sem migration). As variáveis `DASHBOARD_*` são ignoradas.
- Da 1.1.0 para a 1.0.0: a 1.0.0 não conhece a tabela `imports`, mas funciona com ela. Se você
  nunca importou um extrato, dá para voltar só a imagem. Se importou, o mais seguro é desfazer
  as importações em `/importacoes` antes, ou restaurar o backup de antes de atualizar. A 1.0.0
  conta os lançamentos importados normalmente, mas não deixa desfazê-los. Para tirar a
  migration (só se precisar), rode `docker compose run --rm app migrate down` **antes** de
  trocar a versão, ainda com a imagem 1.1.0. Ela falha enquanto houver lançamentos importados.
- Da 1.0.0 para a 0.8.0: seguro (sem migration). O `--remove-orphans` tira o serviço `backup`,
  que a 0.8.0 não conhece; os arquivos em `~/finai/backups` ficam.

## Backup

**O que roda sozinho:** dump diário às `BACKUP_AT` (03:30), 30 dias na VPS, cópia externa
criptografada (30 diários e 12 mensais) e um ensaio de restauração todo dia 2. Às 07:00, o app
avisa se algo deu errado. Detalhes: deploy §7.

| Para… | Comando |
|---|---|
| fazer um backup agora | `docker compose exec backup finai-backup now` |
| ver os backups locais e externos | `docker compose exec backup finai-backup list` |
| ensaiar a restauração agora | `docker compose exec backup finai-backup test-restore` |
| ver o que a rotina fez | `docker compose logs --tail 50 backup` |
| ver o último resultado | `cat ~/finai/backups/status.json` (e `restore.json`) |

**Guarde fora da VPS** (gerenciador de senhas): a senha do backup e o salt (os dois `rclone
obscure`), as chaves do provedor e uma cópia do `.env`. Sem a senha do backup, os backups
externos não abrem.

### Destino externo

O guia (deploy §7) cobre o **Cloudflare R2** (recomendado: 10 GB grátis, sem custo de saída).
Outros provedores mudam só as variáveis do remote de baixo; o `crypt` por cima é o mesmo:

| Provedor | Variáveis (`RCLONE_CONFIG_<NOME>_…`) |
|---|---|
| Cloudflare R2 | `TYPE=s3`, `PROVIDER=Cloudflare`, `ACCESS_KEY_ID`, `SECRET_ACCESS_KEY`, `ENDPOINT`, `NO_CHECK_BUCKET=true` |
| Backblaze B2 | `TYPE=b2`, `ACCOUNT` (keyID), `KEY` (applicationKey) |
| Google Drive | `TYPE=drive`, `SCOPE=drive.file`, `TOKEN` (gerado num computador com navegador: `rclone authorize "drive"`, cole o JSON entre aspas simples) |

Trocar de provedor: configure o novo, rode `finai-backup now` e confira com `finai-backup list`.
Os backups no antigo continuam lá até você apagar.

## Restaurar

⚠️ A restauração **substitui** os dados atuais pelos do dump.

**Na mesma VPS** (ex.: um erro apagou dados):
```bash
docker compose stop app
docker compose exec backup finai-backup list                          # escolha o dump
docker compose exec backup finai-backup fetch finai-AAAA-MM-DD.dump   # se só estiver no externo
docker compose exec backup finai-backup restore finai-AAAA-MM-DD.dump --yes
docker compose start app
```
Confira no bot: `/saldo`, `/extrato` e `/status`.

**Numa VPS nova** (a antiga se perdeu):
1. Prepare a VPS (deploy §2) e crie `~/finai` com o `docker-compose.prod.yml` da mesma versão.
2. Recrie o `.env` a partir da cópia guardada (ou do `.env.example` + as senhas guardadas). As
   variáveis do backup e a **mesma senha do backup** são obrigatórias; o `POSTGRES_PASSWORD`
   pode ser novo.
3. Restaure antes de subir o app:
   ```bash
   docker compose up -d db backup
   docker compose exec backup finai-backup list       # os externos aparecem aqui
   docker compose exec backup finai-backup fetch finai-AAAA-MM-DD.dump
   docker compose exec backup finai-backup restore finai-AAAA-MM-DD.dump --yes
   docker compose up -d
   ```
4. No bot: `/status`, `/saldo`. O token do bot é o mesmo; a VPS antiga, se voltar, precisa ficar
   parada (dois apps com o mesmo token brigam pelo `getUpdates`).

## O que cada aviso quer dizer

| Aviso | O que é | O que fazer |
|---|---|---|
| ⚠️ **Backup** · "nenhum backup registrado ainda" | O container `backup` nunca rodou ou não grava em `~/finai/backups` | `docker compose ps backup`; `docker compose logs backup`; `docker compose exec backup finai-backup now` |
| ⚠️ **Backup** · "o último backup que deu certo foi em …" | O dump falhou (ou o container parou) há mais de `BACKUP_MAX_AGE` | Veja o erro em `<code>` e `docker compose logs backup`. Comum: banco fora, disco cheio (`df -h`) |
| ⚠️ **Backup** · "a cópia externa … falhou (o backup local está ok)" | O dump deu certo, a cópia não | Comum: chave do provedor errada ou revogada (`403`), bucket errado, sem rede. Corrija o `.env`, `docker compose up -d backup` e `finai-backup now` |
| ⚠️ **Backup** · "o ensaio de restauração … falhou" / "o último ensaio … foi em …" | O dump pode não estar restaurável, ou o ensaio não rodou | `docker compose exec backup finai-backup test-restore` e veja o erro. Se repetir, abra uma issue com o log (sem dados) |
| 🚨 **Erro:** … (`job …`) | Um job do agendador falhou (resumo, recorrências, verificação do backup) | `docker compose logs --tail 100 app \| grep -i erro`. Ele tenta de novo no próximo período (as recorrências, no minuto seguinte) |
| 🚨 **Erro:** handler falhou (`route /comando`) | Um comando deu erro inesperado; você também viu "Algo deu errado" | Veja o log da hora; tente de novo. Se repetir, abra uma issue com o erro (sem valores) |
| 🚨 **Erro:** falha ao registrar update / chamada à IA | O banco falhou no meio de uma operação | `docker compose ps db`, `docker compose logs db`, `df -h` |
| 🚨 "É o último aviso das próximas horas" | 20 avisos em 24h: os seguintes só no log | Algo está muito errado: `/status` e `docker compose logs app` |
| E-mail do healthchecks.io: check **down** | O app parou de bater (VPS fora, app travado, banco ou Telegram fora) | `ssh` na VPS; `docker compose ps`; `docker compose logs --tail 50 app`; `docker compose up -d` |
| "Calma, recebi muitas mensagens…" | Mais de `RATE_LIMIT_MESSAGES` por minuto | Espere um minuto e reenvie o que faltou (as ignoradas não são processadas) |
| "Muitas mensagens para a IA neste minuto" | Mais de `RATE_LIMIT_AI` chamadas por minuto | Espere um minuto; os comandos continuam funcionando |
| "O teto mensal da IA foi atingido" | `AI_MONTHLY_BUDGET_USD` gasto no mês | Espere o mês virar ou aumente o teto no `.env` (`/uso` mostra o consumo) |

`/healthz` com `"scheduler":"fail"` (ou o container `unhealthy`): o agendador travou. Veja o log
e rode `docker compose restart app`.

## Manutenção

- **Disco:** `df -h` e `du -sh ~/finai/backups`. Os dumps locais ficam 30 dias
  (`BACKUP_KEEP_DAYS`); o banco cresce sobretudo com as fotos dos comprovantes (`/status` mostra o
  tamanho). Logs do Docker já são limitados (5 × 10 MB por serviço).
- **Dependabot:** toda segunda pode abrir PRs. Com o CI verde, os de versão menor podem entrar;
  os de versão maior de biblioteca pedem uma ADR (CLAUDE.md, regra 2). Depois do merge, é uma
  versão nova como as outras.
- **Sistema da VPS:** `sudo apt update && sudo apt upgrade -y` de vez em quando; reinicie se o
  kernel mudar (os contêineres voltam sozinhos: `restart: unless-stopped`).
- **PostgreSQL de versão maior** (ex.: 17 → 18): não é automático (o Dependabot ignora). A pasta
  de dados não abre na versão nova: faça `finai-backup now`, pare tudo, troque a imagem do `db`
  (e a base do `deploy/backup/Dockerfile`) numa versão nova do finAi, suba o `db` com um volume
  novo e restaure o dump. Planeje como uma fase, com ADR.
- **Segredos:** como trocar cada um em [SECURITY.md](SECURITY.md).
