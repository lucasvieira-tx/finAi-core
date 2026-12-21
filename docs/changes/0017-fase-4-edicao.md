# 0017 — Editar e excluir lançamentos (v0.5.0)

- **Fase:** 4
- **Versão:** 0.5.0
- **Branch:** `feat/f4-edicao`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0009, 0010

## O que mudou
- Todo lançamento confirmado (por comando, texto livre, transferência ou pagamento de fatura) tem
  os botões **↩️ Desfazer** e **✏️ Editar**.
- **✏️ Editar** abre o menu: 💰 Valor · 📝 Descrição · 📅 Data (por resposta, ADR 0009) ·
  🏷️ Categoria · 🏦 Conta (por botões) · 🗑️ Excluir (com confirmação) · ✅ Pronto.
- **Parcelas:** antes do menu, o bot pergunta se a mudança vale para **só esta parcela** ou
  **esta e as próximas**.
- **`/extrato`:** linhas numeradas e o botão **✏️ Editar ou excluir**, que mostra um botão por
  linha (✏️ 1 … ✏️ 10).
- Data aceita `hoje`, `ontem`, `anteontem`, `15/12`, `15/12/25` e `15/12/2025`. Sem o ano, vale a
  data mais recente que já passou (`28/12` mandado em janeiro é do ano anterior).
- Descrição: mande `-` para apagar.

## Por quê
PRD RF-03 (editar e excluir qualquer lançamento). Último item do plano da Fase 4.

## Como funciona
- `app.Ledger.Edit(id, following, app.Change{…})`: só os campos preenchidos mudam, numa única
  query (`EditConfirmedTransactions`). Com `following`, vale para as parcelas de número maior do
  mesmo grupo. A data **desloca** todas pela mesma diferença e mantém a hora.
- Lançamento avulso não vai para o futuro (sairia do extrato e do saldo); parcela pode. Datas
  aceitas: de 2000 até 5 anos à frente.
- Trocar a categoria **ensina a regra**, como no lançamento pendente.
- Transferência não tem categoria nem troca de conta pela edição (para isso, exclua e refaça).
- Pendente não se edita por aqui: o cartão de confirmação já tem os botões.
- `DeleteConfirmed(id, following)`: exclusão lógica de uma parcela ou desta em diante. O
  ↩️ Desfazer continua desfazendo a compra inteira.
- No menu, o cartão mostra a parcela (`R$ 300,00 (2/10)`), não o total.

| Arquivo | Papel |
|---|---|
| `internal/app/edit.go` | `Change`, `Edit`, `DeleteConfirmed`, validações e erros |
| `internal/transport/telegram/edit.go` | botões `ed:*`, perguntas `ed_amount`/`ed_desc`/`ed_date`, `parseDay`, escolha no extrato |
| `internal/transport/telegram/freetext.go` | seletor de categoria compartilhado (`categoryRootButtons`/`categoryChildButtons`) |
| `internal/store/postgres/queries/transactions.sql` | `EditConfirmedTransactions`, `SoftDeleteConfirmedTransactions` |

## Como testar
```bash
make test
```
Cobertos: cada campo (com resposta inválida e nova pergunta), HTML escapado, categoria de outro
tipo, regra aprendida, conta arquivada, data futura e antiga, transferência sem categoria/conta,
pendente recusado, botão de lançamento já excluído, parcelas (só esta, esta e as próximas, data
deslocada, exclusão parcial), escolha numerada pelo extrato, `parseDay`.

No Telegram:
```
/gasto 45,90 ifood        → ✏️ Editar → 💰 Valor → (responda) 50
/extrato                   → ✏️ Editar ou excluir → ✏️ 1 → 🗑️ Excluir
/gasto 400 tv 4x @nubank   → ✏️ Editar → Esta e as próximas → 💰 Valor
```

## Configuração
Nenhuma. Sem migration nova nesta branch (a da versão é a `00005`, de `feat/f4-respostas`).

## Impactos e limitações
- Não dá para mudar o número de parcelas nem o tipo (receita ↔ despesa): exclua e lance de novo.
- Mudar a conta de uma parcela para fora do cartão é permitido; a fatura passa a não contá-la.
