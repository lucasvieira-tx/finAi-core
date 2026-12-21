# 0016 — Backup automático, observabilidade pelo próprio bot e limites de uso

- **Status:** Aceita
- **Data:** 2026-12-21
- **Aprovado por:** João Lucas, em 2026-12-21

## Contexto
A Fase 8 fecha a v1.0.0. Hoje:
- o backup é manual (`deploy/README.md` §7) e fica na própria VPS: se o disco ou a VPS se
  perderem, os dados se perdem junto (PRD RNF-04 e o risco "Perda de dados na VPS");
- um erro em produção só aparece no `docker compose logs`, que ninguém olha todo dia; se o
  processo ou a VPS caírem, o bot simplesmente para de responder e ninguém fica sabendo;
- não existe limite de ritmo: um loop (um cliente do Telegram reenviando, um script do dono, um
  bug) pode gastar o teto mensal da IA em minutos;
- nunca houve uma revisão de segurança de ponta a ponta nem um guia de operação único.

O sistema tem um usuário, roda numa VPS pequena (o app tem `mem_limit: 256m`), a imagem do app é
distroless (sem shell, sem `pg_dump`) e não há nenhuma stack de monitoramento. As soluções
precisam caber nisso.

## Decisão

**1. Backup: um container próprio, `finai-backup`, ao lado do banco.**
- **Imagem:** `ghcr.io/lucasvieira-tx/finai-backup`, feita de `postgres:17-alpine` + `rclone`
  (pacote do Alpine) + um script `backup.sh`. Publicada pelo mesmo Release, com a mesma tag do
  app. Fica em `deploy/backup/`.
- **Rotina diária** às `BACKUP_AT` (padrão 03:30, no fuso do `.env`):
  1. `pg_dump -Fc` para `/backups/finai-AAAA-MM-DD.dump` (formato custom: comprimido e restaurável
     por tabela);
  2. confere o arquivo com `pg_restore --list` (um dump truncado falha aqui);
  3. apaga os locais com mais de `BACKUP_KEEP_DAYS` (30) dias;
  4. **cópia externa** com `rclone copy` para um remote **criptografado** (`crypt` do rclone, senha
     só no `.env`): o provedor nunca vê os dados. No remote ficam 30 diários e 12 mensais (o do dia
     1);
  5. grava `/backups/status.json` com data, tamanho, se a cópia externa deu certo e o erro, se
     houve.
- **Ensaio de restauração mensal** (dia 2): restaura o último dump num banco temporário
  `finai_restore_test`, confere que as tabelas principais têm linhas e apaga o banco. O resultado
  vai para o `status.json`. Um backup que nunca foi restaurado não é backup.
- **Destino externo:** qualquer remote do rclone. O guia cobre o **Cloudflare R2** (recomendado:
  compatível com S3, 10 GB grátis, sem custo de saída), o Backblaze B2 e o Google Drive. A
  escolha do provedor é do dono e não muda o código.
- **Restauração:** `deploy/backup/restore.sh` (pelo container: do arquivo local ou baixando do
  remote) e um passo a passo no guia de operação.
- **O app acompanha:** monta `/backups` só leitura, lê o `status.json` e avisa o dono pelo
  Telegram se o último backup bem-sucedido tiver mais de `BACKUP_MAX_AGE` (26h), se a cópia
  externa falhou ou se o ensaio falhou (job `backup_check`, uma vez por dia às 07:00).

**2. Observabilidade pelo próprio bot, sem Prometheus.**
- **`/status`:** versão e tempo no ar; banco (ok, tamanho); último backup (data, tamanho, cópia
  externa, último ensaio); última execução de cada job (`job_runs`); IA no mês (custo e teto);
  quantos erros nas últimas 24h.
- **Alerta de erro:** um `slog.Handler` em volta do atual conta os registros de nível ERROR e
  manda ao dono "🚨 Erro: <mensagem do log> (<componente>)". Só a mensagem fixa do log e o nome do
  componente vão para o Telegram, **nunca os atributos** (podem ter dados). No máximo 1 aviso por
  mensagem por hora e 20 por dia; o resto só conta. `ERROR_ALERTS_ENABLED` (padrão `true`).
- **Batimento externo (opcional):** com `HEARTBEAT_URL` (ex.: healthchecks.io), o app faz um GET a
  cada 5 minutos enquanto o banco e o Telegram respondem. Se o app ou a VPS caírem, é o serviço
  externo que avisa o dono (por e-mail ou app), porque o bot parado não consegue avisar. Vazio =
  desligado.
- **`/healthz`** passa a dizer se o agendador está rodando (última volta há menos de 3 minutos).

**3. Limites de uso, em memória.**
- **Mensagens:** até `RATE_LIMIT_MESSAGES` (30) updates do dono por minuto. Passou, o bot responde
  uma vez "Calma, recebi muitas mensagens…" e ignora o resto daquele minuto.
- **IA:** até `RATE_LIMIT_AI` (20) chamadas por minuto, somando texto, voz, foto e insights. Passou,
  a chamada falha com `ai.ErrRateLimited`, tratada como "IA indisponível" (os comandos continuam).
  O teto mensal em US$ continua valendo.
- **Implementação:** uma janela deslizante simples, sem biblioteca nova. Os jobs do agendador não
  contam no limite de mensagens.

**4. Revisão de segurança e endurecimento.**
- **CI:** `govulncheck` em todo PR (falha com vulnerabilidade alcançável) e Dependabot semanal para
  módulos Go, GitHub Actions e imagens Docker.
- **Compose:** `read_only: true` no app, `no-new-privileges` e `cap_drop: [ALL]` em todos os
  serviços (o banco recebe de volta só o que precisa), `tmpfs` onde precisar escrever.
- **`docs/SECURITY.md`:** modelo de ameaça (um usuário, VPS, IA externa), o que foi revisado e
  como (autorização, SQL, HTML, botões, arquivos, logs, segredos, injeção de prompt, dependências),
  o que foi corrigido, e como trocar cada segredo.

**5. Configuração nova** (todas opcionais):
- **app:** `BACKUP_STATUS_FILE` (`/backups/status.json`), `BACKUP_MAX_AGE` (`26h`),
  `ERROR_ALERTS_ENABLED` (`true`), `HEARTBEAT_URL` (vazio), `RATE_LIMIT_MESSAGES` (`30`),
  `RATE_LIMIT_AI` (`20`);
- **backup:** `BACKUP_AT` (`03:30`), `BACKUP_KEEP_DAYS` (`30`), `BACKUP_REMOTE` (vazio = só local)
  e as variáveis `RCLONE_CONFIG_*` do provedor e da criptografia (segredos, só no `.env`).

Nenhuma tabela nova. A Fase 8 termina na **v1.0.0**.

## Alternativas consideradas
- **`pg_dump` dentro do app:** exigiria trocar a imagem distroless por uma com o cliente do
  PostgreSQL e shell. Aumenta a superfície e o tamanho do app. Rejeitado.
- **Dump em Go puro (COPY tabela por tabela):** reinventa o `pg_dump`, sem a garantia de
  restauração dele. Rejeitado.
- **Duas imagens prontas (`postgres` + `rclone/rclone`) com volume compartilhado:** evita uma imagem
  nova, mas divide a rotina em dois agendamentos que precisam combinar horário, e o `status.json`
  fica sem dono. Rejeitado por ser mais frágil.
- **Mandar o dump para o próprio chat do Telegram:** sem conta nova, mas o limite de 50 MB por
  arquivo do bot acaba com os comprovantes guardados no banco (ADR 0012), e o histórico do chat
  vira o cofre. Rejeitado como destino principal.
- **Backup do volume inteiro (snapshot da VPS):** depende do provedor da VPS, não é portátil e
  restaura tudo ou nada. Pode complementar, não substituir.
- **Prometheus + Grafana (ou um SaaS de logs):** completo, mas é uma stack para operar e pagar para
  um usuário. O que o dono precisa saber cabe no `/status` e nos alertas. Rejeitado; dá para
  adicionar um `/metrics` depois sem mudar o resto.
- **`golang.org/x/time/rate`:** biblioteca boa, mas o limite aqui é uma janela por minuto para um
  usuário; 30 linhas próprias resolvem sem dependência nova.

## Consequências
- Os dados passam a existir fora da VPS, criptografados, e o dono fica sabendo se o backup parar.
- Uma segunda imagem para publicar e atualizar junto com o app (mesma tag, mesmo Release).
- O dono precisa criar uma conta no provedor do backup externo e pôr as chaves no `.env` (o guia
  explica). Sem isso, o backup fica só local, e o `/status` mostra o aviso.
- Erros chegam no Telegram sem dados financeiros; um problema que gera muitos erros vira poucos
  avisos.
- A queda total (VPS fora) só é avisada com o `HEARTBEAT_URL` configurado.
- Os limites protegem o custo da IA, mas também podem barrar um uso legítimo muito rápido; os
  valores ficam no `.env`.
