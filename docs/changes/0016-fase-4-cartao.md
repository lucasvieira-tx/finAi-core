# 0016 — Fatura do cartão, pagamento e parcelamento

- **Fase:** 4
- **Versão:** 0.5.0 (em andamento)
- **Branch:** `feat/f4-cartao`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0010

## O que mudou
- **Parcelamento:** `/gasto 3000 tv 10x @nubank` ou, no texto livre, "tv 3000 em 10x no nubank"
  (a IA também entende "10x de 300"). O cartão mostra **R$ 3.000,00 em 10x de R$ 300,00** e em
  qual fatura cai a 1ª parcela. Confirmar, cancelar, trocar categoria/conta e ↩️ Desfazer agem
  em **todas** as parcelas.
- **`/fatura [cartão]`:** para cada cartão, a fatura fechada (com vencimento), a aberta, a próxima
  (onde já caem parcelas) e quanto falta pagar do que já fechou. Botão 💸 Pagar quando há valor.
- **`/pagar [cartão] [valor] [@origem]`:** sem valor, usa o que falta da fatura fechada; sem
  origem, a conta padrão. Pede confirmação; o pagamento é uma transferência para o cartão
  ("Pagamento da fatura") e tem ↩️ Desfazer. Com vários cartões e sem nome, pergunta qual.
- Compras no cartão mostram "💳 Cai na fatura que fecha 05/01".
- O extrato mostra a parcela: `R$ 300,00 · Eletrônicos (1/10) — tv`.

## Por quê
PRD RF-05 (cartão: fatura, vencimento, parcelas). Plano da Fase 4; regras na ADR 0010.

## Como funciona
- **Parcelas** (ADR 0010 §3): N lançamentos com o mesmo `installment_group_id`, um por mês a
  partir da data da compra (dia ajustado ao fim do mês: 31/01 → 28/02). Os centavos que sobram
  da divisão vão na 1ª (`app.SplitInstallments`). De 2 a 48 vezes, só despesas.
- Parcelas com data futura **não aparecem** no extrato nem no saldo até chegar o dia; contam na
  fatura do mês delas (`/fatura` → Próxima).
- **Fatura** (ADR 0010 §2): o dia de fechamento entra na fatura que fecha; a compra do dia
  seguinte vai para a próxima. O vencimento é o próximo dia V depois do fechamento. Dias além do
  fim do mês viram o último dia (fecha 31 → fecha 28/02 em fevereiro).
- **A pagar** = dívida do cartão até agora − compras da fatura aberta (nunca negativo). Pagar
  antes, ou mais, abate da próxima, como no banco.
- Queries de confirmar/cancelar/excluir/trocar categoria e conta passaram a valer para o grupo
  (`id = X OR installment_group_id = grupo de X`); um lançamento sem grupo continua igual.

| Arquivo | Papel |
|---|---|
| `internal/app/cards.go` | `SplitInstallments`, `addInstallments`, `Account.BillFor`, `Ledger.Bills`, `PayBill` |
| `internal/app/ledger.go` | `AddInput.Installments`, campos de parcela no `TxView`, `SetLocation` |
| `internal/app/freetext.go` | campos `installments` e `amount_per_installment` no schema da IA |
| `internal/store/postgres/accounts.go` | `CreateInstallments` (todas as parcelas numa transação) |
| `internal/store/postgres/queries/transactions.sql` | `CreateInstallment`, `CardPeriodTotal`, updates por grupo |
| `internal/transport/telegram/cards.go` | `/fatura`, `/pagar`, botões `pay:*` |

## Como testar
```bash
make test
```
Cobertos: divisão em parcelas (sobra na 1ª), datas com fim de mês, fatura fechada/aberta/próxima
com fechamento no dia, vencimento no mês seguinte, valor a pagar com pagamento parcial e
antecipado, regras (receita, 1x, 49x, valor menor que N), parcelas pela IA (total ou por parcela),
`10x` no `/gasto`, extrato `(1/10)`, desfazer o grupo, `/fatura`, `/pagar` com e sem valor,
escolha do cartão e conta de origem.

No Telegram:
```
/gasto 3000 tv 10x @nubank
comprei um celular de 2400 em 12x no nubank
/fatura
/pagar nubank
```

## Configuração
Nenhuma (sem migration nova: `installment_*` já existiam desde a Fase 1).

## Impactos e limitações
- Não há juros nem IOF: as parcelas somam exatamente o total.
- Editar uma parcela só ("só esta ou as próximas") vem no `feat/f4-edicao`.
- O limite do cartão não é controlado.
