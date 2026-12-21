# 0014 — Gráficos com gonum/plot e PDF com go-pdf/fpdf

- **Status:** Aceita
- **Data:** 2026-12-21
- **Aprovado por:** João Lucas (2026-12-21)

## Contexto
O `/relatorio` envia gráficos em PNG e o `/exportar pdf` envia um PDF (ADR 0013). A ADR 0004
deixou as duas escolhas para a Fase 6: para gráficos, as candidatas eram `go-chart` e
`gonum/plot`; para PDF, ficou "a decidir".

Requisitos:
- Go puro (o build é `CGO_ENABLED=0`);
- acentos do português nos dois formatos;
- biblioteca mantida e com licença permissiva;
- nada para instalar na imagem Docker (fontes embutidas no binário).

Verificado em 2026-12-21 (versões em `proxy.golang.org`), com um protótipo que gerou o PNG e o
PDF com "Educação", "São Paulo" e "R$ 1.234,56":

| Biblioteca | Versão | Última versão | Licença | Observação |
|---|---|---|---|---|
| `gonum.org/v1/plot` | v0.17.0 | set/2025 | BSD-3 | mantida pelo projeto Gonum; barras, linhas, eixos e PNG em Go puro |
| `github.com/wcharczuk/go-chart/v2` | v2.1.2 | ago/2024 | MIT | parada desde 2024; depende de `golang/freetype` (parado desde 2017) |
| `codeberg.org/go-pdf/fpdf` | v0.12.0 | mai/2026 | MIT | continuação do `gofpdf`; fontes TTF em UTF-8. **O `gonum/plot` já depende dela** (v0.11.1) |
| `github.com/signintech/gopdf` | v0.40.0 | dez/2026 | MIT | ativa, mas seria mais uma dependência |
| `github.com/johnfercher/maroto/v2` | v2.4.4 | out/2026 | MIT | layout em grade sobre o fpdf; mais do que o necessário |

## Decisão
1. **Gráficos: `gonum.org/v1/plot`.**
   - Barras horizontais (`plotter.BarChart`) para as categorias e barras agrupadas para os 6
     meses.
   - Saída em PNG pelo `vg/vgimg`, a 150 DPI, com cerca de 1200 × 750 px. Um gráfico tem de 30 a
     60 KB.
   - Cores e estilo definidos num só lugar (`internal/report/chart.go`).
2. **PDF: `codeberg.org/go-pdf/fpdf`**, que já entra como dependência do `gonum/plot`.
   - O PDF usa a fonte TTF pelo `AddUTF8FontFromBytes`.
   - Os gráficos do PDF são os mesmos PNG do relatório.
3. **Fontes:**
   - O PDF usa a família Go (`golang.org/x/image/font/gofont`), BSD, embutida no binário. O
     `golang.org/x/image` já é dependência indireta.
   - Os gráficos usam a fonte padrão do `gonum/plot` (Liberation, também embutida).
   - Nenhum arquivo de fonte vai na imagem Docker.
4. **Pacote novo `internal/report`** com o `Chart*` (PNG) e o `PDF` (bytes). Ele recebe só dados
   já calculados (`app.Summary`) e não acessa o banco.

## Alternativas consideradas
- **`go-chart`:** API simples, mas sem manutenção e com dependência parada. Rejeitada.
- **Gráfico desenhado à mão** (`image` + `x/image/font`): zero dependências, mas eixos, escalas e
  rótulos dariam muito código para manter.
- **`gopdf` ou `maroto` para o PDF:** são boas, mas o `fpdf` já vem junto com o `gonum/plot` e
  basta para cabeçalho, tabela e imagem.
- **Gerar o PDF por HTML** (Chromium headless): a imagem ficaria muito maior e o processo, mais
  pesado. Rejeitada.

## Consequências
- O binário cresce cerca de 8 MB (gonum/plot, fpdf e as fontes embutidas). O `go.mod` ganha
  várias dependências indiretas do `gonum/plot`, quase todas usadas só nos testes dele.
- Os testes de gráfico conferem o tamanho, o formato (PNG válido) e que não há pânico com dados
  vazios ou com uma única categoria. Não comparam pixels.
- A ADR 0004 passa a apontar para esta ADR nas linhas "Gráficos" e "PDF".
