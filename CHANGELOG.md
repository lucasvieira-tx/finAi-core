# Changelog

Todas as mudanças relevantes deste projeto são registradas aqui.
Formato: [Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/) · Versionamento: [SemVer](https://semver.org/lang/pt-BR/).
Explicações detalhadas de cada mudança: `docs/changes/`.

## [Não lançado]

## [1.2.0] - 2026-12-22 — Fase 10: painel financeiro local
**Sem migration.** Variáveis novas: `DASHBOARD_ENABLED` (padrão `false`), `DASHBOARD_TOKEN`,
`DASHBOARD_URL`. Veja "Da 1.1.0 para a 1.2.0" e "Painel" em `docs/OPERATIONS.md`. Rollback para
1.1.0: seguro.

### Adicionado
- ADR 0018 (painel financeiro local no navegador), aceita, e plano da Fase 10
  ([0045](docs/changes/0045-fase-10-plano.md))
- Painel local: `/painel` no bot manda o link; aba Visão geral com KPIs (sobra, taxa de poupança,
  patrimônio, reserva, comprometido), patrimônio por conta e filtros; token que vira cookie,
  checagem de `Host` e CSP estrita. `DASHBOARD_ENABLED`/`DASHBOARD_TOKEN`/`DASHBOARD_URL`
  ([0046](docs/changes/0046-fase-10-base.md))
- Painel: gráficos em SVG próprio (receitas × despesas, patrimônio, fixo × variável, categorias
  com a média) e a aba Para onde vai, com tendência por categoria, mapa de calor por dia,
  maiores gastos e onde você mais gasta ([0047](docs/changes/0047-fase-10-graficos.md))
- Painel: aba Compromissos com faturas, parcelas futuras, contas dos próximos 30 dias e o saldo
  previsto ([0048](docs/changes/0048-fase-10-compromissos.md))
- Painel: aba Atenção (e os 3 principais na Visão geral) com regras fixas: categoria acima da
  média, orçamentos, sobra negativa, reserva, comprometido, recorrência mais cara, gasto fora do
  padrão e possível assinatura não cadastrada ([0049](docs/changes/0049-fase-10-atencao.md))
- Painel: aba Lançamentos (tipo, descrição, páginas), cliques dos gráficos e dos pontos de atenção
  levando à lista filtrada e "Gerar comentários" com a IA só quando pedido
  ([0050](docs/changes/0050-fase-10-detalhes.md))
- `/painel arquivo [mês] [resumido]` e botões 📄: o painel do mês num HTML único que abre sem
  servidor nem internet; o resumido não tem descrições nem contas
  ([0051](docs/changes/0051-fase-10-arquivo.md))
- Guia de uso (painel), operação (rodar local, túnel SSH, atualizar para 1.2.0), segurança e
  arquitetura ([0052](docs/changes/0052-fase-10-guia.md))

## [1.1.0] - 2026-12-22 — Fase 9: importação de extratos em PDF
**Migration 00010** (tabela `imports`; `transactions.import_id`, `import_line_hash`,
`import_merge_id`; `source = 'import'`). Variáveis novas, todas com padrão: `IMPORT_ENABLED`,
`IMPORT_OWNER_NAMES`, `IMPORT_MAX_LINES`. Veja "Da 1.0.0 para a 1.1.0" em `docs/OPERATIONS.md`.
Rollback para 1.0.0: seguro se nada foi importado; se foi, desfaça as importações antes (ou
restaure o backup).

### Adicionado
- `docs/GUIA-DE-USO.md`: todas as ações do bot com exemplos ([0038](docs/changes/0038-guia-de-uso.md))
- ADR 0017 (importação de extratos em PDF), aceita, e plano da Fase 9 ([0039](docs/changes/0039-fase-9-plano.md))
- `internal/statement`: lê o texto de extratos em PDF, guarda só as linhas de movimento e mascara
  os dados pessoais antes da IA (CPF, CNPJ, cartão, agência/conta, e-mail, telefone, chave Pix, seu
  nome, nomes em Pix/TED). Ainda sem bot e sem IA; biblioteca nova `ledongthuc/pdf`
  ([0040](docs/changes/0040-fase-9-leitura.md))
- Importação de extratos em PDF no bot: prévia sem enviar nada, 👁️ com o texto exato que vai para
  a IA, 🤖 Categorizar (valor conferido na linha original, repetidos de fora), resumo pendente,
  ✅ Importar tudo, ⚠️ linhas que não entendi e `/importacoes` com ↩️ Desfazer. Migration 00010
  (`imports`), variáveis `IMPORT_ENABLED`, `IMPORT_OWNER_NAMES`, `IMPORT_MAX_LINES`
  ([0041](docs/changes/0041-fase-9-importacao.md))
- Revisão da importação pendente: 🏷️ Revisar por categoria (linhas paginadas, trocar uma linha ou
  mover a categoria inteira, cada troca ensina a regra) e 🔁 Repetidos com ➕ para incluir de volta
  uma linha que só parecia repetida ([0042](docs/changes/0042-fase-9-revisao.md))
- Importação com várias contas: 🔄 transferências entre suas contas (o outro lado de mesmo valor em
  até 2 dias é reaproveitado; seu nome ou pagamento de fatura viram sugestão), transferências já no
  bot ficam de fora, 💰 ajuste do saldo inicial pelo saldo final do extrato e parcelas da fatura
  movidas para o período da fatura ([0043](docs/changes/0043-fase-9-contas.md))
- Guia de uso (importação e `/importacoes`), operação (1.0.0 → 1.1.0), segurança (o que vai para a
  IA na importação) e versão 1.1.0 ([0044](docs/changes/0044-fase-9-guia.md))

## [1.0.0] - 2026-12-21 — Fase 8: robustez
Sem migration. Serviço novo `backup` (imagem `finai-backup`, mesma tag do app) e variáveis novas,
todas com padrão: veja "Da 0.8.x para a 1.0.0" em `docs/OPERATIONS.md`. Rollback para 0.8.0 é
seguro.

### Adicionado
- ADR 0016 (backup automático, observabilidade pelo bot e limites de uso), aceita, e plano da
  Fase 8 ([0032](docs/changes/0032-fase-8-plano.md))
- Backup automático: imagem `finai-backup` e serviço `backup` no compose (dump diário às
  `BACKUP_AT`, 30 dias na VPS, cópia externa criptografada com rclone, ensaio de restauração
  mensal, `finai-backup now|list|test-restore|fetch|restore`). O app avisa no Telegram se o backup
  atrasar ou falhar (`BACKUP_MAX_AGE`) ([0033](docs/changes/0033-fase-8-backup.md))
- `/status` (versão, tempo no ar, banco, backup, jobs, IA no mês e erros em 24h); aviso no
  Telegram para cada erro do log (só a mensagem, 1 por hora por erro, até 20 por dia;
  `ERROR_ALERTS_ENABLED`); batimento externo opcional (`HEARTBEAT_URL`); `/healthz` com o
  agendador ([0034](docs/changes/0034-fase-8-observabilidade.md))
- Limites por minuto: `RATE_LIMIT_MESSAGES` (30; avisa uma vez e ignora o resto) e
  `RATE_LIMIT_AI` (20; `ai.ErrRateLimited`, tratado como IA indisponível)
  ([0035](docs/changes/0035-fase-8-limites.md))
- `docs/SECURITY.md` (revisão de segurança e troca de segredos), `govulncheck` no CI e Dependabot
  semanal ([0036](docs/changes/0036-fase-8-seguranca.md))
- `docs/OPERATIONS.md`: instalar, atualizar, voltar versão, backup, restauração e o que fazer com
  cada aviso ([0037](docs/changes/0037-fase-8-operacao.md))

### Alterado
- Compose de produção endurecido: app `read_only` e sem capacidades, `no-new-privileges` em
  todos, banco e backup só com as capacidades necessárias
  ([0036](docs/changes/0036-fase-8-seguranca.md))

### Corrigido
- O bot ignora o dono quando ele escreve num grupo em que o bot está (as respostas iriam para o
  grupo); aviso de botão cortado em 200 caracteres; dumps na VPS com permissão `600`
  ([0036](docs/changes/0036-fase-8-seguranca.md))

### Segurança
- `golang.org/x/image` v0.49.0 (GO-2026-4962 e GO-2026-4815, achadas pelo `govulncheck`)
  ([0036](docs/changes/0036-fase-8-seguranca.md))

## [0.8.0] - 2026-12-21 — Fase 7: orçamentos e recorrências
Migrations novas: `00007` (`job_runs`), `00008` (`budgets`, `budget_alerts`) e `00009`
(`recurrences`, `transactions.recurrence_id`). Rollback para 0.7.0 é seguro: o que é novo fica
sem uso.

### Adicionado
- ADR 0015 (orçamentos, recorrências e agendador próprio), aceita, e plano da Fase 7
  ([0027](docs/changes/0027-fase-7-plano.md))
- Agendador próprio (`internal/scheduler`) com a tabela `job_runs` (migration `00007`): roda cada
  job uma vez por período e recupera o que ficou para trás; `SCHEDULER_ENABLED`. A limpeza diária
  dos comprovantes excluídos virou um job ([0028](docs/changes/0028-fase-7-agendador.md))
- Orçamentos: `/orcamento #categoria valor` (limite mensal; 0 remove) e `/orcamentos [mês]` com
  barra, quanto resta e o ritmo do mês; alertas de 80% e 100% junto com a confirmação do
  lançamento, uma vez por nível no mês (migration `00008`) ([0029](docs/changes/0029-fase-7-orcamentos.md))
- Recorrências: `/recorrente [receita] valor descrição [#cat] [@conta] [quando]` e `/recorrentes`
  (⏸️/▶️/🗑️). No dia, às `RECURRING_AT`, o lançamento chega pendente com "Foi pago?"; sem
  duplicar e recuperando até 3 ocorrências perdidas (migration `00009`)
  ([0030](docs/changes/0030-fase-7-recorrencias.md))
- Resumo semanal (domingo, `WEEKLY_SUMMARY_AT`, sem IA): semana vs. anterior, top 3 categorias,
  orçamentos acima de 80%, pendentes, recorrências dos próximos 7 dias e 📋 Lançamentos da
  semana. Resumo mensal (dia 1, `MONTHLY_SUMMARY_AT`): o `/relatorio` do mês anterior e o
  fechamento dos orçamentos. `WEEKLY_SUMMARY_ENABLED`/`MONTHLY_SUMMARY_ENABLED`
  ([0031](docs/changes/0031-fase-7-resumos.md))

## [0.7.0] - 2026-12-21 — Fase 6: consultas e relatórios
Sem migration nova. Rollback para 0.6.0 é seguro.

### Adicionado
- ADRs 0013 (consultas, perguntas em linguagem natural, relatórios e exportação) e 0014 (gráficos
  e PDF), aceitas, e plano da Fase 6 ([0022](docs/changes/0022-fase-6-plano.md))
- `/gastos` e `/receitas` com período e filtros (`#categoria`, `@conta`, texto): total, top 5
  categorias e comparação com o período anterior ([0023](docs/changes/0023-fase-6-consultas.md))
- `/extrato` aceita período e filtros (sem argumentos, continua igual), com paginação e
  ✏️ Editar mantendo o filtro
- Períodos em português: `hoje`, `ontem`, `semana`, `mês passado`, `dezembro`, `2026`, `30d`,
  `01/12 a 15/12`
- Perguntas em linguagem natural, por texto ou voz ("quanto gastei com uber esse mês?"): a IA
  traduz em filtros e o código responde com o resumo ou o extrato; a IA não vê os valores
  ([0024](docs/changes/0024-fase-6-perguntas.md))
- `/relatorio [mês]`: receitas, despesas e saldo vs. o mês anterior, categorias com a variação,
  3 maiores gastos, faturas que fecharam, gráfico de despesas por categoria e de receitas ×
  despesas em 6 meses, e 3 a 5 insights da IA escritos só a partir de agregados (finalidade
  `insights` no `/uso`); botão 📊 Relatório no `/gastos` do mês
  ([0025](docs/changes/0025-fase-6-relatorio.md))
- Dependência `gonum.org/v1/plot` v0.17.0 para os gráficos (ADR 0014)
- `/exportar [período] [csv|pdf]` (com os filtros do `/gastos`): CSV no formato do Excel
  brasileiro (BOM, `;`, vírgula decimal, proteção contra fórmulas) e PDF com resumo, gráficos e
  tabela de até 2.000 linhas ([0026](docs/changes/0026-fase-6-exportar.md))

## [0.6.0] - 2026-12-21 — Fase 5: áudio e foto
Migration nova `00006` (`attachments`). Rollback para 0.5.0 é seguro: a tabela nova fica sem uso
(os comprovantes continuam guardados para quando voltar à 0.6.0).

### Adicionado
- ADRs 0011 (áudio e foto com a IA) e 0012 (comprovantes no PostgreSQL), aceitas, e plano da
  Fase 5 ([0018](docs/changes/0018-fase-5-plano.md))
- O bot recebe voz, áudio, foto e imagem como arquivo (download com limite de tamanho, sem logar
  a URL) e a tabela `attachments` para os comprovantes (migration `00006`)
  ([0019](docs/changes/0019-fase-5-arquivos.md))
- Lançamento por mensagem de voz: transcrição pela OpenAI (custo por minuto no `/uso` e no teto
  mensal), cartão com a transcrição; variáveis `OPENAI_TRANSCRIBE_MODEL` e
  `OPENAI_PRICE_TRANSCRIBE_PER_MIN` ([0020](docs/changes/0020-fase-5-audio.md))
- Lançamento pela foto de um comprovante (cupom, nota, Pix, cartão, print): a IA lê valor, data
  (até 1 ano atrás), estabelecimento, conta e parcelas; a legenda vale como dica (`#tag`,
  `@conta`, `3x` têm prioridade). A foto fica guardada e ligada ao lançamento
  ([0021](docs/changes/0021-fase-5-foto.md))
- Botão 📎 Comprovante no lançamento confirmado e no ✏️ Editar; 📎 nas linhas do `/extrato`
- Aviso `⚠️ Parece repetido` (mesma foto, ou mesmo valor e dia com descrição parecida); não bloqueia
- Variáveis `AI_VISION_ENABLED`, `OPENAI_VISION_MODEL`, `OPENAI_VISION_PRICE_INPUT_PER_1M` e
  `OPENAI_VISION_PRICE_OUTPUT_PER_1M`
- Limpeza diária dos bytes de comprovantes de lançamentos excluídos há mais de 30 dias

### Alterado
- `/uso` mostra o consumo por finalidade (texto, áudio, comprovantes)
- `/start` e `/ajuda` citam a mensagem de voz e a foto do comprovante

## [0.5.0] - 2026-12-21 — Fase 4: categorias, contas e edição
Migration nova `00005` (`pending_inputs`). Rollback para 0.4.0 é seguro: a tabela nova fica sem
uso (perguntas abertas são descartadas).

### Adicionado
- ADRs 0009 (entradas por resposta) e 0010 (contas, cartão, faturas e parcelas), aceitas, e
  plano da Fase 4 ([0012](docs/changes/0012-fase-4-plano.md))
- Perguntas do bot respondidas por mensagem (resposta forçada + tabela `pending_inputs`,
  migration `00005`), base para renomear e editar ([0013](docs/changes/0013-fase-4-respostas.md))
- `/categorias` com botões para criar, criar subcategoria, renomear e arquivar; `/categoria nova`
  em uma linha ([0014](docs/changes/0014-fase-4-categorias.md))
- `/contas` (criar conta ou cartão, renomear, saldo inicial, dias do cartão, conta padrão,
  arquivar), `@conta` no `/gasto`/`/receita`, conta pelo texto livre, botão 🏦 Conta,
  `/transferir` ([0015](docs/changes/0015-fase-4-contas.md))
- Compras parceladas (`/gasto 3000 tv 10x @nubank` e pelo texto livre), `/fatura` (fechada,
  aberta, próxima, a pagar) e `/pagar` (transferência para o cartão)
  ([0016](docs/changes/0016-fase-4-cartao.md))
- ✏️ Editar em todo lançamento confirmado: valor, descrição, data, categoria, conta e excluir;
  em parcelas, "só esta" ou "esta e as próximas" ([0017](docs/changes/0017-fase-4-edicao.md))
- `/extrato` com linhas numeradas e o botão ✏️ Editar ou excluir

### Alterado
- `/saldo` mostra os cartões separados, com o valor a pagar; o total soma só as contas
- A IA recebe também os nomes das contas (ADR 0010 §6) e o número de parcelas
- Confirmar, cancelar, desfazer e trocar categoria/conta agem em todas as parcelas da compra
- Parcelas com data futura só aparecem no extrato e no saldo quando chega o dia

## [0.4.0] - 2026-12-21 — Fase 3: IA no texto
Migrations novas `00003` (`ai_calls`) e `00004` (`category_rules`). Rollback para 0.3.0 é seguro:
as tabelas novas ficam sem uso.

### Adicionado
- ADR 0008 (uso da OpenAI) e plano da Fase 3 ([0009](docs/changes/0009-fase-3-plano.md))
- `internal/ai`: cliente da OpenAI com saída em JSON Schema estrito, timeout, registro de cada
  chamada com tokens e custo (tabela `ai_calls`, migration `00003`), teto mensal e comando `/uso`
  ([0010](docs/changes/0010-fase-3-cliente-ia.md))
- Variáveis `OPENAI_API_KEY`, `OPENAI_MODEL`, `OPENAI_PRICE_INPUT_PER_1M`,
  `OPENAI_PRICE_OUTPUT_PER_1M`, `OPENAI_BASE_URL`, `AI_MONTHLY_BUDGET_USD`, `AI_TIMEOUT`, `AI_ENABLED`
- Texto livre: "gastei 45,90 no ifood ontem" vira um lançamento pendente com cartão
  [✅ Confirmar] [🏷️ Categoria] [❌ Cancelar] e seletor de categoria por botões
  ([0011](docs/changes/0011-fase-3-texto-livre.md))
- Regras de categoria aprendidas com as correções (`category_rules`), aplicadas antes da IA e
  também no `/gasto` sem `#tag`

### Alterado
- `/desfazer` considera só lançamentos confirmados (pendentes têm o próprio ❌)
- `/start` e `/ajuda` explicam o texto livre

## [0.3.0] - 2026-12-21 — Fase 2: Bot Telegram + deploy
Sem migrations novas (rollback para 0.2.0 é seguro).

### Adicionado
- ADRs 0006 (Telegram por long polling) e 0007 (deploy via GHCR), aceitas
  ([0005](docs/changes/0005-fase-2-plano.md))
- Plano detalhado da Fase 2 no roadmap
- Bot do Telegram por long polling: whitelist do dono, idempotência por `update_id`,
  proteção contra pânico, `/start`, `/ajuda` e menu de comandos
  ([0006](docs/changes/0006-fase-2-telegram-bot.md))
- Variáveis `TELEGRAM_BOT_TOKEN`, `TELEGRAM_ALLOWED_USER_ID`, `TELEGRAM_MODE`, `TELEGRAM_POLL_TIMEOUT`
- Comandos `/gasto`, `/receita` (com `#categoria`), `/saldo`, `/extrato` (paginado),
  `/desfazer` (com confirmação e botão no cartão do lançamento) e `/categorias`
  ([0007](docs/changes/0007-fase-2-comandos-lancamento.md))
- `internal/domain/money`: parse e formatação de valores em reais ↔ centavos
- `internal/app`: casos de uso de lançamentos (`Ledger`)
- Workflow Release: imagem `ghcr.io/lucasvieira-tx/finai-core` (amd64 + arm64) publicada ao
  criar a tag ([0008](docs/changes/0008-fase-2-deploy-vps.md))
- `deploy/docker-compose.prod.yml`, `deploy/.env.example` e o guia `deploy/README.md`

### Alterado
- WORKFLOW: tags criadas pelo dono; orientação sobre PRs empilhados
- `Dockerfile` com compilação cruzada para multi-arquitetura

## [0.2.0] - 2026-12-21 — Fase 1: Fundação
### Adicionado
- Esqueleto do app em Go 1.27: entrypoint `cmd/finai`, config por env com validação,
  logger JSON com mascaramento de segredos, `GET /healthz`, encerramento limpo
  ([0002](docs/changes/0002-fase-1-estrutura-go.md))
- `Makefile`, `.golangci.yml` (golangci-lint v2) e `.env.example`
- PostgreSQL com pgx, migrations com goose embutidas no binário e queries tipadas com sqlc
  ([0003](docs/changes/0003-fase-1-postgres-migrations.md))
- Schema inicial: `accounts`, `categories`, `transactions`, `processed_updates`, com
  conta e categorias padrão
- Subcomandos `finai migrate up|down|status`, `finai healthcheck`, `finai version`
- `/healthz` passa a verificar o banco
- `Dockerfile` (distroless, não-root) e `docker-compose.yml` (app + Postgres 17)
- Testes de integração com banco real (testcontainers ou `TEST_DATABASE_URL`)
- CI no GitHub Actions: lint, testes com Postgres real, `sqlc diff` e build da imagem
  ([0004](docs/changes/0004-fase-1-ci.md))

### Alterado
- Go 1.18 → **1.27.5** (ADR 0005)

## [0.1.0] - 2026-12-21 — Fase 0: Documentação
### Adicionado
- PRD do produto (`docs/PRD.md`), roadmap em 9 fases (`docs/ROADMAP.md`) e arquitetura proposta
- ADRs aceitas: 0001 Telegram, 0002 PostgreSQL, 0003 sem Gin/Airflow, 0004 bibliotecas,
  0005 Go e monólito modular
- Fluxo de trabalho (`docs/WORKFLOW.md`), templates de ADR e de mudança
- Contexto para IAs: `CLAUDE.md` e `AGENTS.md`
- Arquivo `VERSION`

### Alterado
- Canal de mensagens: WhatsApp → **Telegram** (ADR 0001)
- README reescrito com a visão atual

### Removido
- `CHANGELOG` antigo (substituído por este arquivo)
- `cmd/app/main.go` vazio (entrypoint passa a ser `cmd/finai/` na Fase 1)
