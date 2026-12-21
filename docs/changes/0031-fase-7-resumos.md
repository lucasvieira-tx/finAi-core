# 0031 — Resumos automáticos da semana e do mês, e versão 0.8.0

- **Fase:** 7
- **Versão:** 0.8.0
- **Branch:** `feat/f7-resumos`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0015 (§1, §4 e §5)

## O que mudou
- **Resumo semanal**, domingo às `WEEKLY_SUMMARY_AT` (20:00), sobre a semana de segunda a
  domingo. Não usa IA. Mostra:
  - despesas e receitas, com a variação contra a semana anterior;
  - as 3 categorias de despesa com mais gasto;
  - os orçamentos do mês que passaram de 80%;
  - quantos lançamentos estão esperando confirmação;
  - as recorrências dos próximos 7 dias;
  - o botão 📋 Lançamentos da semana, que abre o extrato filtrado **numa mensagem nova** (o resumo
    fica).

  Uma semana sem nenhum lançamento manda só "Semana tranquila", com os pendentes e as
  recorrências, se houver.
- **Resumo mensal**, dia 1 às `MONTHLY_SUMMARY_AT` (09:00): o `/relatorio` do mês anterior
  (texto, 2 gráficos e os insights da IA, se ligada) e, no fim do texto, o fechamento dos
  orçamentos: "🎯 Orçamentos: 3 de 5 dentro do limite", com os que passaram e quanto passaram.
- **Versão 0.8.0** (fecha a Fase 7).

## Por quê
PRD RF-10. ADR 0015 §4.

## Como funciona
- **Jobs** (`cmd/finai/main.go`), registrados no agendador da [0028](0028-fase-7-agendador.md):
  - `weekly_summary`: `scheduler.Weekly(domingo, WEEKLY_SUMMARY_AT, janela)`, com janela até
    segunda às 12h;
  - `monthly_summary`: `scheduler.Monthly(MONTHLY_SUMMARY_AT, janela)`, com janela até o fim do
    dia 3.

  Os dois gravam em `job_runs` antes de rodar: um reinício não manda o resumo de novo, e um
  resumo fora da janela se perde (melhor perder um que mandar dois).
- **`Ledger.WeekSummary`:** a semana é a que termina no último domingo (hoje, se for domingo,
  ou ontem, se o job atrasou até segunda). Usa o `Sum`/`ByCategory` das consultas, `Budgets`
  do mês do domingo, a query nova `CountPending` (um parcelamento conta 1) e `Upcoming` das
  recorrências.
- **`Ledger.CloseBudgets(mês)`:** quantos orçamentos ficaram dentro do limite e quais passaram.
- **Relatório sem conversa:** o envio do `/relatorio` passou a aceitar um `outbox` (`Reply` e
  `SendPhoto`). A conversa (`*Ctx`) e o `notifyBox` (que usa `Dispatcher.Notify`/`NotifyPhoto`)
  implementam a interface, então o resumo mensal reaproveita o mesmo código.
- **Botão `extnovo:<pág>:<filtro>`:** igual ao `extrato:`, mas responde com uma mensagem nova.

| Arquivo | Papel |
|---|---|
| `internal/app/summary.go` | `WeekSummary`, `CloseBudgets` |
| `internal/store/postgres/queries/transactions.sql` | `CountPending` |
| `internal/transport/telegram/summaries.go` | `WeeklySummaryJob`, `MonthlySummaryJob`, textos |
| `internal/transport/telegram/report.go` | `outbox`, `notifyBox`; `send` com texto extra |
| `internal/transport/telegram/ledger.go` | botão `extnovo:` |
| `internal/config/config.go`, `cmd/finai/main.go` | variáveis e jobs (`untilNext` calcula a janela) |

## Como testar
```bash
make test
```
O que os testes cobrem:
- **App:** limites da semana (domingo e segunda de manhã), totais e semana anterior, top 3,
  orçamentos ≥ 80%, pendentes, próximas recorrências e fechamento dos orçamentos.
- **Bot:** semana vazia sem botão; resumo completo; o 📋 manda uma mensagem nova; resumo mensal
  com texto, 2 gráficos, insights e o fechamento.
- **Main:** a janela de cada job.

No Telegram: só no domingo à noite e no dia 1. Para ver antes, ponha o horário poucos minutos
à frente no `.env` (ex.: `WEEKLY_SUMMARY_AT=14:05` num domingo) e reinicie.

## Configuração
| Variável | Padrão | Para quê |
|---|---|---|
| `WEEKLY_SUMMARY_ENABLED` | `true` | Liga o resumo semanal |
| `WEEKLY_SUMMARY_AT` | `20:00` | Horário do resumo de domingo |
| `MONTHLY_SUMMARY_ENABLED` | `true` | Liga o resumo mensal |
| `MONTHLY_SUMMARY_AT` | `09:00` | Horário do resumo do dia 1 |

## Impactos e limitações
- O resumo mensal faz 1 chamada de IA por mês (insights, finalidade `insights`), a mesma do
  `/relatorio`. Com a IA desligada, sai sem os insights.
- Ligar e desligar os resumos é pelo `.env` (não pelo chat).
- **Rollback para 0.7.0:** é seguro. As tabelas `job_runs`, `budgets`, `budget_alerts`,
  `recurrences` e a coluna `transactions.recurrence_id` ficam sem uso. Os lançamentos já
  gerados por recorrências continuam (com `source = 'recurring'`, que a 0.7.0 já aceitava).
