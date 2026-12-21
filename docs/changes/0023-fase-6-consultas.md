# 0023 — /gastos, /receitas e /extrato com período e filtros

- **Fase:** 6
- **Versão:** 0.7.0 (em andamento)
- **Branch:** `feat/f6-consultas`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0013

## O que mudou
- **`/gastos [período] [#categoria] [@conta] [texto]`:**
  - mostra o total e a quantidade de lançamentos;
  - compara com o período anterior de mesmo tamanho ("▲ 8% vs. novembro");
  - lista as 5 maiores categorias com a porcentagem e soma o resto numa linha.
  Exemplos: `/gastos`, `/gastos mês passado`, `/gastos #alimentacao`, `/gastos uber 30d`.
- **`/receitas`:** o mesmo, para receitas.
- **Botão 📋 Lançamentos:** abre o extrato com os mesmos filtros.
- **`/extrato` com filtros:** aceita os mesmos argumentos (`/extrato #transporte dezembro`,
  `/extrato @nubank`). Sem argumentos, continua igual. A paginação e o ✏️ Editar ou excluir
  mantêm o filtro.
- **Períodos em português:**
  - `hoje`, `ontem`, `anteontem`, `semana`, `semana passada`;
  - `mês`, `mês passado`, `dezembro`, `dez/2025`, `11/2026`, `ano`, `ano passado`, `2026`;
  - `30d`, `últimos 7 dias`, `15/12`, `01/12 a 15/12`, `25/12 até 05/01`.
  Sem período, vale o mês atual.

## Por quê
PRD RF-06 (consultas). ADR 0013 §1 a §3.

## Como funciona
- **`app.ParsePeriod`:**
  - devolve `Period{From, To}` em dias inteiros no fuso do app, com `To` exclusivo;
  - corta o futuro e limita o período a 2 anos;
  - um mês sem ano é o último que já começou;
  - num intervalo, o fim sem ano fica no ano do início, ou no seguinte, se virar o ano.
- **`Period.Label`:** "hoje", "dezembro", "novembro de 2025", "2026" ou "01/12 a 15/12".
- **`Period.Previous`:** escolhe o período de comparação.
  - Para um mês inteiro, o mês anterior.
  - Para o mês corrente, o mesmo trecho do mês anterior (01/11 a 21/11).
  - Para "30d", os 30 dias anteriores.
- **`Ledger.ParseFilter`:**
  - separa `#categoria` e `@conta`;
  - acha o período no começo ou no fim dos argumentos (o trecho mais longo que é um período);
  - o que sobra é o texto procurado, com até 40 caracteres.
  - Sem tipo (no `/extrato`), a `#tag` é procurada em despesas e depois em receitas.
- **Consultas** (`queries/reports.sql`): `SumFiltered`, `SumFilteredByCategory` e
  `ListFilteredViews`.
  - Entram só lançamentos confirmados, não excluídos e já ocorridos.
  - Uma categoria raiz inclui as subcategorias; a conta vale como origem ou destino.
  - **Texto:** vai como parâmetro do `LIKE`, sem diferenciar maiúsculas nem acentos (`translate`
    no SQL, `unaccent` no Go), com `%`, `_` e `\` escapados.
- **`ByCategory`:** agrupa pela categoria raiz. Se o filtro já é uma categoria, agrupa pelas
  subcategorias dela.
- **Filtro nos botões:**
  - O filtro é gravado no próprio botão, como `e~261201~261221~cat~conta~texto` (ids em base 36).
  - Se não couber nos 64 bytes, ou se o texto tiver `:` ou `~`, fica numa memória com os 200
    últimos e o botão leva `@n`. Depois que o app reinicia, esse botão responde "não está mais
    disponível".
  - A ADR 0013 falava em `pending_inputs`, mas essa tabela é das perguntas com resposta (ADR
    0009). Misturar os dois usos complicaria o roteamento.

| Arquivo | Papel |
|---|---|
| `internal/app/period.go` | `ParsePeriod`, `Period.Label`, `Period.Previous`, `MonthsPT` |
| `internal/app/query.go` | `Filter`, `ParseFilter`, `Sum`, `ByCategory`, `Summarize`, `Find` |
| `internal/store/postgres/queries/reports.sql` | consultas filtradas |
| `internal/transport/telegram/query.go` | `/gastos`, `/receitas`, filtro no botão |
| `internal/transport/telegram/ledger.go` | `/extrato` com filtro (`stmtQuery`) |
| `internal/transport/telegram/edit.go` | ✏️ Editar ou excluir mantém o filtro |

## Como testar
```bash
make test
```
O que os testes cobrem:
- **Períodos:** todos os formatos, os rótulos, os erros (inválido, invertido, futuro, longo
  demais) e o período anterior.
- **Consultas** (banco de teste):
  - total e categorias, sem pendentes, receitas e transferências;
  - texto sem acento e com curingas tratados como texto;
  - categoria raiz quebrada por subcategoria;
  - extrato por conta, incluindo transferências;
  - paginação;
  - `#tag` de receita sem tipo.
- **Bot:**
  - `/gastos` vazio e com dados, porcentagens e filtros;
  - `/receitas`;
  - o botão 📋 abre o extrato filtrado;
  - erros mostrados ao usuário;
  - `/extrato` filtrado com páginas, ✏️ Editar e o Voltar mantendo o filtro;
  - botão inválido;
  - codificação do filtro, incluindo o caminho pela memória.

No Telegram: `/gastos`, `/gastos mês passado`, `/gastos #alimentacao` e `/extrato uber 30d`.

## Configuração
Nenhuma.

## Impactos e limitações
- Sem migration: os índices de data, conta e categoria já existiam.
- A busca por texto percorre os lançamentos do período. Para um usuário, isso é rápido.
- A comparação só aparece quando o período anterior tem lançamentos.
