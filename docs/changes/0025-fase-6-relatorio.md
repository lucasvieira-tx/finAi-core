# 0025 — /relatorio do mês com gráficos e insights

- **Fase:** 6
- **Versão:** 0.7.0 (em andamento)
- **Branch:** `feat/f6-relatorio`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0013 (§5), 0014

## O que mudou
- **`/relatorio [mês]`**: sem argumento, é o mês atual. Também aceita `mês passado`,
  `novembro`, `11/2025` etc. Um período que não é um mês (`7d`, `01/12 a 15/12`) recebe uma
  mensagem com exemplos. O relatório chega em três mensagens:
  1. **Texto:**
     - receitas, despesas e saldo, com a variação contra o mês anterior. No mês em andamento, a
       comparação é com o mesmo trecho do mês anterior, e isso aparece escrito;
     - despesas por categoria (até 8) com a % do total e a variação. "nova" quando a categoria
       não teve gasto no período anterior;
     - os 3 maiores gastos (valor, descrição, categoria e dia);
     - as faturas de cartão que fecharam no mês (total, fechamento e vencimento);
     - 💡 Insights: de 3 a 5 frases da IA.
  2. **Gráfico de despesas por categoria**, em barras horizontais, com o valor em cada barra. As
     8 maiores aparecem; o resto soma em "Outras".
  3. **Gráfico de receitas × despesas** dos últimos 6 meses.
- **Botão 📊 Relatório** no `/gastos` e no `/receitas` quando o período é um mês e não há filtro.
- **`/uso`** mostra a finalidade nova como "relatórios".

## Por quê
PRD RF-10 (relatório) e a seção "Onde a IA entra", item 6 (insights). ADR 0013 §5 e ADR 0014.

## Como funciona
- **`Ledger.Report(ctx, mês)`** (`app/report.go`) devolve só agregados:
  - totais de receita e despesa do mês e do período anterior;
  - categorias de despesa (pela raiz) com o valor do período anterior e a média dos 3 meses
    inteiros anteriores;
  - os 3 maiores gastos (query `ListLargestExpenses`);
  - 6 meses de receitas e despesas (query `SumByMonth`, agrupada no fuso do app);
  - as faturas dos cartões cujo fechamento cai no mês, já passado.

  Valem as regras das consultas: só confirmados e já ocorridos. Transferências ficam de fora.
- **`app.Insights`:** uma chamada à IA com a finalidade `insights`, que conta no teto mensal.
  - **A IA recebe** o mês (e se ele é parcial), os totais e, por categoria, o nome, o total, a
    média dos 3 meses e a variação.
  - **A IA não recebe** descrições, contas nem lançamentos (há teste que confere).
  - **Validação:** espaços e quebras são limpos, frases vazias saem, frases acima de 160
    caracteres são cortadas numa palavra com "…" e ficam no máximo 5. O texto é escapado no
    HTML.
  - **Sem a IA** (desligada, teto atingido, falha ou nenhuma frase válida), o relatório sai igual
    com um aviso curto no lugar dos insights.
  - **Mês sem lançamentos:** a IA não é chamada.
- **`internal/report`** (ADR 0014): `CategoryChart` e `MonthsChart` com o `gonum/plot`.
  - PNG de 1200 × 750 px a 150 DPI, com cerca de 40 a 70 KB.
  - Eixo em reais ("R$ 1,5 mil"). A conversão de centavos para `float64` existe só para
    desenhar.
  - Sem dados, o gráfico devolve `ErrNoData` e não é enviado. Um gráfico que falha é logado (sem
    valores) e o resto continua.
- **`app.ParseMonth`** e **`Period.IsMonth`**: um mês inteiro, ou o atual até hoje.
- **Botão:** `rel:aamm` (8 bytes).

| Arquivo | Papel |
|---|---|
| `internal/store/postgres/queries/reports.sql` | `SumByMonth`, `ListLargestExpenses` |
| `internal/app/report.go` | `Report`, `Ledger.Report`, `Insights`, `PercentChange` |
| `internal/app/period.go` | `ParseMonth`, `IsMonth`, `ErrNotAMonth` |
| `internal/report/chart.go` | gráficos em PNG (cores e tamanhos num só lugar) |
| `internal/transport/telegram/report.go` | `/relatorio`, botão `rel:`, texto do relatório |
| `internal/ai/client.go` | `PurposeInsights` |

## Como testar
```bash
make test
```
O que os testes cobrem:
- **App (com banco):**
  - totais, categorias com o anterior e a média de 3 meses;
  - maiores gastos com a categoria-mãe;
  - 6 meses (o que tem mais de 6 meses fica de fora);
  - fatura que fechou no mês;
  - mês atual parcial;
  - `ParseMonth`.
- **Insights:**
  - a IA não recebe descrições nem contas;
  - formato da entrada;
  - limpeza, corte com "…" e limite de 5 frases;
  - nenhuma frase válida;
  - erro da IA.
- **Gráficos:**
  - PNG válido de 1200 × 750;
  - 10 categorias viram 8 barras;
  - uma barra só;
  - sem dados (`ErrNoData`);
  - rótulos do eixo.
- **Bot:**
  - mês vazio sem IA nem gráficos;
  - períodos que não são mês;
  - texto completo com HTML escapado e 2 gráficos;
  - aviso do teto da IA;
  - botão no `/gastos` (e ausente com filtro);
  - clique e botões inválidos.

No Telegram: `/relatorio`, `/relatorio mês passado` e o botão 📊 do `/gastos`.

## Configuração
Nenhuma. Os insights usam o modelo e o teto da IA que já existem.

## Impactos e limitações
- **Dependência nova:** `gonum.org/v1/plot` v0.17.0 (ADR 0014). O binário foi de cerca de 32 MB
  para 38 MB.
- **Custo:** os insights são 1 chamada por `/relatorio`, com entrada de cerca de 300 a 600 tokens
  e saída de até 500.
- O botão 📊 só aparece no `/gastos` e no `/receitas` sem filtros. O relatório é sempre do mês
  inteiro.
- A qualidade dos insights na API real ainda não foi conferida (fica para a VPS).
- O resumo automático mensal (enviar o relatório sozinho no dia 1) fica para a Fase 7, junto com
  o agendador.
