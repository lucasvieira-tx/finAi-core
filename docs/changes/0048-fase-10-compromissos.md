# 0048 — Fase 10: aba Compromissos

- **Fase:** 10
- **Versão:** 1.2.0 (planejada)
- **Branch:** `claude/gallant-fermi-a6b7dt` (escopo de `feat/f10-compromissos`)
- **Data:** 2026-12-22
- **ADRs relacionadas:** 0018, 0010, 0015

## O que mudou
Nova aba **Compromissos**, com o que já está comprometido daqui para a frente, de todas as
contas:
- os totais de faturas, parcelas e contas fixas, e quanto isso representa da renda média;
- o **saldo previsto para 30 dias**, com o dia de menor saldo;
- as faturas (fechada a pagar e aberta), com o vencimento;
- as recorrências dos próximos 30 dias;
- as parcelas futuras mês a mês, em 12 meses.

## Por quê
ADR 0018 §3: saber quanto da renda dos próximos meses já tem destino.

## Como funciona
Usa o `app.Dashboard.Commitments` da base (0046):
- `Bills` vem do mesmo cálculo do `/fatura`;
- `FutureInstallments` soma as parcelas confirmadas depois de agora;
- as recorrências avançam pelo `Schedule.OnOrAfter`;
- a projeção parte do saldo de hoje das contas que não são cartão:
  - soma as receitas recorrentes e subtrai as despesas recorrentes fora de cartão;
  - subtrai as faturas no vencimento (a vencida e não paga sai hoje).

Os gráficos largos (projeção, parcelas) usam um `viewBox` maior para o texto não crescer demais
no cartão inteiro.

## Como testar
`go test ./internal/dashboard/ -run Commitments` e `./internal/app/ -run DashboardCommitments`
(com o banco). No painel, a aba Compromissos.

## Configuração
Nenhuma.

## Impactos e limitações
- A projeção é uma estimativa e está escrita assim na página. Ela não prevê os gastos variáveis
  nem a fatura dos meses seguintes.
- Os filtros de conta e categoria não valem nesta aba.
