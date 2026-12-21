# 0026 — /exportar em CSV e PDF (v0.7.0)

- **Fase:** 6
- **Versão:** 0.7.0
- **Branch:** `feat/f6-exportar`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0013 (§6), 0014

## O que mudou
- **`/exportar [período] [csv|pdf]`**: o arquivo chega como documento no chat.
  - O período padrão é o mês atual e o formato padrão é `csv`.
  - O formato pode vir no começo ou no fim (`/exportar pdf mês passado` ou
    `/exportar mês passado pdf`).
  - Também aceita os filtros do `/gastos`: `#categoria`, `@conta` e texto.
  - A legenda mostra o período, a quantidade de lançamentos e os filtros.
  - O nome do arquivo tem o primeiro e o último dia: `finai_2026-12-01_2026-12-21.csv`.
- **CSV no formato do Excel brasileiro:**
  - UTF-8 com BOM, separador `;`, decimal com vírgula e sem separador de milhar;
  - datas `dd/mm/aaaa hh:mm` no fuso do app;
  - colunas `id;data;tipo;valor;descricao;categoria;subcategoria;conta;conta_destino;parcela;origem;comprovante`.

  Detalhes:
  - o tipo é `despesa`, `receita` ou `transferencia`;
  - o valor é sempre positivo, como no banco: o sinal vem do tipo;
  - a parcela sai como `2 de 10`, porque `2/10` viraria uma data no Excel;
  - a origem é `comando`, `texto`, `audio` ou `foto`;
  - o comprovante é `sim` ou vazio.

  **Proteção contra fórmulas:** uma célula que começa com `=`, `+`, `-`, `@`, tab ou CR ganha um
  `'` na frente.
- **PDF (A4):**
  - cabeçalho com o período, os filtros e a data em que foi gerado;
  - resumo com receitas, despesas, saldo e as categorias de despesa com a %;
  - os dois gráficos do relatório: despesas por categoria do período e receitas × despesas nos 6
    meses até o fim do período;
  - a tabela de lançamentos (data, descrição, categoria ou "→ destino", conta e valor com sinal),
    com o cabeçalho repetido a cada página e "página N de M" no rodapé.
  - O PDF vai até **2.000 linhas**. Acima disso, o bot pede um período menor ou o CSV.
- **Versão 0.7.0**, fechando a Fase 6.

## Por quê
PRD RF-10 (exportação). ADR 0013 §6 e ADR 0014.

## Como funciona
- **`Ledger.ExportRows(filtro, limite)`** (`app/export.go`):
  - lê a query nova `ListExportRows`, com as mesmas regras do extrato filtrado (só confirmados e
    já ocorridos), do mais antigo ao mais novo e com a origem;
  - traz uma linha a mais para saber se passou do limite;
  - o CSV tem uma trava de memória de 100.000 linhas. Com o período de até 2 anos, ela não deve
    ser atingida.
- **`Ledger.MonthlyTotals`:** os 6 meses do gráfico de evolução.
- **`report.CSV`, `report.PDF`, `report.SafeCell` e `report.Decimal`:** recebem as linhas e os
  totais prontos.
  - O PDF usa o `codeberg.org/go-pdf/fpdf` com as fontes Go (`gofont`) embutidas, como manda a
    ADR 0014. Não há arquivo de fonte na imagem.
  - Os gráficos são os PNG do `/relatorio`.
- **`Client.SendDocument`:** envia o arquivo pelo `InputFileUpload` da biblioteca. Um erro vira
  `ErrSendDocument`, sem o texto da biblioteca.
- **Log:** só o formato, o número de dias e o número de linhas (ADR 0013 §7).

| Arquivo | Papel |
|---|---|
| `internal/store/postgres/queries/reports.sql` | `ListExportRows` |
| `internal/app/export.go` | `ExportRows`, `MonthlyTotals`, limites |
| `internal/report/csv.go` | CSV do Excel brasileiro, proteção contra fórmulas |
| `internal/report/pdf.go` | PDF com resumo, gráficos e tabela paginada |
| `internal/transport/telegram/export.go` | `/exportar`, `Document`, `SendDocument` |

## Como testar
```bash
make test
```
O que os testes cobrem:
- **CSV:**
  - BOM e cabeçalho;
  - aspas e `;` na descrição;
  - fórmulas neutralizadas;
  - transferência;
  - parcela;
  - origem;
  - comprovante;
  - valores.
- **PDF:**
  - 2.000 linhas com 2 gráficos geram um PDF válido;
  - um PDF vazio também é gerado.
- **App:**
  - ordem e limite com `more`;
  - origem;
  - os 6 meses.
- **Bot:**
  - nada a exportar;
  - nome e legenda do arquivo;
  - CSV com a fórmula neutralizada;
  - PDF com filtro e o formato no começo;
  - período longo demais;
  - `splitFormat`.

No Telegram: `/exportar`, `/exportar mês passado pdf` e `/exportar 2026 csv`. Abra o CSV no Excel
ou no Google Planilhas.

## Configuração
Nenhuma. Não há migration nova na 0.7.0.

## Impactos e limitações
- **Dependências:** `codeberg.org/go-pdf/fpdf` v0.11.1 e `golang.org/x/image` passam a ser
  diretas. Elas já vinham com o `gonum/plot`.
- **Tamanho:** um PDF com 2.000 linhas tem cerca de 50 páginas e 200 KB.
- **Rollback para 0.6.0:** é seguro. A 0.7.0 não tem migration.
- **Não conferido:** a abertura do CSV no Excel real e o envio de arquivos na API real do Telegram
  ainda não foram conferidos (ficam para a VPS).
