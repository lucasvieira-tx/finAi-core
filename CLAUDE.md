# CLAUDE.md — Contexto do projeto para IAs

> Leia este arquivo inteiro antes de qualquer tarefa. Ele vale para Claude e qualquer outra IA
> (o `AGENTS.md` aponta para cá).

## O que é

**finAi-core** é um assistente financeiro pessoal no **Telegram**, para **um único usuário**
(o dono, João Lucas). Ele registra receitas e despesas enviadas por texto, áudio ou foto de
comprovante; a IA (OpenAI) extrai os dados e sugere a categoria; o usuário confirma por botões.
Pelo bot também saem consultas, orçamentos, recorrências e relatórios (texto, gráficos, CSV, PDF).
Não há site público: o painel (Fase 10) é só leitura e abre só em `127.0.0.1`. Roda em Docker
numa VPS (ou na máquina do dono).

## Estado atual

- **Versão:** ver `VERSION` · **Fase atual:** ver `docs/ROADMAP.md`
- Fase 2 concluída (v0.3.0): bot com /gasto, /receita, /saldo, /extrato, /desfazer, /categorias; deploy via GHCR (`deploy/README.md`).
- Fase 3 (v0.4.0): IA no texto livre → lançamento pendente + cartão de confirmação; seletor de
  categoria; regras aprendidas (`category_rules`); `/uso` com custo e teto mensal da IA.
- Fase 4 (v0.5.0): perguntas por resposta (ADR 0009), `/categorias` e `/contas` com botões,
  `@conta`, `/transferir`, cartão com `/fatura`/`/pagar` e parcelas (ADR 0010), ✏️ Editar.
- Fase 5 (v0.6.0): voz → transcrição → texto livre; foto do comprovante → lançamento pendente com
  a foto em `attachments` (ADRs 0011 e 0012), 📎 Comprovante, aviso de repetido, `/uso` por finalidade.
- Fase 6 (v0.7.0): períodos e filtros em `/gastos`, `/receitas`, `/extrato`; perguntas no texto
  livre e na voz (ADR 0013); `/relatorio` com gráficos e insights; `/exportar` CSV/PDF (ADR 0014).
- Fase 7 (v0.8.0): agendador próprio com `job_runs` (ADR 0015); `/orcamento` e alertas de 80/100%;
  `/recorrente` (pendente "Foi pago?" no dia); resumo semanal (sem IA) e mensal (`/relatorio` +
  fechamento dos orçamentos).
- Fase 8 (v1.0.0): backup diário com cópia externa criptografada e ensaio mensal (ADR 0016,
  `deploy/backup/`); `/status`, aviso de erro no Telegram, batimento externo; limites por minuto
  de mensagens e IA; compose endurecido, `govulncheck`, Dependabot, `docs/SECURITY.md`; guia de
  operação `docs/OPERATIONS.md`.
- Fase 9 (v1.1.0): importação de extratos e faturas em PDF (ADR 0017): leitura e máscaras locais
  (`internal/statement`), prévia 👁️, IA conferida linha a linha, importação pendente com revisão
  por categoria, repetidos, transferências entre contas, ajuste do saldo, `/importacoes`.
- Fase 10 (v1.2.0): painel local no navegador (ADR 0018): `/painel` (link com token, só
  `127.0.0.1`), KPIs, gráficos SVG, compromissos, pontos de atenção por regras, lançamentos,
  comentários da IA sob pedido, `/painel arquivo` (HTML único, resumido sem descrições).

## Onde está cada coisa

| Preciso de… | Leia |
|---|---|
| O que o produto deve fazer | `docs/PRD.md` |
| O que o bot faz hoje, com exemplos (guia do usuário) | `docs/GUIA-DE-USO.md` |
| Em que fase estamos / o que vem depois | `docs/ROADMAP.md` |
| Como o código é organizado | `docs/ARCHITECTURE.md` |
| Por que tal tecnologia foi escolhida (e se já foi aprovada) | `docs/decisions/` |
| Como trabalhar (branches, commits, versões, docs) | `docs/WORKFLOW.md` |
| O que cada mudança fez e por quê | `docs/changes/` + `CHANGELOG.md` |
| Modelo de ameaça, o que foi revisado, como trocar segredos | `docs/SECURITY.md` |
| Operar na VPS: atualizar, voltar versão, restaurar, o que fazer com cada aviso | `docs/OPERATIONS.md` |

## Regras obrigatórias

1. **Trabalhe em fases.** Antes de implementar uma fase, apresente o plano e espere aprovação.
2. **Peça autorização para mudanças estruturais** (stack, libs, banco, estrutura de pastas,
   infra): crie ou atualize uma ADR como *Proposta* e só implemente quando ela estiver *Aceita*.
   Não implemente nada que dependa de ADR *Proposta*.
3. **Um branch por escopo de mudança** (`feat/`, `fix/`, `docs/`, `chore/`, `refactor/` + `fN-`).
   Nunca commite direto em `main`.
4. **Toda mudança documentada:** entrada no `CHANGELOG.md` + arquivo em `docs/changes/`
   (template em `docs/changes/TEMPLATE.md`) + status no `ROADMAP.md`. Ver `docs/WORKFLOW.md` §5.
5. **Conventional Commits** em português.
6. Comunicação com o dono em **português (pt-BR)**.

## Regras de domínio

- Dinheiro sempre em **centavos (`int64`)**, nunca `float`. Moeda BRL.
- Fuso `America/Sao_Paulo` para datas exibidas e para "hoje/ontem".
- A IA **sugere**, o usuário **confirma**: nada da IA é gravado como confirmado sem aceite.
- Saídas da IA passam por **schema estruturado + validação** em código.
- A IA nunca gera SQL. Perguntas em linguagem natural viram filtros estruturados.
- Só o `TELEGRAM_ALLOWED_USER_ID` é atendido, e só no chat privado (grupos são ignorados). Os
  demais são ignorados silenciosamente.
- Não logar dados financeiros completos nem segredos.

## Stack (ADRs aceitas)

Go (≥1.24) · Telegram Bot API · OpenAI · PostgreSQL · Docker Compose · VPS.
Bibliotecas definidas em `docs/decisions/0004-bibliotecas.md`.

## Comandos

Requer Go 1.27+ e golangci-lint v2 compilado com Go ≥ 1.27.

```bash
make help     # lista tudo
make build    # bin/finai
make run      # roda local (lê .env)
make test     # testes com -race (integração: Docker ou TEST_DATABASE_URL)
make test-unit  # só unidade (-short)
make lint     # golangci-lint
make up       # app + Postgres no Docker (precisa de .env; ver .env.example)
make sqlc     # regenera internal/store/postgres/sqlcgen após editar queries/*.sql
make migration name=descricao   # novo arquivo em migrations/
make migrate-up | migrate-down | migrate-status
```

O CI (`.github/workflows/ci.yml`) roda lint, testes, `sqlc diff` e build da imagem em todo PR.
O Release (`.github/workflows/release.yml`) publica a imagem no GHCR quando o dono cria a tag
`vX.Y.Z` (as imagens `finai-core` e `finai-backup`). A tag precisa ser igual ao arquivo `VERSION`.
Produção: `deploy/` (compose + guia de instalação) e `docs/OPERATIONS.md` (operação).

Ferramentas: `sqlc` v1.31+ (`go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest`).

## Estrutura do código

- `cmd/finai/` — entrypoint (só a montagem das dependências)
- `internal/config` — variáveis de ambiente (adicione campos novos aqui + `.env.example`)
- `internal/logger` — slog JSON com mascaramento (nomes de campo sensíveis em `sensitiveKeys`).
  `Alerter` (ADR 0016 §2): todo `log.Error` vira "🚨 Erro: <mensagem> (<componente>)" no Telegram
  (componente = atributos `job`/`route`/`check`/`purpose`; nenhum outro atributo sai). Escreva a
  mensagem do `Error` como texto fixo, sem dados; o que varia vai em atributos
- `internal/ratelimit` — `Window.Allow()` (janela deslizante em memória, ADR 0016 §3); usado no
  `Dispatcher.SetRateLimit` (`RATE_LIMIT_MESSAGES`) e no `ai.Client`
- `internal/httpserver` — `net/http`; dependências entram no `/healthz` via `HealthChecker`
  (banco e agendador). `Heartbeat` faz o GET do `HEARTBEAT_URL` (nunca logue a URL). O `/status`
  é `telegram.RegisterStatus` (`status.go`)
- `internal/version` — versão via ldflags (fonte: arquivo `VERSION`)
- `internal/store/postgres` — `Open`, `Migrate`, `Store` (embute `sqlcgen.Queries`)
  - `queries/*.sql` → `make sqlc` → `sqlcgen/` (gerado, **não editar**)
  - `pgtest` — `pgtest.New(t)` devolve a URL de um banco novo e isolado para testes
- `internal/domain/money` — `Parse("1.234,56")` → 123456 centavos; `Format(123456)` → "R$ 1.234,56"
- `internal/app` — casos de uso (`Ledger`: Add, Statement, Balances, LastCreated, Delete,
  Categories). Recebe um `LedgerStore` (interface) e um relógio injetável; devolve erros de
  negócio (`CategoryNotFoundError`, `ErrNotFound`…) que o transporte traduz em mensagens
- `internal/ai` — única porta para a OpenAI. `Client.Structured(ctx, ai.Request{Purpose, System,
  User, SchemaName, Schema}, &out)`: JSON Schema estrito, timeout, registra custo em `ai_calls`,
  respeita o teto mensal. Trate `ErrDisabled`/`ErrBudgetExceeded`/`ErrUnavailable`/`ErrRefused`/
  `ErrTruncated`/`ErrInvalidOutput` com mensagem amigável (`ErrRateLimited`, de `RATE_LIMIT_AI`,
  embrulha `ErrUnavailable`) e saída pelos comandos. Custos em
  micro-US$ (`int64`). Nunca logue o texto enviado nem a resposta.
  Áudio: `Client.Transcribe(ctx, bytes, "voz.ogg", mime, segundos)` (custo = segundos × preço/min,
  finalidade `transcribe`); `app.FreeText.InterpretAudio` transcreve e segue o texto livre.
  Imagem: `Request.Image = &ai.Image{Data, MIME}` usa `VisionModel`/preços de visão e o timeout de
  mídia (`ErrNotConfigured` com a visão desligada). `MonthUsage` traz `ByPurpose`
- `internal/app/categories.go` — `CreateCategory`/`RenameCategory`/`ArchiveCategory`: nome ≤ 40,
  #tag única por tipo (inclui subcategorias), 2 níveis, "Outros" protegida, arquivar leva as subs
- `internal/app/accounts.go` — contas: `@nome` único (tag do nome), `ResolveAccount` (tag exata ou
  começo único), `Transfer` (kind `transfer`, sem categoria), padrão trocada em transação
  (`postgres.Store.SetDefaultAccount`), cartão exige dias de fechamento/vencimento
- `internal/app/cards.go` — parcelas (`installment_group_id`; centavos da sobra na 1ª; updates de
  confirmar/cancelar/excluir agem no grupo), `Account.BillFor` (fechamento inclusivo), `Bills`,
  `PayBill` (transferência). Parcelas futuras ficam fora do extrato/saldo até a data
- `internal/app/period.go` e `query.go` (ADR 0013) — `ParsePeriod("mês passado", now, loc)` →
  `Period{From, To}` (meia-noite no fuso, `To` exclusivo e cortado em amanhã, até 2 anos);
  `Label` e `Previous`. `Ledger.ParseFilter(kind, "[período] [#cat] [@conta] [texto]")` →
  `Filter`; `Sum`, `ByCategory` (raiz; subcategoria se filtrou categoria), `Summarize`, `Find`.
  Só confirmados já ocorridos; texto vai como parâmetro `LIKE` escapado (`queries/reports.sql`)
- `internal/app/question.go` — perguntas (ADR 0013 §4): o schema do texto livre tem `intent`
  (`transaction`/`question`/`other`; vazio = transaction) e `query`. `FreeText.Understand` /
  `UnderstandAudio` devolvem `Outcome{Tx | Question}`; `Interpret` recusa perguntas
  (`ErrNotATransaction`). A validação nunca falha: o que não vale vira `Question.Notes`. A
  resposta é do código (`answerReply` no bot), a IA não vê números
- `internal/app/report.go` — `Ledger.Report(mês)` (ADR 0013 §5): totais vs. anterior, categorias com
  anterior e média de 3 meses, 3 maiores gastos, 6 meses, faturas que fecharam. `app.Insights`
  (finalidade `insights`) só manda agregados para a IA; nunca descrições, contas ou lançamentos.
  `ParseMonth`/`Period.IsMonth` para comandos que exigem um mês
- `internal/report` — gráficos PNG com `gonum/plot` (ADR 0014): `CategoryChart`, `MonthsChart`
  (1200×750, 150 DPI; `ErrNoData` sem dados). Só recebe dados prontos: não acessa banco nem IA.
  No bot, `/relatorio` e o botão `rel:aamm` (`telegram/report.go`) mandam o texto e os PNG.
  `report.CSV` (Excel BR; `SafeCell` contra fórmulas) e `report.PDF` (fpdf + gofont, até
  `app.MaxPDFRows`); `/exportar` usa `Ledger.ExportRows` e `c.SendDocument(ctx, telegram.Document{…})`
- `internal/app/edit.go` — `Edit(id, following, Change{…})` e `DeleteConfirmed`: só confirmados;
  `following` = esta parcela e as próximas; data desloca mantendo a hora; categoria ensina regra.
  Botões do confirmado: `doneButtons(v)` (↩️ Desfazer + ✏️ Editar, prefixo `ed:`; + 📎 se houver comprovante)
- `internal/app/receipt.go` — `FreeText.InterpretReceipt(ctx, app.Receipt{…})`: legenda (`#tag`,
  `@conta`, `Nx` vencem a IA; o resto é dica), data até 365 dias, aviso `Duplicate` (sha256 ou
  valor+dia+descrição parecida, não bloqueia), grava o anexo depois do `Add` (falhou → cancela o
  pendente). `Ledger.Attachment`/`SetAttachmentFileID`/`PurgeAttachments` (bytes de excluídos há
  30+ dias, rodado ao subir e a cada 24h). `TxView.HasAttachment` vem no `Get` e no extrato
- `internal/app/freetext.go` — `FreeText.Interpret`: prompt + schema + validação de cada campo da
  IA → `Ledger.Add` com `Pending: true`. Categoria: `#tag` digitada → regra aprendida → sugestão da
  IA → Outros. Pendentes saem do saldo/extrato/`/desfazer`; `Confirm`/`Cancel`/`SetCategory`
- `internal/transport/telegram` — bot (long polling). Para um comando novo:
  `d.HandleCommand(telegram.Command{Name, Description, Usage, Handler})`; para botões:
  `d.HandleCallback("prefixo", h)` com `CallbackData` = `"prefixo:dados"` (≤ 64 bytes).
  Handlers recebem `*telegram.Ctx` (`Reply`/`Edit`/`Answer`), retornam `telegram.Userf(...)`
  para mostrar um erro ao usuário, e usam HTML com `html.EscapeString` no que vier do usuário.
  Teste com o `fakeClient` (unidade) ou com o `fakeTelegram` (ponta a ponta).
  Para pedir um texto depois de um botão (ADR 0009): `c.Ask(ctx, Reply{Text, Placeholder},
  telegram.Input{Action, TargetID})` + `d.HandleReply(action, fn)`; só a resposta à pergunta
  chega em `fn`; `Userf` no `fn` reenvia a pergunta com o erro.
  Arquivos (ADR 0011): `d.HandleMedia(telegram.MediaVoice|MediaPhoto|…, h)`; em `h`,
  `c.Media` (tipo, tamanho, duração), `c.Caption` e `c.Download(ctx, maxBytes)`. O link de
  download contém o token: nunca logue URL nem erro bruto da biblioteca.
  `c.SendPhoto(ctx, telegram.Photo{FileID | Data+MIME, Caption})` devolve o file_id novo.
  Filtro em botão: `d.encodeFilter(f)` (`k~aammdd~aammdd~cat~conta~texto`, ou `@n` em memória
  se não couber) e `decodeFilter`; o extrato filtrado usa `extrato:<pág>:<filtro>`.
  O 📎 é `anx:<id>` (`attachment.go`): reenvia pelo file_id e, se falhar, pelos bytes
- `internal/app/budgets.go` (ADR 0015 §2) — `SetBudget(tag, cents)` (0 remove), `Budgets(mês)`
  (gasto = `Sum` do filtro; ritmo no mês atual a partir do dia 5), `BudgetAlerts(id)` depois de
  confirmar/editar: 80/100 uma vez por mês (`budget_alerts`). No bot, chame
  `h.sendBudgetAlerts(ctx, c, id)` em todo caminho que confirma ou edita uma despesa
- `internal/app/recurrences.go` (ADR 0015 §3) — `Schedule{Freq, Day, Month}` com `OnOrAfter`
  (31 → último dia) e `Label`; `ParseSchedule(texto)` acha a regra no fim ("todo dia 5", "toda
  segunda", "todo ano 15/03"). `RunRecurrences` gera pendentes `source='recurring'` com
  `recurrence_id`; `next_on` avança na mesma transação (`Store.RunRecurrence`, trava por
  `next_on`), até `MaxCatchUp` ocorrências. No bot, `RecurringJob` manda o `pendingReply`, que
  muda título e "Não desta vez" quando `v.Source == app.SourceRecurring`
- `internal/scheduler` (ADR 0015) — `Scheduler.Add(scheduler.Job{Name, Due, Run})`; `Due(now)`
  devolve a chave do período (`Daily`/`Weekly`/`Monthly` no fuso) e o agendador grava em
  `job_runs` antes de rodar (uma vez por período, sobrevive a reinício). `Unclaimed` para jobs que
  guardam o próprio estado. Mensagem sem pergunta: `d.Notify(ctx, Reply)` / `d.NotifyPhoto`
  (sempre para o dono). Montado no `main.go`; `SCHEDULER_ENABLED=false` não registra jobs
  Jobs: `purge_attachments`, `recurrences`, `weekly_summary`, `monthly_summary`
- `internal/app/summary.go` — `WeekSummary` (semana que fecha no último domingo; sem IA) e
  `CloseBudgets(mês)`. No bot (`summaries.go`), `WeeklySummaryJob` e `MonthlySummaryJob`; o
  mensal reusa o envio do `/relatorio` por um `outbox` (`*Ctx` ou `notifyBox`). Botão
  `extnovo:` = extrato filtrado numa mensagem nova
- `deploy/backup/` (ADR 0016) — imagem `finai-backup` (`postgres:17-alpine` + rclone + script
  POSIX `finai-backup`; rode `shellcheck -s sh` e `deploy/backup/test.sh`): dump diário, cópia
  `crypt`, `status.json`/`restore.json`. O app só lê: `internal/backup` (`Read`, `Problems`) e o job
  `backup_check` (`telegram.BackupCheckJob`)
- `internal/statement` (ADR 0017) — `Read(pdf, Options{OwnerNames})` → `Statement{Lines, Masked}`: texto
  do PDF (`ledongthuc/pdf`, `Content()` com recover; linhas montadas pela posição em `rows`), só linhas
  com data ou valor (`IsMovement`), cada uma mascarada (`Redactor`: CPF, CNPJ, cartão, conta, e-mail,
  telefone, chave Pix, `[você]`, `[pessoa]` depois de Pix/TED, dígitos longos; nunca a parte inteira de
  um valor). `Prompt()` é o texto exato que vai para a IA ("L<n>: …"). Não acessa banco nem IA; nunca
  logue `Line.Text`. Testes com extratos falsos gerados pelo `fpdf`
- `internal/app/imports.go` (ADR 0017) — `Importer`: `Read` (rascunho só em memória, 1h; PDF não é
  guardado) → `Categorize` (blocos de 100 linhas, finalidade `import`, `ai.Request.Timeout`; o valor
  da IA tem que estar escrito na linha; descrição = linha original sem data/valor; categoria legenda →
  regra → IA → Outros; repetidos por `import_line_hash` ou lançamento parecido) → importação pendente
  (`source='import'`, `import_id`) → `Confirm`/`Cancel`/`Undo` no lote. Sem alerta de orçamento. No
  bot, `telegram/imports.go` (`HandleMedia(MediaFile)`, botões `imp:`, `/importacoes`)
  Revisão (`imports_review.go`, só pendente): `Groups`/`Group` (categoria exata, páginas de 8),
  `SetLineCategory` e `MoveCategory` (ensinam a regra), `IncludeDuplicate` (só os "parecidos";
  repetidos e não entendidos ficam em memória)
  Contas (`imports_accounts.go`): `Transfers`/`AcceptTransfer`/`RevertTransfer` (o outro lado
  confirmado de mesmo valor em ±2 dias vai em `import_merge_id`: sai no confirmar, volta no desfazer),
  `BalanceCheck`/`AdjustBalance` (saldo final conferido na linha), parcela da fatura movida
  para o começo da fatura (`shiftParcels`)
- `internal/app/dashboard.go` e `attention.go` (ADR 0018) — `Ledger.Dashboard(DashboardQuery{Month,
  AccountID, CategoryID})` calcula tudo em Go a partir de `queries/dashboard.sql` (12 meses de
  confirmados, saldos por mês e conta, parcelas futuras): KPIs, meses, categorias com média de 3
  meses, calendário, maiores, lugares (`placeKey`), `Commitments` (faturas, parcelas, recorrências,
  projeção de 30 dias). `attentionFor` é pura, com limiares `Attn…`; cada ponto tem o número no
  título/detalhe e um link (`CategoryID`, `Text`, `Tab`)
- `internal/dashboard` (ADR 0018) — `New(src, Options{Token, Log, AI})` é um `http.Handler` montado
  com `srv.Mount(dashboard.Prefix, h)`. `ServeHTTP` faz as checagens (Host local, token → cookie
  `finai_painel` + 303, 404 sem token, só GET exceto `h.posts`, CSP). Abas em `tabs` (`view.go`) +
  `templates/*.html` (sem estilo nem script inline: cor por classe CSS). Gráficos em
  `dashboard/chart` (SVG com `<title>`, legenda e "Ver em tabela"). Filtros que valem em todas as
  abas: `mes`, `conta`, `cat` (`Query.base()`); `q`, `tipo`, `pag` só em Lançamentos. `POST
  /painel/comentarios` (só com IA): cookie + `Sec-Fetch-Site` + `Origin` + CSRF. `RenderFile`
  (arquivo, `File=true`, painéis `aba-<id>`; `Summary` sem descrições). No bot,
  `telegram.RegisterDashboard` (`/painel`, `/painel arquivo`, botões `pnl:aamm[r]`)
- `migrations/` — SQL do goose, embutido no binário. **Nunca edite uma migration já em `main`.**

## Convenções de banco

- IDs `BIGINT GENERATED ALWAYS AS IDENTITY`; datas `TIMESTAMPTZ` (gravadas em UTC)
- Enums como `TEXT` + `CHECK` (fáceis de estender numa migration nova)
- Exclusão lógica (`deleted_at` / `archived_at`): queries de leitura filtram `IS NULL`
- `amount_cents` sempre positivo; o sinal vem de `kind`
