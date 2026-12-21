# 0013 — Consultas, perguntas em linguagem natural e relatórios

- **Status:** Aceita
- **Data:** 2026-12-21
- **Aprovado por:** João Lucas (2026-12-21)

## Contexto
A Fase 6 cobre o PRD RF-06 (consultas), RF-10 (relatório e exportação) e os itens 5 (perguntas
em linguagem natural) e 6 (insights) da seção "Onde a IA entra". Hoje só existem o `/saldo` e o
`/extrato` dos últimos lançamentos, sem período nem filtro. Uma mensagem que não seja um
lançamento ("quanto gastei com uber esse mês?") recebe "Não entendi isso como um gasto".

Regras que já valem (CLAUDE.md, ADR 0008):
- A IA nunca gera SQL.
- Toda saída da IA passa por um schema estrito e por validação em código.
- Nenhum dado financeiro completo vai para os logs.

Falta decidir:
- como escrever um período;
- como uma pergunta vira consulta;
- o que a IA vê para escrever os insights;
- qual é o formato da exportação.

## Decisão

**1. Período em português, interpretado pelo código.** Um só parser, `app.ParsePeriod`, serve
para todos os comandos. O fuso é o `APP_TIMEZONE` e o início é inclusivo e o fim exclusivo.

| Escrito | Período |
|---|---|
| (nada) | o mês atual |
| `hoje`, `ontem` | o dia |
| `semana` | de segunda-feira até hoje |
| `mes`/`mês` | o mês atual |
| `mes passado` | o mês anterior |
| `7d`, `30d`, `90d` | os últimos N dias, contando hoje |
| `dezembro`, `dez`, `12/2026`, `dezembro 2025` | o mês (sem o ano: o último que já começou) |
| `2026` | o ano |
| `01/12 a 15/12`, `01/12/2025 a 15/01/2026` | o intervalo, com os dois dias incluídos |

Qualquer período tem **no máximo 2 anos**. Data no futuro é cortada em hoje.

**2. Filtros e agregados no código, com SQL fixo.** `app.Filter{From, To, Kind, CategoryID,
AccountID, Text}`:
- Uma categoria raiz inclui as subcategorias dela.
- `Text` procura na descrição, sem diferenciar maiúsculas nem acentos, como **parâmetro** da
  query. A IA nunca escreve SQL.
- Contam só os lançamentos **confirmados** e já ocorridos. Pendentes, excluídos e parcelas
  futuras ficam de fora, como no `/extrato`.
- **Transferências não entram** em receita nem em despesa. Pagamento de fatura é uma
  transferência; a compra no cartão conta como despesa no dia em que foi feita.

As consultas do sqlc são poucas e fixas: total e quantidade; por categoria (com a raiz); por
mês; a lista paginada; os maiores lançamentos.

**3. Comandos:**
- **`/gastos [período] [#categoria] [@conta] [texto]`:** mostra o total, a quantidade, as 5
  maiores categorias com a porcentagem e a comparação com o período anterior de mesmo tamanho
  ("▲ 12% vs. novembro"). Botões: 📋 Lançamentos · 📊 Relatório.
- **`/receitas`:** o mesmo para receitas.
- **`/extrato [período] [#categoria] [@conta] [texto]`:** o extrato de hoje passa a aceitar
  filtros. Sem argumentos, continua como está (os últimos lançamentos).
- O período e os filtros cabem nos 64 bytes do botão. Se não couberem, a página seguinte é
  guardada em `pending_inputs` (ADR 0009) com uma chave curta.

**4. Pergunta em linguagem natural: na mesma chamada do texto livre.** O schema da extração
(ADR 0008) ganha o campo `intent` e um objeto `query`:

```
intent: "transaction" | "question" | "other"
query:  { metric: "total" | "by_category" | "list" | "count",
          kind: "expense" | "income",
          from, to: "AAAA-MM-DD",
          category_tag, account, text }
```

- **Uma chamada só:** cada mensagem continua custando uma chamada. O prompt cresce cerca de 150
  tokens.
- **Validação do `query` no código:**
  - As datas precisam ser válidas, `from ≤ to`, com no máximo 2 anos e sem futuro.
  - Tag ou conta inexistente é ignorada, e a resposta avisa ("não achei a categoria #x, mostrei
    tudo").
  - O texto tem no máximo 40 caracteres.
- **A resposta é montada pelo código**, a partir da consulta. A IA **não vê os números**, então
  não pode inventar valores. Exemplo:
  `🔎 Gastos com “uber” de 01/12 a 21/12: R$ 312,40 em 14 lançamentos`, com os mesmos botões do
  `/gastos`.
- O cabeçalho mostra **o que foi entendido** (período, categoria, conta, texto). Assim, uma
  interpretação errada aparece na hora.
- **`intent = other`** ("bom dia") cai na mensagem de hoje.
- Vale também para mensagem de **voz** (a transcrição segue o mesmo caminho).

**5. `/relatorio [mês]`: texto, gráficos e insights.**
- **Texto:** receitas, despesas e saldo do mês e do mês anterior, as categorias com a variação,
  os 3 maiores gastos e as faturas que fecharam no mês.
- **Gráficos (PNG):**
  - despesas por categoria em **barras horizontais**, em vez de pizza: com mais de 5 fatias, a
    pizza fica ilegível no celular;
  - receitas × despesas dos últimos 6 meses.
- **Insights:** 3 a 5 frases curtas da IA (finalidade `insights`), escritas a partir **só de
  agregados** já calculados pelo código.
  - **O que a IA recebe:** por categoria, o nome, o total do mês, a média dos 3 meses anteriores e
    a variação em %; também o total geral e o número de lançamentos.
  - **O que a IA não recebe:** descrições, contas ou lançamentos individuais.
  - **Validação:** até 5 frases, de até 160 caracteres cada, sem HTML (o texto é escapado).
  - **Sem a IA** (desligada, teto atingido ou falha), o relatório sai sem a seção de insights e
    com um aviso curto.

**6. `/exportar [período] [csv|pdf]`:** o arquivo chega como documento no chat. O período padrão
é o mês atual; o formato padrão é `csv`.
- **CSV no formato do Excel brasileiro:**
  - UTF-8 com BOM, separador `;`, decimal com vírgula e sem separador de milhar;
  - datas `dd/mm/aaaa hh:mm` no fuso do app;
  - colunas: `id;data;tipo;valor;descricao;categoria;subcategoria;conta;conta_destino;parcela;origem;comprovante`.
  - Transferências entram com o tipo `transferencia`.
  - Se uma célula começar com `=`, `+`, `-` ou `@`, ela ganha um `'` na frente, para o Excel não
    executar uma fórmula (*CSV injection*).
- **PDF:** cabeçalho com o período, o resumo do `/gastos`, os dois gráficos do relatório e a
  tabela de lançamentos.
  - Até **2.000 linhas**. Acima disso, o bot pede um período menor ou o CSV, que não tem limite.
  - Bibliotecas: ADR 0014.

**7. Custo e logs:**
- A pergunta não gera chamada extra. Os insights são 1 chamada por `/relatorio`, com uma entrada
  pequena, e o `/uso` ganha a linha "insights".
- Os logs registram só o comando, o tamanho do período e a quantidade de linhas, nunca valores
  nem descrições.

## Alternativas consideradas
- **Detectar a pergunta por regra** (termina com "?", começa com "quanto"): sem custo, mas erra
  em "quanto foi o uber ontem 32" (um lançamento) e em perguntas sem "?". Uma chamada só, com
  `intent`, acerta mais pelo mesmo preço.
- **Uma segunda chamada só para perguntas:** custaria o dobro nas mensagens que não são
  lançamento. Rejeitada.
- **A IA responder a pergunta com os dados:** mandaria lançamentos para a OpenAI e abriria espaço
  para números inventados. Rejeitada, porque a resposta é sempre do código.
- **Gráfico de pizza** (como diz o PRD): fica ilegível com muitas categorias na tela do celular.
  As barras horizontais mostram o nome e o valor de cada categoria. Se você preferir a pizza,
  dá para fazer.
- **CSV com `,` e ponto decimal:** é o padrão internacional, mas abre errado no Excel em
  português. Fica o `;`.
- **XLSX:** exigiria mais uma biblioteca. O CSV abre no Excel e no Google Planilhas.

## Consequências
- Perguntas em linguagem natural custam o mesmo que um lançamento por texto.
- O prompt da extração cresce. Os testes de extração continuam valendo, porque `intent =
  transaction` segue o caminho de hoje.
- Os resumos **automáticos** (semanal e mensal, RF-10) ficam para a Fase 7, junto com o
  agendador das recorrências. O `/relatorio` já monta o conteúdo deles.
- Não há migration nova: os índices por data, conta e categoria já existem (migration 00001).
