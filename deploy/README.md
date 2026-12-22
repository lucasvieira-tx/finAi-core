# Deploy na VPS

Guia para rodar o finAi em produção numa VPS com Docker (ADRs 0006 e 0007).
O bot usa **long polling**: a VPS não precisa de domínio, HTTPS nem portas abertas.

```
VPS
└── ~/finai/
    ├── docker-compose.prod.yml   (deste repositório)
    └── .env                      (seus segredos, chmod 600)
         │
         ├── app     ← ghcr.io/lucasvieira-tx/finai-core:<versão>    → api.telegram.org (saída)
         ├── db      ← postgres:17-alpine, volume "pgdata"
         └── backup  ← ghcr.io/lucasvieira-tx/finai-backup:<versão>  → ~/finai/backups + cópia externa
```

## 1. Requisitos

- VPS com **Ubuntu 22.04/24.04 ou Debian 12**, **≥ 1 GB de RAM**, x86_64 ou ARM64
- Acesso SSH com um usuário com `sudo`

## 2. Preparar a VPS (uma vez)

```bash
sudo apt update && sudo apt upgrade -y
curl -fsSL https://get.docker.com | sudo sh        # instalador oficial do Docker
sudo usermod -aG docker $USER                      # rode docker sem sudo (saia e entre no SSH)
sudo ufw allow OpenSSH && sudo ufw --force enable  # firewall: só SSH entra
```

> Nada mais precisa ser liberado no firewall: o app só *sai* para o Telegram, e o `/healthz`
> escuta apenas em `127.0.0.1`.

## 3. Criar o bot (uma vez)

1. No Telegram, abra o **@BotFather** → `/newbot` → escolha nome e usuário.
2. Ele devolve um **token** (`123456:ABC...`). Guarde: ele vai **só** no `.env` da VPS.
3. Recomendado: crie um **segundo bot** só para desenvolvimento local. Dois processos usando o
   mesmo token entram em conflito (limitação do long polling).

## 4. Publicar a imagem (a cada versão)

A imagem é publicada pelo GitHub Actions quando uma tag `vX.Y.Z` é criada (workflow
`Release`). A tag precisa bater com o arquivo `VERSION`, senão o workflow falha de propósito.

**Na primeira publicação**, deixe o pacote público (o repositório já é público, e assim a VPS
não precisa de token):
GitHub → seu perfil → **Packages** → `finai-core` → **Package settings** → **Change
visibility** → **Public**.

<details>
<summary>Prefere manter a imagem privada?</summary>

Crie um token *classic* em GitHub → Settings → Developer settings → Personal access tokens,
com **apenas** o escopo `read:packages`, e na VPS:

```bash
docker login ghcr.io -u lucasvieira-tx   # cole o token como senha
```
</details>

## 5. Configurar e subir

```bash
mkdir -p ~/finai && cd ~/finai
V=v1.2.0   # a versão que você vai rodar
curl -fsSLO https://raw.githubusercontent.com/lucasvieira-tx/finAi-core/$V/deploy/docker-compose.prod.yml
curl -fsSL  https://raw.githubusercontent.com/lucasvieira-tx/finAi-core/$V/deploy/.env.example -o .env
chmod 600 .env
openssl rand -base64 32 | tr -d '/+=' | cut -c1-32   # use como POSTGRES_PASSWORD
nano .env   # preencha TELEGRAM_BOT_TOKEN e POSTGRES_PASSWORD; confira FINAI_VERSION
            # IA (opcional): OPENAI_API_KEY, OPENAI_MODEL e os dois preços (seção "IA" abaixo)
```

**Descobrindo o seu `TELEGRAM_ALLOWED_USER_ID`:** coloque `1` por enquanto, suba o app, mande
`/start` para o bot e procure o seu ID no log:

```bash
docker compose -f docker-compose.prod.yml up -d
docker compose -f docker-compose.prod.yml logs app | grep "não autorizado"
#   ... "msg":"update de usuário não autorizado ignorado","user_id":123456789
nano .env   # troque o 1 pelo seu user_id
docker compose -f docker-compose.prod.yml up -d   # recria o app com o valor novo
```

**Conferindo:**

```bash
docker compose -f docker-compose.prod.yml ps                 # app e db "healthy"
curl -s 127.0.0.1:8080/healthz                               # {"status":"ok",...,"checks":{"database":"ok","scheduler":"ok"}}
docker compose -f docker-compose.prod.yml logs -f app        # Ctrl+C para sair
```

No Telegram, mande `/start` e depois `/gasto 1 teste` e `/desfazer`.

> Dica: para não repetir `-f docker-compose.prod.yml`, rode `export COMPOSE_FILE=docker-compose.prod.yml`
> (ou coloque no `~/.bashrc`). Os comandos abaixo assumem isso.

## 6. Atualizar para uma nova versão

```bash
cd ~/finai
sed -i 's/^FINAI_VERSION=.*/FINAI_VERSION=1.2.0/' .env
curl -fsSLO https://raw.githubusercontent.com/lucasvieira-tx/finAi-core/v1.2.0/deploy/docker-compose.prod.yml
docker compose pull && docker compose up -d   # baixa o app e o backup
docker compose logs --tail 50 app   # as migrations novas rodam sozinhas na subida
```

Ao atualizar, compare o seu `.env` com o `.env.example` da versão nova: variáveis novas
aparecem lá (ex.: as da IA na 0.4.0). **Da 0.8.x para a 1.0.0**, **da 1.0.0 para a 1.1.0**, **da 1.1.0 para a 1.2.0** e o passo a passo completo
(backup antes, conferir variáveis): [guia de operação](../docs/OPERATIONS.md#atualizar).

**Rollback:** volte o `FINAI_VERSION` anterior e rode `docker compose up -d`.
⚠️ Se a versão nova tinha migrations, a versão antiga pode não entender o schema novo. Veja o
`CHANGELOG.md`: as versões que trazem migration avisam isso. Na dúvida, faça backup antes de
atualizar (abaixo).

### IA (a partir da 0.4.0)
1. Em platform.openai.com crie um **projeto** só para o finAi, defina um **limite de gasto** nele
   e gere uma API key.
2. Escolha um modelo pequeno e barato com suporte a *structured outputs* e copie os preços dele
   (US$ por 1M tokens de entrada e de saída) da página de preços.
3. No `.env`: `OPENAI_API_KEY`, `OPENAI_MODEL`, `OPENAI_PRICE_INPUT_PER_1M`,
   `OPENAI_PRICE_OUTPUT_PER_1M` e, se quiser, `AI_MONTHLY_BUDGET_USD` (padrão 5). Depois
   `docker compose up -d`.
4. No log da subida aparece `IA ligada`. No Telegram, mande "gastei 10 no café" e depois `/uso`.

Sem a chave o bot funciona normalmente com os comandos e avisa que a IA está desligada.

**Áudio (a partir da 0.6.0, opcional):** escolha um modelo de transcrição no painel da OpenAI e
copie o preço dele por minuto. No `.env`, preencha `OPENAI_TRANSCRIBE_MODEL` e
`OPENAI_PRICE_TRANSCRIBE_PER_MIN` e rode `docker compose up -d`. O log da subida mostra
`audio=true`. No Telegram, grave "gastei dez no café".

**Foto de comprovante (a partir da 0.6.0):** já vem ligada e usa o `OPENAI_MODEL`, que precisa
aceitar imagem (confira na página do modelo). Para usar outro modelo nas fotos, preencha
`OPENAI_VISION_MODEL` com os dois preços dele (`OPENAI_VISION_PRICE_INPUT_PER_1M` e
`OPENAI_VISION_PRICE_OUTPUT_PER_1M`). Para desligar, `AI_VISION_ENABLED=false`. O log da subida
mostra `photo=true`. No Telegram, mande a foto de um cupom e depois `/uso`.
As fotos ficam no PostgreSQL (tabela `attachments`) e entram no backup do banco; os bytes das
fotos de lançamentos excluídos somem depois de 30 dias.

## 7. Backup (automático, 1.0.0)

O serviço `backup` (ADR 0016) faz, todo dia às `BACKUP_AT` (03:30):
1. o dump do banco em `~/finai/backups/finai-AAAA-MM-DD.dump` (inclui os comprovantes), conferido
   com `pg_restore --list`;
2. a limpeza dos dumps com mais de `BACKUP_KEEP_DAYS` (30) dias;
3. a **cópia externa criptografada** com o rclone, se `BACKUP_REMOTE` estiver preenchido: 30
   diários e 12 mensais. O provedor só vê arquivos cifrados, até os nomes;
4. uma vez por mês (dia 2), o **ensaio de restauração**: restaura o último dump num banco
   temporário, confere e apaga.

O app lê `~/finai/backups/status.json` e `restore.json` e, às 07:00, avisa no Telegram se o backup
atrasou (mais de `BACKUP_MAX_AGE`), se a cópia externa ou o ensaio falharam. Sem problema, não manda
nada.

> Os dumps ficam com permissão `600` (dono root): só o container e o `sudo` leem. Para copiar um
> para fora da VPS: `sudo cp ~/finai/backups/finai-AAAA-MM-DD.dump /tmp/ && sudo chown $USER /tmp/finai-*.dump`.

### Configurar a cópia externa (Cloudflare R2, recomendado)

1. No painel da Cloudflare: **R2 → Create bucket** (ex.: `finai-backup`). O plano grátis cobre 10 GB.
2. **R2 → Manage API tokens → Create API token**, permissão **Object Read & Write** só nesse bucket.
   Anote o *Access Key ID*, o *Secret Access Key* e o endpoint
   `https://<account id>.r2.cloudflarestorage.com`.
3. Escolha uma **senha do backup** forte e guarde num gerenciador de senhas, fora da VPS. **Sem
   ela, os backups externos não podem ser abertos** (nem por você). Gere a versão para o `.env`:
   ```bash
   docker compose run --rm --entrypoint rclone backup obscure 'SUA SENHA DO BACKUP'
   docker compose run --rm --entrypoint rclone backup obscure 'OUTRA SENHA (SALT)'
   ```
   (O `obscure` só esconde a senha no `.env`; não é criptografia. Por isso o `.env` fica com
   `chmod 600`.)
4. No `.env`, descomente e preencha o bloco de exemplo do R2 (`RCLONE_CONFIG_R2_*`,
   `RCLONE_CONFIG_FINAI_*`) e `BACKUP_REMOTE=finai:backups`. Depois:
   ```bash
   docker compose up -d backup
   docker compose exec backup finai-backup now    # faz um backup agora e manda a cópia
   docker compose exec backup finai-backup list   # mostra os locais e os externos
   ```

Outros provedores: qualquer remote do rclone serve; só mudam as variáveis
`RCLONE_CONFIG_<NOME>_*` (veja `rclone.org/docs`). **Backblaze B2:** `TYPE=b2`, `ACCOUNT`, `KEY`.
**Google Drive:** `TYPE=drive`, `SCOPE=drive.file` e o `TOKEN` gerado com `rclone authorize "drive"`
num computador com navegador. Em todos, o remote `crypt` por cima continua igual.

### Comandos

```bash
docker compose exec backup finai-backup now            # backup agora
docker compose exec backup finai-backup list           # backups locais e externos
docker compose exec backup finai-backup test-restore   # ensaio de restauração agora
docker compose logs --tail 50 backup                   # o que a rotina fez
```

### Restaurar (⚠️ substitui os dados atuais)

```bash
docker compose stop app
docker compose exec backup finai-backup list                       # escolha o arquivo
docker compose exec backup finai-backup fetch finai-AAAA-MM-DD.dump # só se não estiver na VPS
docker compose exec backup finai-backup restore finai-AAAA-MM-DD.dump --yes
docker compose start app
```

**Numa VPS nova** (a antiga se perdeu): prepare como nas §2 e §5, com o mesmo `.env` (as
variáveis do backup e a mesma senha do backup), e:
```bash
docker compose up -d db backup                     # sem o app
docker compose exec backup finai-backup list       # os externos aparecem aqui
docker compose exec backup finai-backup fetch finai-AAAA-MM-DD.dump
docker compose exec backup finai-backup restore finai-AAAA-MM-DD.dump --yes
docker compose up -d                               # sobe o app com os dados restaurados
```

## 8. Saber quando algo quebra (1.0.0)

- **`/status` no bot:** versão e tempo no ar, banco (e tamanho), último backup, última execução de
  cada job, IA no mês e quantos erros houve nas últimas 24h.
- **Aviso de erro:** quando o app registra um erro, o bot manda "🚨 Erro: …" com só a mensagem e o
  componente (ex.: `job recurrences`); os detalhes ficam em `docker compose logs app`. Cada erro
  avisa no máximo 1 vez por hora, e no máximo 20 avisos por dia. `ERROR_ALERTS_ENABLED=false`
  desliga.
- **Bot fora do ar:** o bot parado não consegue avisar. Para isso existe o **batimento externo**
  (opcional, grátis no [healthchecks.io](https://healthchecks.io)):
  1. Crie uma conta e um check com **Period 5 minutes** e **Grace 10 minutes**; em
     *Integrations*, deixe o e-mail (ou o app do celular).
  2. Copie a URL de ping (`https://hc-ping.com/<código>`) para `HEARTBEAT_URL` no `.env` e rode
     `docker compose up -d`. Trate a URL como segredo.
  3. O app faz um GET a cada 5 minutos enquanto o banco, o agendador e o Telegram respondem. Se a
     VPS cair, o app travar ou o banco sair do ar, os pings param e o serviço avisa você.
- **`/healthz`** (o `HEALTHCHECK` do Docker) diz `"database"` e `"scheduler"`; o agendador falha
  se ficar mais de 3 minutos sem dar uma volta. Veja com `docker compose ps` (coluna `STATUS`).

## 9. Comandos úteis

| Para… | Comando |
|---|---|
| Ver logs | `docker compose logs -f app` |
| Reiniciar o app | `docker compose restart app` |
| Parar tudo (mantém os dados) | `docker compose down` |
| Estado das migrations | `docker compose exec app /finai migrate status` |
| Versão rodando | `docker compose exec app /finai version` |

> **Nunca** rode `docker compose down -v`: o `-v` apaga o volume do banco.

## 10. Problemas comuns

| Sintoma | Causa e solução |
|---|---|
| Log: `Conflict: terminated by other getUpdates request` | Há outro processo usando o mesmo token (ex.: `make run` no seu computador). Pare o outro ou use um bot de desenvolvimento |
| Log: `não foi possível conectar o bot (token inválido…)` | `TELEGRAM_BOT_TOKEN` errado no `.env`, ou a VPS sem acesso a `api.telegram.org` |
| O bot não responde e o log mostra "não autorizado" | `TELEGRAM_ALLOWED_USER_ID` errado (passo 5) |
| `pull access denied` / `denied` no `docker compose pull` | Pacote ainda privado: deixe público (passo 4) ou faça `docker login ghcr.io` |
| `/healthz` com `"database":"fail"` | Banco fora do ar: `docker compose logs db` |
| `/healthz` com `"scheduler":"fail"` | O agendador travou num job longo ou parou: `docker compose logs app` e `docker compose restart app` |
| Log: `HEARTBEAT_URL inválida` | Use a URL completa, com `https://` |
| `required variable ... is missing a value` | Faltou uma variável no `.env` |
| Log: `OPENAI_MODEL é obrigatório…` / `OPENAI_PRICE_…` | Com `OPENAI_API_KEY` preenchida, modelo e preços são obrigatórios (seção IA) |
| Bot: "Não consegui falar com a IA agora" sempre | Chave inválida, modelo inexistente ou VPS sem acesso a `api.openai.com`. Veja `docker compose logs app` (o log mostra o tipo de erro, ex. `http_401`) |

## Plano B: compilar na própria VPS

Sem usar o GHCR (mais lento; a VPS precisa de ~1 GB de RAM livre para compilar):

```bash
git clone https://github.com/lucasvieira-tx/finAi-core.git && cd finAi-core
git checkout v0.3.0
docker build --build-arg VERSION=0.3.0 -t ghcr.io/lucasvieira-tx/finai-core:0.3.0 .
cd deploy && cp .env.example .env && chmod 600 .env   # preencha
docker compose -f docker-compose.prod.yml up -d
```
