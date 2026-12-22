# Segurança

Revisão da Fase 8 (ADR 0016 §4), feita em 2026-12-21 sobre a versão que vira a 1.0.0. Atualize
este arquivo quando uma mudança alterar alguma das garantias abaixo.

## Modelo de ameaça

- **Um usuário só** (o dono) fala com o bot, pelo chat privado do Telegram. Qualquer outra conta
  pode achar o bot e mandar mensagens.
- **Uma VPS** com Docker roda o app, o PostgreSQL e o backup. Quem tem acesso root à VPS tem acesso
  a tudo: proteger o SSH e o firewall é a primeira linha (veja `deploy/README.md` §2).
- **Serviços externos:** Telegram (mensagens e arquivos), OpenAI (texto, áudio e imagens enviados
  para interpretar), o provedor do backup (só vê arquivos criptografados) e, opcional, o serviço do
  batimento (só vê que o app está vivo).
- **O que proteger:** os lançamentos e comprovantes do dono, e os segredos (token do bot, chave da
  OpenAI, senha do banco, chaves e senhas do backup).
- **Fora do escopo:** um atacante com root na VPS ou com acesso à conta do Telegram do dono.

## O que foi revisado

| Área | Como está | Onde |
|---|---|---|
| **Quem é atendido** | Só `TELEGRAM_ALLOWED_USER_ID`, em mensagens e botões. Outros são ignorados sem resposta. **Corrigido nesta revisão:** o bot também ignora o dono quando ele escreve num grupo em que o bot está (as respostas seriam vistas por todos) | `Dispatcher.Dispatch`, `Request.Group` |
| **SQL** | Só queries do sqlc com parâmetros. A IA nunca gera SQL; a busca por texto vai como parâmetro `LIKE` com `%`, `_` e `\` escapados. O único SQL montado em string é o do helper de testes (nome gerado) | `queries/*.sql`, `pgtest` |
| **HTML nas mensagens** | Tudo o que vem do usuário ou do banco passa por `html.EscapeString`; botões e avisos de botão são texto puro. **Corrigido:** aviso de botão com mais de 200 caracteres (o Telegram recusava a resposta) | handlers do bot, `toastText` |
| **Botões** | `CallbackData` é só do bot, mas é tratado como entrada: IDs são buscados de novo, só lançamentos do estado certo (pendente/confirmado) são alterados, e botões velhos dizem "não está mais disponível" | `telegram/*.go` |
| **Arquivos** | Tamanho máximo antes de baixar (`c.Download(ctx, max)`), tipo conferido, link de download (contém o token) nunca logado, bytes de comprovantes excluídos apagados depois de 30 dias | ADRs 0011 e 0012 |
| **Logs** | JSON com mascaramento por nome de campo (`token`, `password`, `api_key`…). Nunca vão para o log: texto das mensagens, descrições, valores, prompt e resposta da IA, áudio, imagem, transcrição, URL de download, `HEARTBEAT_URL`, erros brutos da biblioteca do Telegram. O aviso de erro no Telegram leva só a mensagem fixa e o componente | `internal/logger` |
| **IA (injeção de prompt)** | A IA só **sugere**: a saída passa por JSON Schema estrito e validação de cada campo; nada é confirmado sem o botão do dono. Nas perguntas, a IA só monta o filtro; os números são do código. Nos insights, só agregados (sem descrições nem contas). Teto mensal em US$ e `RATE_LIMIT_AI` por minuto | `internal/ai`, `app/freetext.go`, ADR 0013 |
| **Extratos em PDF** (1.1.0) | O PDF é lido no bot (Go puro, sem programa externo), com tamanho, páginas e linhas limitados antes de ler, e uma leitura que trava não derruba o bot (`recover`). O arquivo não é guardado: só o rascunho em memória, por até 1 h. Antes da IA vão **só as linhas com data ou valor**, mascaradas (CPF, CNPJ, cartão, agência e conta, e-mail, telefone, chave Pix, nomes em Pix/TED, seu nome, números longos), e só depois do 🤖. O 👁️ mostra o texto exato. A saída da IA é conferida contra a linha original (o valor tem que estar escrito nela), e nada entra no saldo sem o ✅. O texto do extrato nunca vai para o log | `internal/statement`, `app/imports.go`, ADR 0017 |
| **Painel** (1.2.0) | Desligado por padrão. Responde só a `Host` `127.0.0.1`/`localhost`/`::1` (protege contra *DNS rebinding*); na VPS, a porta é publicada só em `127.0.0.1` e o acesso é por túnel SSH. Token de 256 bits (aleatório a cada início ou `DASHBOARD_TOKEN` com 32+ caracteres) que vira cookie `HttpOnly`, `SameSite=Strict`, `Path=/painel`, 12 h, e sai da URL com um 303. Sem token, 404. Só `GET`; o único `POST` (comentários da IA) exige o cookie, `Sec-Fetch-Site: same-origin`, `Origin` local e token anti-CSRF. CSP sem nada externo, sem `unsafe-inline` (gráficos em SVG gerados no Go), `X-Frame-Options DENY`, `no-store`, `no-referrer`. O link vai só no chat do dono e nunca no log. O arquivo do `/painel arquivo` não tem token nem links; o resumido não tem descrições nem contas | `internal/dashboard`, ADR 0018 |
| **Abuso e loops** | `RATE_LIMIT_MESSAGES` por minuto; a whitelist vem antes, então estranhos não gastam nada | ADR 0016 §3 |
| **Segredos** | Só no `.env` da VPS (`chmod 600`), nunca no repositório (`.gitignore`) nem no chat. A config valida sem repetir valores nas mensagens de erro | `internal/config` |
| **Contêineres** | App distroless, usuário não root, `read_only`, sem capacidades, `no-new-privileges`. Banco só com as capacidades que o entrypoint usa e sem porta exposta. Backup `read_only`, só com `DAC_OVERRIDE` (gravar na pasta do usuário da VPS) e `no-new-privileges`. `/healthz` só em `127.0.0.1` | `deploy/docker-compose.prod.yml` |
| **Backup** | Cópia externa com rclone `crypt` (conteúdo e nomes criptografados). **Corrigido:** os dumps na VPS eram legíveis por qualquer usuário (`644`); agora são `600`, e só os `status.json`/`restore.json` ficam legíveis para o app | `deploy/backup/finai-backup` |
| **Dependências** | `govulncheck` em todo PR (falha com vulnerabilidade alcançável, inclusive do Go). **Corrigido:** `golang.org/x/image` v0.30.0 → v0.49.0 (GO-2026-4962, GO-2026-4815). Dependabot semanal para Go, Actions e imagens; PostgreSQL de versão maior fica de fora (exige migração planejada) | `.github/workflows/ci.yml`, `.github/dependabot.yml` |

## Como trocar cada segredo

Depois de trocar no `.env` da VPS, rode `docker compose up -d` (recria só o que mudou).

| Segredo | Como trocar |
|---|---|
| `TELEGRAM_BOT_TOKEN` | No @BotFather: `/revoke` no bot, copie o token novo para o `.env` |
| `OPENAI_API_KEY` | No painel da OpenAI, crie uma chave nova, troque no `.env` e apague a antiga |
| `POSTGRES_PASSWORD` | `docker compose exec db psql -U finai -c "ALTER USER finai PASSWORD 'nova'"`, depois troque no `.env` (a variável só vale na criação do banco) |
| Chaves do provedor do backup (`RCLONE_CONFIG_R2_ACCESS_KEY_ID`/`_SECRET_ACCESS_KEY`) | Crie um token novo no painel (R2: *Manage API Tokens*), troque no `.env`, apague o antigo e rode `docker compose exec backup finai-backup now` para conferir |
| Senhas do `crypt` (`RCLONE_CONFIG_FINAI_PASSWORD`/`_PASSWORD2`) | **Não troque à toa:** os backups antigos só abrem com a senha antiga. Se precisar, use um remote novo (outra pasta), guarde as duas senhas até os backups antigos expirarem |
| `HEARTBEAT_URL` | No healthchecks.io, *Settings → Regenerate ping URL* (ou um check novo) e troque no `.env` |

Se um segredo vazou, troque primeiro e investigue depois (logs: `docker compose logs app`).

## Como reportar um problema

O projeto é pessoal. Problemas de segurança vão direto para o dono (issue privada ou mensagem),
nunca com segredos ou dados reais no texto.
