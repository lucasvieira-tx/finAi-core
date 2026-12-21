# 0028 — Agendador próprio (`internal/scheduler`)

- **Fase:** 7
- **Versão:** 0.8.0 (em andamento)
- **Branch:** `feat/f7-agendador`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0004, 0015 (§1)

## O que mudou
- **Pacote `internal/scheduler`:** verifica os jobs ao subir o app e depois a cada minuto. É a
  base das recorrências e dos resumos automáticos dos próximos branches.
- **Tabela `job_runs`** (migration `00007`): guarda o período de cada job que já rodou. Um
  reinício não repete um resumo, e um período perdido com o bot parado roda quando ele volta,
  dentro da janela do job.
- **`Dispatcher.Notify` e `NotifyPhoto`:** enviam mensagem e imagem ao dono sem que ele tenha
  pedido. Vão sempre para o chat do `TELEGRAM_ALLOWED_USER_ID`.
- **Limpeza diária dos comprovantes excluídos** (ADR 0012): era um laço solto no `main.go` e
  virou o job `purge_attachments`, às 03:00.
- **`SCHEDULER_ENABLED`** (padrão `true`): `false` desliga todos os jobs.

## Por quê
ADR 0015 §1. As recorrências e os resumos precisam que o bot fale sozinho, sem repetir nada
depois de um reinício e recuperando o que ficou para trás.

## Como funciona
- **`Job`:** cada job tem `Name`, `Due(now) → período` e `Run`.
  - `Due` devolve `""` quando não é hora, ou a chave do período: `2026-12-21`, `2026-W51` ou
    `2026-12`.
  - Antes de rodar, o agendador faz `INSERT … ON CONFLICT DO NOTHING` em `job_runs`. Só roda
    quem inseriu, ou seja, no máximo uma vez por período.
  - Um job com `Unclaimed` roda a cada verificação, sem a tabela. Serve para jobs que guardam o
    próprio estado no banco, como as recorrências.
- **Horários:**
  - `Daily(at)`: a partir do horário, uma vez por dia;
  - `Weekly(dia, at, janela)`: no dia da semana, até a janela depois;
  - `Monthly(at, janela)`: no dia 1, até a janela depois.

  Todos usam o `APP_TIMEZONE`.
- **`Clock`:** lê horários `HH:MM` das variáveis de ambiente (usado nos próximos branches).
- **Falhas:**
  - um job que falha, ou entra em pânico, não derruba o bot nem os outros jobs;
  - o erro vai para o log, sem valores;
  - com o banco fora, só os jobs `Unclaimed` tentam rodar.

| Arquivo | Papel |
|---|---|
| `migrations/00007_agendador.sql` | `job_runs` |
| `internal/store/postgres/queries/jobs.sql` | `ClaimJobRun` |
| `internal/scheduler/scheduler.go` | `Scheduler`, `Job`, `Daily`/`Weekly`/`Monthly`, `Clock` |
| `internal/transport/telegram/dispatcher.go` | `Notify`, `NotifyPhoto` |
| `cmd/finai/main.go` | monta o agendador e o job de limpeza |

## Como testar
```bash
make test
```
O que os testes cobrem:
- **Agendador:**
  - não repete no mesmo período, roda de novo no período seguinte;
  - um job que entra em pânico não para os outros;
  - com o banco fora, só roda o job `Unclaimed`.
- **Horários:**
  - antes do horário, na hora e com atraso;
  - fora da janela;
  - semana na virada do ano;
  - fuso.
- **`Clock`:** horários válidos e inválidos.
- **Banco:** `ClaimJobRun` uma vez por período.
- **Bot:** `Notify` vai para o chat do dono.

## Configuração
`SCHEDULER_ENABLED=true` (opcional), no `.env.example` e no `deploy/.env.example`.

## Impactos e limitações
- **Limpeza de comprovantes:** passa a rodar uma vez por dia a partir das 03:00. Antes rodava ao
  subir e a cada 24h.
- **Rollback para 0.7.0:** é seguro. A tabela `job_runs` fica sem uso.
