# 0043 — Fase 9: transferências, saldo e fatura na importação

- **Fase:** 9
- **Versão:** 1.1.0 (não lançada)
- **Branch:** `claude/gallant-fermi-a6b7dt` (escopo de `feat/f9-contas`)
- **Data:** 2026-12-22
- **ADRs relacionadas:** 0017 §7 e §8

## O que mudou
- **🔄 Transferências entre suas contas.** O resumo da importação pendente avisa quantas linhas
  parecem transferência e abre a lista. Uma linha é sugerida quando:
  - já existe, em outra conta, um lançamento confirmado do tipo oposto, de mesmo valor, até
    2 dias antes ou depois ("mesmo valor em Nubank"). Ao aceitar, esse lançamento é
    **reaproveitado**: ele sai quando a importação é confirmada e volta se ela for desfeita;
  - a descrição tem o seu nome (`IMPORT_OWNER_NAMES`) ou "mesma titularidade" / "entre contas".
    Nesse caso você escolhe a outra conta;
  - é um pagamento de fatura e existe um cartão. Com um cartão só, ele já vem sugerido.

  **🔄 n** aceita (ou pergunta a conta), **🔄 Aceitar as N com conta** aceita de uma vez, e
  **↩️ n** volta a linha a ser despesa ou receita.
- **Transferência que já está no bot**, feita com `/transferir`, `/pagar` ou em outra importação,
  com o mesmo valor, até 2 dias de distância e saindo ou chegando nesta conta: a linha fica de
  fora como repetida, e dá para incluí-la de volta pelo 🔁.
- **💰 Saldo final.**
  - A IA devolve o saldo final do extrato, e o código confere que a linha fala de "saldo" e tem
    o valor escrito.
  - O resumo mostra esse saldo. Depois do ✅, o bot compara com o saldo do bot no fim daquele dia
    e oferece **💰 Ajustar o saldo inicial** (saldo inicial + diferença) ou **Agora não**.
  - Em cartão, isso não aparece.
- **Fatura do cartão.**
  - A IA devolve a parcela ("3/10"), e o código confere que ela está escrita na linha.
  - Da 2ª parcela em diante, uma data anterior ao começo da fatura vai para o começo da fatura.
    A fatura é a do dia mais recente das compras à vista, pelo dia de fechamento do cartão.
  - Estornos são receita no cartão, e "pagamento recebido" é pulado, como o prompt já dizia
    desde a 0041.

## Por quê
É o item 7 e o 8 da ADR 0017: com várias contas importadas, o mesmo dinheiro não pode contar
duas vezes, e o `/saldo` tem que bater com o do banco.

## Como funciona
- **Migration 00010** foi editada, porque ainda não está na `main`:
  - `imports.closing_balance_cents`/`closing_balance_on`;
  - `transactions.import_merge_id`, que guarda o lançamento reaproveitado.
- **Queries:**
  - `ImportTransferCandidates` e `ImportTransferCounterparts` (uma consulta só, ordenada pela
    distância; o código escolhe o mais próximo ainda não usado);
  - `ImportTransfers`, `MakeImportTransfer`, `RevertImportTransfer`;
  - `DeleteMergedTransactions` (no confirmar) e `RestoreMergedTransactions` (no desfazer);
  - `FindExistingTransfers` e `AccountBalanceAt`.
  - Mudaram: `ExistingImportLineHashes` agora olha `transfer_account_id` (uma receita que virou
    transferência mora na outra conta), e `ImportCategoryGroups` deixa as transferências de
    fora da revisão.
- **Transferência:** numa despesa, sai do extrato para a outra conta; numa receita, sai da outra
  conta para o extrato. Sem categoria. O lado reaproveitado precisa ser confirmado, sem
  parcelamento e não usado por outra importação.
- **App** (`app/imports_accounts.go`):
  - `Transfers`, `AcceptTransfer`, `AcceptTransfers`, `RevertTransfer` (a categoria volta pela
    regra aprendida ou Outros);
  - `BalanceCheck`, `AdjustBalance`;
  - `parcelIn`, `shiftParcels`, `closingFrom`.
  - `ImportSummary` ganhou `Transfers`, `TransferCts`, `TransferHints`, `Closing` e `ClosingOn`.
- **Bot** (`telegram/imports_accounts.go`): botões `imp:tr`, `tra`, `trp`, `trall`, `trr`,
  `bal`, `nobal`. O ✅ mostra a comparação do saldo.
- *Diferença da ADR:* a IA não marca `own_transfer`. Quem detecta é o código (outro lado, seu
  nome, "mesma titularidade", pagamento de fatura), e você confirma.

## Como testar
```bash
make test
```
- `internal/app/imports_accounts_test.go` cobre:
  - TED com o outro lado à mão na Nubank (reaproveitado), Pix com seu nome (escolher a conta),
    pagamento de fatura (cartão sugerido) e `/transferir` já feito (fica de fora);
  - aceitar todas, escolher a conta, recusar a mesma conta, desfazer;
  - saldos depois de confirmar e de desfazer;
  - comparar e ajustar o saldo;
  - saldo final inventado (recusado), negativo e ausente;
  - fatura: parcela 4/10 movida para o começo da fatura, parcela não escrita mantida, estorno,
    saldo de fatura ignorado.
- `internal/transport/telegram/imports_accounts_test.go` cobre o fluxo no bot: sugestões,
  aceitar, escolher a conta, desfazer, resumo, ✅ com o saldo, 💰 ajustar, `/saldo` e
  ajustar de novo.

A migration foi conferida subindo, descendo e subindo de novo.

## Configuração
Nenhuma variável nova. `IMPORT_OWNER_NAMES` agora também ajuda a achar transferências.

## Impactos e limitações
- O ajuste do saldo inicial não é desfeito pelo ↩️ da importação. O aviso do ↩️ diz isso; ajuste
  em `/contas`.
- O nome do banco logo depois de "TRANSF" pode virar `[pessoa]` na máscara. Não vaza nada, mas a
  IA não vê para qual banco foi; o código acha o outro lado pelo valor e pela data.
- Duas transferências de mesmo valor no mesmo período podem trocar de par entre si. O saldo das
  contas fica certo do mesmo jeito.
- As sugestões de transferência são calculadas a cada abertura do resumo (uma consulta). Elas não
  dependem da memória, então sobrevivem a um reinício.
