# 0030 — Recorrências: contas fixas que chegam para confirmar no dia

- **Fase:** 7
- **Versão:** 0.8.0 (em andamento)
- **Branch:** `feat/f7-recorrencias`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0015 (§1 e §3)

## O que mudou
- **`/recorrente [receita] valor descrição [#categoria] [@conta] [quando]`:** cadastra um
  lançamento que se repete.
  - Quando: `todo dia 5` (ou `dia 5`), `todo mês`/`mensal` (dia de hoje), `toda segunda` … `todo
    domingo` (com ou sem `-feira`), `toda semana`/`semanal` (dia da semana de hoje), `todo ano
    15/03`, `anual` (data de hoje). Sem nada, vale todo mês no dia de hoje.
  - `#categoria` e `@conta` podem vir em qualquer lugar; a regra fica no fim do resto.
  - Sem `#categoria`, vale a regra aprendida para a descrição ou "Outros".
  - A primeira ocorrência é a partir de amanhã.
  - Parcelas (`10x`) não valem em recorrência.
- **`/recorrentes`:** lista as recorrências pela próxima data, com ⏸️ pausar / ▶️ retomar e 🗑️
  excluir (com confirmação; os lançamentos já gerados ficam).
- **No dia, às `RECURRING_AT` (08:00):** o bot cria o lançamento **pendente** e manda o cartão:
  - "🔁 **Vence hoje. Foi pago?**" (receita: "Cai hoje. Recebeu?"; atrasada: "Venceu em 11/06");
  - ✅ Confirmar · 🏷️ Categoria · 🏦 Conta · ❌ Não desta vez.

  Confirmar entra no saldo e dispara os alertas de orçamento. "Não desta vez" cancela só esse
  lançamento; a recorrência continua.
- **Bot parado:** ao voltar, cada recorrência recupera até 3 ocorrências perdidas, cada uma com a
  própria data. As mais antigas são puladas, com o aviso "⏭️ aluguel: 2 ocorrência(s) mais
  antiga(s) ficaram de fora".

## Por quê
PRD RF-09. ADR 0015 §3.

## Como funciona
- **Tabelas** (migration `00009`): `recurrences` guarda o modelo do lançamento (tipo, valor,
  descrição, categoria, conta) e a regra em colunas (`frequency`, `day`, `month`, `next_on`),
  com uma `CHECK` por frequência. `transactions.recurrence_id` liga o lançamento gerado.
- **Regra:** `app.Schedule.OnOrAfter(dia)` dá a primeira ocorrência no dia ou depois. Dia 31 em
  mês curto cai no último dia; 29/02 cai em 28/02 nos anos comuns.
- **Job `recurrences`** (`Daily(RECURRING_AT)`, sem gravar em `job_runs`): a cada minuto depois
  do horário, `Ledger.RunRecurrences` busca as recorrências ativas com `next_on` até hoje.
  - Em **uma transação** (`postgres.Store.RunRecurrence`), avança `next_on` só se ele ainda for
    o lido (`AdvanceRecurrence … WHERE next_on = from_on`) e cria os pendentes
    (`source = 'recurring'`). Rodar de novo, ou dois processos juntos, não duplica; uma falha
    desfaz tudo e é tentada no minuto seguinte.
  - Horário do lançamento: 12:00 do dia da ocorrência, ou agora, se ainda não deu meio-dia.
  - Categoria arquivada: usa a regra aprendida ou "Outros". Conta arquivada: a conta padrão.
  - Uma recorrência com erro não impede as outras (`errors.Join`).
- **Cartão:** é o mesmo do texto livre (`pendingReply`). Para `source = 'recurring'`, o título e o
  botão de cancelar mudam. Os botões `lanc:` continuam os mesmos, então categoria, conta e
  confirmar funcionam igual.
- **Pausar/retomar:** pausada não gera nada; ao retomar, a próxima é a partir de amanhã (o que
  venceu durante a pausa não é gerado).

| Arquivo | Papel |
|---|---|
| `migrations/00009_recorrencias.sql` | `recurrences`, `transactions.recurrence_id` |
| `internal/store/postgres/queries/recurrences.sql` | CRUD, avanço com trava, lançamento gerado |
| `internal/store/postgres/recurrences.go` | `RunRecurrence` numa transação |
| `internal/app/recurrences.go` | `Schedule`, `ParseSchedule`, CRUD, `RunRecurrences`, `Upcoming` |
| `internal/transport/telegram/recurrences.go` | `/recorrente`, `/recorrentes`, botões `rec:`, `RecurringJob` |
| `internal/transport/telegram/freetext.go` | título e "Não desta vez" no cartão de recorrência |
| `internal/config/config.go`, `cmd/finai/main.go` | `RECURRING_AT` e o job |

## Como testar
```bash
make test
```
O que os testes cobrem:
- **App:**
  - `OnOrAfter` (fim de mês, semana, 29/02);
  - `ParseSchedule` (todas as formas e as inválidas);
  - criar (primeira data a partir de amanhã), gerar no dia, não duplicar;
  - pausar, retomar e excluir;
  - recuperar 3 de 5 com 2 puladas, categoria arquivada vira "Outros";
  - `Upcoming`.
- **Store:** a segunda execução com a mesma data não cria nada; uma falha desfaz o avanço; a
  `CHECK` da regra.
- **Bot:**
  - argumentos e erros do `/recorrente`;
  - lista, pausar, retomar, excluir com confirmação e botão velho;
  - job: nada antes do dia, cartão no dia, sem duplicar, ✅ com alerta de orçamento, recuperação
    com aviso e cartões "Venceu em", "Não desta vez".

No Telegram: `/recorrente 30 academia` (cai no mês que vem) e `/recorrentes`.

## Configuração
| Variável | Padrão | Para quê |
|---|---|---|
| `RECURRING_AT` | `08:00` | Horário (no fuso) em que as recorrências do dia chegam |

## Impactos e limitações
- Se o envio do cartão falhar (Telegram fora) depois de o pendente ser criado, o cartão não é
  reenviado: o erro vai para o log, e o pendente fica fora do saldo até ser confirmado.
- Mudar o valor de uma recorrência ainda não existe: exclua e cadastre de novo.
- **Rollback para 0.7.0:** é seguro. A tabela e a coluna nova ficam sem uso.
