# 0047 — Fase 10: gráficos e a aba "Para onde vai"

- **Fase:** 10
- **Versão:** 1.2.0 (planejada)
- **Branch:** `claude/gallant-fermi-a6b7dt` (escopo de `feat/f10-graficos`)
- **Data:** 2026-12-22
- **ADRs relacionadas:** 0018

## O que mudou
- A Visão geral ganhou dois gráficos de 12 meses: receitas × despesas (clicar num mês abre
  aquele mês) e patrimônio no fim de cada mês.
- A nova aba **Para onde vai** traz:
  - as categorias do mês em barras, com a média de 3 meses como traço de referência (clicar
    numa categoria filtra as subcategorias dela);
  - uma tabela com o mês anterior, a média, a variação e a tendência de 12 meses (sparkline);
  - fixo × variável em 12 meses;
  - o gasto por dia num calendário (mapa de calor);
  - os 10 maiores gastos e onde você mais gasta.

## Por quê
ADR 0018 §3 e §7.

## Como funciona
- `internal/dashboard/chart` desenha SVG puro: `Columns` (agrupadas ou empilhadas), `Line` (com
  área clara e o último valor rotulado), `HBars` (com referência tracejada) e `Sparkline`.
  - Nenhum estilo inline (a CSP proíbe): as cores vêm das classes `f1…f8`/`l1`/`a1` e das
    variáveis CSS de cada modo. Por isso o mesmo SVG serve para o claro e para o escuro.
  - Medidas de marca fixas: colunas até 24px com a ponta de 4px arredondada e a base reta,
    linhas de 2px, 2px de espaço entre colunas vizinhas e entre os segmentos da pilha.
  - Eixo com 4 divisões "redondas" e valores curtos ("R$ 1,2 mil").
  - Cada marca tem `<title>` com o valor (a dica do navegador) e uma área de toque maior que
    ela; um link opcional.
  - Todo texto é escapado.
- Paleta: as 8 cores categóricas validadas para daltonismo (ordem fixa: azul, laranja…), com os
  degraus próprios do modo escuro. O mapa de calor usa uma rampa azul de 6 degraus (sem gasto,
  depois quintos do maior dia).
- Cada gráfico tem "Ver em tabela" (`<details>`), e as legendas identificam as séries sem
  depender só da cor.
- No celular, os gráficos têm largura mínima e rolam na horizontal; as colunas secundárias das
  tabelas somem.

## Como testar
- `go test ./internal/dashboard/...`.
- Local: abra o painel e a aba Para onde vai; clique numa categoria e num mês do gráfico.

## Configuração
Nenhuma.

## Impactos e limitações
- "Fixo" só reconhece o que veio de `/recorrente` ou de parcelamento. Uma conta fixa lançada à
  mão (ou importada) conta como variável. A aba Atenção vai sugerir cadastrar a recorrência.
- "Onde você mais gasta" agrupa por descrição sem números e pontuação: duas descrições
  diferentes para o mesmo lugar aparecem separadas.
