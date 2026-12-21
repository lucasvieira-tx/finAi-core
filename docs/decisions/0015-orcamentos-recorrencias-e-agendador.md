# 0015 — Orçamentos, recorrências e agendador

- **Status:** Proposta
- **Data:** 2026-12-21
- **Aprovado por:** —

## Contexto
A Fase 7 cobre o PRD RF-08 (orçamentos), RF-09 (recorrências) e a parte automática do RF-10
(resumo semanal e mensal). Hoje o bot só fala quando recebe uma mensagem; estas três coisas
exigem que ele **fale sozinho**, em horários definidos. O ADR 0004 lista o `robfig/cron/v3` para
isso, mas nada foi implementado ainda.

O PRD (seção 8) esboça `budgets (id, category_id, month, limit_cents)` e
`recurrences (id, template_json, rule, next_run_at, active)`. A coluna `source = 'recurring'` já
existe em `transactions` desde a migration `00001`.

Restrições:
- O bot roda num único processo, numa VPS que pode reiniciar ou ficar fora do ar.
- Um resumo nunca pode ser enviado duas vezes, e uma recorrência nunca pode gerar dois
  lançamentos para o mesmo dia.
- A regra "a IA sugere, o usuário confirma" vale também para o que o bot cria sozinho:
  recorrência entra **pendente**.

Falta decidir:
- como o agendador sabe o que já rodou;
- o formato das tabelas;
- quando um alerta de orçamento dispara;
- o que vai em cada resumo.

## Decisão

**1. Agendador próprio, guiado pelo banco, no lugar do `robfig/cron`.**
- Pacote novo `internal/scheduler`. Um `time.Ticker` de 1 minuto chama cada job. Cada job decide,
  pelo relógio no `APP_TIMEZONE` e pelo banco, se tem algo a fazer.
- Tabela `job_runs (job TEXT, period TEXT, ran_at TIMESTAMPTZ, PRIMARY KEY (job, period))`.
  - Antes de rodar um job periódico, o código faz `INSERT … ON CONFLICT DO NOTHING` com a chave do
    período (ex.: `weekly_summary`/`2026-W51`, `monthly_summary`/`2026-12`).
  - Só roda quem conseguiu inserir. Assim, um reinício no meio do minuto não envia o resumo duas
    vezes.
  - Falhar depois do insert faz o job **não** rodar de novo naquele período (no máximo uma vez).
    O erro é logado. Para resumos, perder um é melhor que mandar dois.
- **Atrasos:** se o bot estava fora do ar no horário, o job roda quando ele voltar, mas só dentro
  de uma janela:
  - resumo semanal: até segunda-feira às 12h;
  - resumo mensal: até o dia 3;
  - recorrências: sempre (veja §3).
- A limpeza diária de comprovantes (`PurgeAttachments`, hoje um ticker solto no `main.go`) passa a
  ser um job do agendador.
- **Por que não o `robfig/cron`:** ele dispara no horário, mas não sabe o que já rodou nem
  recupera o que ficou para trás com o processo parado. Essa parte teria de ser escrita de
  qualquer jeito. Com a tabela, um ticker basta e não entra dependência nova. Se esta ADR for
  aceita, a linha "Scheduler" da ADR 0004 passa a apontar para cá.
- **Mensagens sem pergunta:** o bot envia para o chat do `TELEGRAM_ALLOWED_USER_ID` (num chat
  privado, o id do chat é o id do usuário). Nada é enviado para outro chat.

**2. Orçamentos: um limite mensal por categoria de despesa.**
- Tabela `budgets (id, category_id UNIQUE, limit_cents BIGINT > 0, created_at, updated_at)`.
  - O limite vale para todo mês até ser trocado ou removido. Não há um limite por mês (o
    `month` do PRD): mudar o valor é raro, e o histórico não é necessário.
  - Uma categoria raiz soma as subcategorias. Uma subcategoria pode ter limite próprio.
  - Arquivar a categoria remove o orçamento.
- **Gasto do mês:** a mesma soma do `/gastos`. Contam as despesas confirmadas e já ocorridas do
  mês no fuso do app, e as parcelas contam no mês de cada parcela.
- **Comandos:**
  - `/orcamento #alimentacao 1500` cria ou troca o limite;
  - `/orcamento #alimentacao 0` remove;
  - `/orcamentos [mês]` mostra o progresso de cada um: barra, %, gasto, limite e quanto resta,
    mais uma linha de **ritmo** ("no ritmo atual, fecha o mês em R$ 1.820"). O ritmo só aparece
    no mês atual e a partir do dia 5.
- **Alertas** em 80% e 100%:
  - **Quando:** são verificados logo depois de um lançamento ser confirmado (`/gasto`, ✅ do
    cartão, edição de valor, data ou categoria) e só para o mês atual. Não dependem do agendador:
    o aviso chega junto com a confirmação.
  - **Uma vez só:** a tabela `budget_alerts (budget_id, month DATE, level SMALLINT, sent_at,
    PRIMARY KEY (budget_id, month, level))` garante um alerta por nível por mês. Se o gasto cair
    e subir de novo, o alerta não se repete.
  - **Texto:** "⚠️ Alimentação chegou a 82% do orçamento: R$ 1.230,00 de R$ 1.500,00 (restam
    R$ 270,00)." No 100%: "🚨 … estourou: R$ 1.540,00 de R$ 1.500,00 (R$ 40,00 acima)."
  - **Mais de um nível:** se um lançamento passa de 80% e de 100% de uma vez, sai só o de 100%. O
    de 80% fica gravado como enviado.

**3. Recorrências: modelo com colunas, lançamento pendente no dia.**
- Tabela `recurrences`:
  - **Colunas:** `id`, `kind` (expense|income), `amount_cents`, `description`, `category_id`,
    `account_id`, `frequency` (monthly|weekly|yearly), `day`, `month`, `next_on DATE`,
    `paused_at`, `created_at`, `deleted_at`.
    - `day` é o dia do mês (1–31), o dia da semana (1 = segunda … 7 = domingo) ou o dia do ano.
    - `month` só vale para a frequência anual.
  - **Colunas em vez de `template_json`:** cada campo tem tipo, `CHECK` e chave estrangeira, e
    uma categoria arquivada ou uma conta excluída aparece numa query simples.
  - **Ficam de fora:** transferências e parcelamentos.
- `transactions.recurrence_id BIGINT NULL REFERENCES recurrences` liga o lançamento à recorrência.
- **Dia que não existe no mês:** dia 31 em fevereiro vira o último dia do mês. O mesmo vale para
  29/02 nos anos que não são bissextos.
- **Cadastro por comando, sem IA:** `/recorrente <valor> <descrição> [#categoria] [@conta] <quando>`.
  - Exemplos de `quando`: `todo dia 5`, `toda segunda`, `todo ano 15/03`, `mensal`.
  - Sem `quando`, vale todo mês no dia de hoje.
  - É despesa por padrão. Para receita, a primeira palavra é `receita`:
    `/recorrente receita 5000 salário todo dia 5`.
  - A resposta mostra a próxima data.
- **`/recorrentes`:** lista com a próxima data de cada uma e botões ⏸️ Pausar / ▶️ Retomar e
  🗑️ Excluir, este com confirmação.
- **Execução (job `recurrences`):**
  - **Quando:** a partir das `RECURRING_AT` (padrão 08:00), toda recorrência ativa com
    `next_on <= hoje` gera um lançamento **pendente**: `source = 'recurring'`, `occurred_at` = o
    dia às 12:00 no fuso e `recurrence_id`.
  - **Mensagem:** o bot manda o cartão de confirmação que já existe para lançamentos pendentes:
    "🔁 Aluguel · R$ 1.800,00 · Moradia · vence hoje. Foi pago?". Botões: ✅ Confirmar,
    🏷️ Categoria e ❌ Não desta vez, que cancela o pendente.
  - **Sem duplicar:** o lançamento é criado e o `next_on` avança **na mesma transação do banco**.
    Um reinício não gera o mesmo lançamento duas vezes.
  - **Atrasos:** com o bot parado por vários períodos, cada ocorrência perdida gera o seu
    pendente com a data certa, até **3 por recorrência**. As mais antigas são puladas, e o bot
    avisa quantas pulou.
  - **Pendente sem resposta:** fica pendente, fora do saldo, como os da IA. O resumo semanal
    lembra quantos estão esperando.

**4. Resumos automáticos, sem chamada extra à IA no semanal.**
- **Semanal:** domingo às `WEEKLY_SUMMARY_AT` (padrão 20:00), sobre a semana de segunda a
  domingo.
  - **Conteúdo:**
    - despesas e receitas, com a variação contra a semana anterior;
    - as 3 maiores categorias de despesa;
    - os orçamentos que passaram de 80%;
    - quantos lançamentos estão pendentes;
    - as recorrências dos próximos 7 dias;
    - o botão 📋 Lançamentos da semana.
  - **IA:** nenhuma chamada.
- **Mensal:** dia 1 às `MONTHLY_SUMMARY_AT` (padrão 09:00).
  - **Conteúdo:** o mesmo `/relatorio` do mês anterior (texto, 2 gráficos e insights) e, depois,
    o fechamento dos orçamentos ("3 de 5 dentro do limite").
  - **IA:** a única chamada é a dos insights, a mesma do `/relatorio`: 1 por mês, com a finalidade
    `insights`.
- **Desligar:** `WEEKLY_SUMMARY_ENABLED=false` e `MONTHLY_SUMMARY_ENABLED=false`. Os dois vêm
  ligados.
- **Nada a dizer:** uma semana sem nenhum lançamento manda uma mensagem curta, em vez de um resumo
  vazio.

**5. Configuração nova** (todas opcionais):
- `SCHEDULER_ENABLED` (padrão `true`);
- `RECURRING_AT` (padrão `08:00`);
- `WEEKLY_SUMMARY_ENABLED`, `WEEKLY_SUMMARY_AT` (padrão `20:00`);
- `MONTHLY_SUMMARY_ENABLED`, `MONTHLY_SUMMARY_AT` (padrão `09:00`).

Os horários são lidos no `APP_TIMEZONE`.

**6. Migrations novas** (uma por branch):
- `00007` com `job_runs`;
- `00008` com `budgets` e `budget_alerts`;
- `00009` com `recurrences` e `transactions.recurrence_id`.

Todas só criam tabelas e colunas novas. O rollback para a 0.7.0 continua seguro, e as tabelas
ficam sem uso.

## Alternativas consideradas
- **`robfig/cron/v3`** (já citado na ADR 0004): agenda bem, mas não recupera o que ficou para trás
  nem impede a execução repetida depois de um reinício. A tabela `job_runs` seria necessária do
  mesmo jeito. Rejeitada para não ter as duas coisas.
- **Cron do sistema na VPS chamando um endpoint:** espalha a lógica entre o host e o app, e o
  deploy deixa de ser só o `docker compose`. Rejeitada.
- **Orçamento por mês (`budgets.month`), como no PRD:** permite um limite diferente em cada mês,
  mas obriga a recriar os orçamentos todo mês ou a copiá-los automaticamente. Rejeitada nesta
  fase. Dá para acrescentar depois com uma coluna `valid_from`.
- **Alerta de orçamento verificado pelo agendador** (a cada N minutos): o aviso chegaria
  atrasado e separado do lançamento. Verificar na confirmação é imediato e barato.
- **Recorrência com `template_json`:** mais flexível, mas sem chave estrangeira nem `CHECK`.
  Rejeitada.
- **Recorrência gravada já confirmada:** contraria a regra de o usuário confirmar o que o bot
  cria, e uma conta que não foi paga entraria no saldo. Rejeitada.
- **Cadastro de recorrência por texto livre com a IA** ("todo mês pago 1.800 de aluguel"): cabe
  numa fase futura. O comando cobre o caso, sem custo.

## Consequências
- O bot passa a mandar mensagens sem ser chamado. Os horários podem ser trocados no `.env` e os
  resumos podem ser desligados.
- Três tabelas novas e uma coluna em `transactions`, sem mudar nada que já existe.
- Nenhuma dependência nova. O `robfig/cron` sai da lista da ADR 0004.
- O `main.go` ganha o agendador. A limpeza de comprovantes muda de lugar.
- Com o processo parado, os resumos fora da janela se perdem. As recorrências não se perdem, até
  3 por recorrência.
- Os testes do agendador usam um relógio injetado e o banco real, como os demais.
