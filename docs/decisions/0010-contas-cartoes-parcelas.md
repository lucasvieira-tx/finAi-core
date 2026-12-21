# 0010 — Contas, cartão de crédito, faturas e parcelas

- **Status:** Aceita
- **Data:** 2026-12-21
- **Aprovado por:** João Lucas (2026-12-21)

## Contexto
O schema da Fase 1 já tem contas com tipo (`checking`, `wallet`, `savings`, `credit_card`), dia
de fechamento e vencimento, transferências e parcelas (`installment_group_id`, `n`, `total`). Falta
decidir as regras: como a fatura é calculada, como um parcelamento vira lançamentos, como o saldo
trata o cartão e o que a IA recebe para escolher a conta.

## Decisão
**1. Compra no cartão é uma despesa na conta do cartão.** Ela entra nos relatórios de gasto no dia
da compra, como qualquer despesa.

**2. Fatura é calculada, não gravada.** Com fechamento no dia F, a fatura que fecha em F de um mês
reúne as despesas do cartão com data depois do fechamento anterior e até F (inclusive). Ela vence
no próximo dia V depois do fechamento. Dia 29–31 em meses mais curtos vira o último dia do mês.
`/fatura` mostra a fatura atual (aberta), a próxima e o vencimento.

**3. Pagar a fatura é uma transferência** da conta corrente para o cartão (`/pagar nubank` sugere o
valor da fatura fechada). Assim o pagamento não conta como despesa duas vezes.

**4. Parcelamento gera N lançamentos** do mesmo grupo: a parcela k tem a data da compra + (k−1)
meses, então cada uma cai na sua fatura. O valor é dividido em centavos e a sobra vai na
**primeira** parcela (R$ 100 em 3x = 33,34 + 33,33 + 33,33). Confirmar, cancelar ou desfazer age
sobre o grupo; editar ou excluir pergunta "só esta parcela ou esta e as próximas".

**5. Saldo:** o `/saldo` mostra as contas e, separados, os cartões com a fatura aberta. O **total**
soma só as contas (dinheiro disponível); o que está no cartão aparece como "a pagar".
Parcelas futuras continuam fora do saldo até a data delas (como hoje).

**6. Conta no lançamento:** `/gasto 45 ifood @nubank` e, no texto livre, "… no nubank". Para isso
a IA passa a receber também **os nomes das contas** (amplia a ADR 0008 §4: continua sem saldo,
histórico ou dados pessoais). Conta não reconhecida → conta padrão, e o cartão de confirmação
ganha o botão 🏦 Conta.

## Alternativas consideradas
- **Gravar faturas numa tabela própria:** permite marcar "paga" e ajustar juros, mas duplica dados e
  fica inconsistente quando um lançamento é editado. Pode vir depois, se precisar.
- **Parcela como um lançamento só com "N vezes":** simples, mas a fatura de cada mês e o
  orçamento mensal (Fase 7) ficariam errados.
- **Sobra dos centavos na última parcela:** é igual; a primeira é o costume das lojas.

## Consequências
- Sem migration de schema para contas e parcelas (já existe); só queries novas
- Fatura depende de `closing_day`/`due_day` corretos; cartão sem esses dias não é aceito
- Juros, anuidade e estorno parcial ficam fora (lançados à mão, como despesa ou receita)
