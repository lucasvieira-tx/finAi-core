# 0029 — Orçamentos por categoria com alertas de 80% e 100%

- **Fase:** 7
- **Versão:** 0.8.0 (em andamento)
- **Branch:** `feat/f7-orcamentos`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0015 (§2)

## O que mudou
- **`/orcamento #categoria valor`:** cria ou troca o limite mensal de uma categoria de despesa.
  - O valor e a `#categoria` podem vir em qualquer ordem.
  - `0` ou `remover` tira o orçamento.
  - A resposta mostra quanto já foi gasto no mês.
  - Uma subcategoria pode ter limite próprio; a raiz soma as subcategorias.
- **`/orcamentos [mês]`:** lista os orçamentos, do mais apertado ao mais folgado.
  - Cada um tem ícone (🟢 abaixo de 80%, 🟡 de 80% a 99%, 🔴 de 100% em diante), %, barra,
    gasto, limite e quanto resta ou quanto passou.
  - No mês atual, a partir do dia 5, aparece o **ritmo**: "📈 No ritmo atual, Alimentação fecha o
    mês em R$ 1.840,00". Só para os orçamentos que vão passar do limite e ainda não passaram.
- **Alertas:**
  - "⚠️ Alimentação chegou a 85% do orçamento: R$ 85,00 de R$ 100,00 (restam R$ 15,00)";
  - "🚨 … estourou o orçamento: … (R$ 5,00 acima)".

  Saem numa mensagem logo depois de:
  - um `/gasto`;
  - o ✅ Confirmar de um lançamento por texto, voz ou foto;
  - uma edição pelo ✏️ Editar.

## Por quê
PRD RF-08. ADR 0015 §2.

## Como funciona
- **Tabelas** (migration `00008`):
  - `budgets` tem um limite por categoria (`UNIQUE`), válido todo mês até ser trocado;
  - `budget_alerts (budget_id, month, level)` garante cada nível uma vez por mês.
- **Gasto do mês:** é o `Ledger.Sum` do `/gastos`. Contam as despesas confirmadas e já
  ocorridas, a raiz com as subcategorias, e cada parcela no mês dela.
- **`Ledger.BudgetAlerts(id)`:** relê o lançamento e só considera despesa confirmada, com
  categoria e no mês atual.
  - Verifica o orçamento da categoria e o da categoria-mãe.
  - Grava o nível com `INSERT … ON CONFLICT DO NOTHING`.
  - Ao chegar a 100%, o de 80% também fica marcado, para não chegar depois.
  - Uma falha nos alertas só vai para o log: o lançamento já está gravado.
- **Ritmo:** gasto × dias do mês ÷ dia de hoje, em centavos.
- **Categoria arquivada:** o orçamento some da lista e para de alertar. O registro fica no banco,
  e desarquivar a categoria (se um dia existir) traria o orçamento de volta.

| Arquivo | Papel |
|---|---|
| `migrations/00008_orcamentos.sql` | `budgets`, `budget_alerts` |
| `internal/store/postgres/queries/budgets.sql` | upsert, remoção, lista, registro do alerta |
| `internal/app/budgets.go` | `SetBudget`, `Budgets`, `BudgetAlerts` |
| `internal/transport/telegram/budgets.go` | `/orcamento`, `/orcamentos`, texto dos alertas |
| `internal/transport/telegram/ledger.go`, `freetext.go`, `edit.go` | alertas depois de confirmar e editar |

## Como testar
```bash
make test
```
O que os testes cobrem:
- **App:**
  - erros de categoria e remoção sem orçamento;
  - 70% sem alerta, 85% com alerta de 80%, e o 80% não se repete;
  - subcategoria com limite próprio junto com a raiz;
  - pular direto para 100%;
  - receita, mês passado e categoria sem orçamento não alertam;
  - ordem da lista;
  - ritmo só no mês atual;
  - remover.
- **Bot:**
  - comandos e erros;
  - alerta depois do `/gasto`;
  - alerta depois do ✅ do texto livre;
  - alerta depois de editar o valor;
  - texto da lista.

No Telegram: `/orcamento #alimentacao 1500`, alguns `/gasto` e `/orcamentos`.

## Configuração
Nenhuma.

## Impactos e limitações
- Mudar o limite no meio do mês não reenvia alertas que já foram enviados naquele mês.
- Excluir ou desfazer um lançamento não "desfaz" o alerta. Se o gasto cair e subir de novo, o
  alerta não se repete no mês (ADR 0015).
- **Rollback para 0.7.0:** é seguro. As tabelas ficam sem uso.
