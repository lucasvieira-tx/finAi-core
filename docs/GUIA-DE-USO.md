# Guia de uso do finAi

Tudo o que dá para fazer no bot, com exemplos. Vale para a versão 1.2.0 (veja `VERSION`).

> O bot só responde ao dono (`TELEGRAM_ALLOWED_USER_ID`) e só no chat privado. Em grupos ou para
> outras pessoas ele fica calado.

## Sumário

1. [Convenções](#1-convenções)
2. [Registrar lançamentos](#2-registrar-lançamentos)
3. [Confirmar, editar e desfazer](#3-confirmar-editar-e-desfazer)
4. [Consultar](#4-consultar)
5. [Categorias](#5-categorias)
6. [Contas e transferências](#6-contas-e-transferências)
7. [Cartão de crédito, faturas e parcelas](#7-cartão-de-crédito-faturas-e-parcelas)
8. [Orçamentos](#8-orçamentos)
9. [Recorrências](#9-recorrências)
10. [Relatórios e exportação](#10-relatórios-e-exportação)
11. [Importar extratos em PDF](#11-importar-extratos-em-pdf)
12. [Painel financeiro](#12-painel-financeiro)
13. [Mensagens automáticas](#13-mensagens-automáticas)
14. [Uso da IA e saúde do bot](#14-uso-da-ia-e-saúde-do-bot)
15. [Referência rápida](#15-referência-rápida)

---

## 1. Convenções

| Símbolo | Significado | Exemplo |
|---|---|---|
| valor | Em reais, vírgula para centavos. `R$` é opcional | `45` · `45,90` · `1.234,56` · `R$ 45,90` |
| `#tag` | Categoria (nome sem acento e sem espaço) | `#alimentacao` · `#delivery` |
| `@conta` | Conta ou cartão. Basta o começo do nome, se for único | `@nubank` · `@nu` · `@carteira` |
| `Nx` | Parcelas (só no cartão) | `10x` |
| `[ ]` | Parte opcional | `/extrato [período]` |

Datas e "hoje/ontem" seguem o fuso de São Paulo. Sem `@conta`, vale a conta padrão.

### Períodos

Os comandos de consulta, `/exportar` e as perguntas aceitam um período no começo:

| Escreva | Período |
|---|---|
| *(nada)* · `mês` | mês atual |
| `hoje` · `ontem` · `anteontem` | um dia |
| `semana` · `semana passada` | semana (segunda a domingo) |
| `mês passado` | mês anterior |
| `novembro` · `nov` · `novembro de 2025` · `11/2025` | um mês |
| `ano` · `ano passado` · `2025` | um ano |
| `7 dias` · `30 dias` | os últimos N dias, contando hoje |
| `15/12` · `15/12/2025` | um dia |
| `01/12 a 15/12` | intervalo (inclui os dois dias) |

Também valem com "em", "no", "neste", "desde" etc. na frente (`neste mês`, `desde 01/12`).
O período vai até 2 anos e não entra no futuro.

---

## 2. Registrar lançamentos

### 2.1 Por comando

```
/gasto <valor> [descrição] [#categoria] [@conta] [Nx]
/receita <valor> [descrição] [#categoria] [@conta]
```

Exemplos:

```
/gasto 45,90 ifood #delivery @nubank
/gasto 12 café
/gasto 3000 tv #compras @nubank 10x
/receita 5000 salário #salario
/receita 800 freela site @inter
```

Pelo comando o lançamento já entra confirmado. Sem `#categoria`, o bot usa a regra aprendida
para a descrição ou cai em **Outros**.

### 2.2 Texto livre (com IA)

Escreva como falaria. A IA monta o lançamento, que fica **pendente** até você confirmar:

```
gastei 45,90 no ifood ontem
uber 23 pro trabalho
paguei 180 de luz @inter
recebi 1200 do freela
comprei um celular de 2400 em 12x no nubank
mercado 320,50 #mercado
```

O bot responde com um cartão e os botões **✅ Confirmar**, **🏷️ Categoria**, **🏦 Conta** (se
houver mais de uma) e **❌ Cancelar**. O que você digita com `#tag`, `@conta` ou `Nx` tem prioridade
sobre o que a IA sugerir. Quando você troca a categoria, o bot aprende a regra para a próxima vez.

### 2.3 Mensagem de voz

Mande um áudio dizendo, por exemplo: *"gastei trinta reais de pizza hoje"*. O bot transcreve e
segue igual ao texto livre (cartão pendente para confirmar). Também dá para fazer perguntas por
voz.

### 2.4 Foto do comprovante

Mande a foto de um cupom, nota ou comprovante de Pix. A IA lê valor, data e estabelecimento e
monta um lançamento pendente com a foto anexada. Na legenda dá para completar:

```
#mercado @nubank
3x
almoço com cliente
```

`#tag`, `@conta` e `Nx` da legenda vencem a leitura da IA; o resto vira dica. Se parecer um
comprovante já lançado (mesma foto, ou mesmo valor e dia com descrição parecida), o bot avisa,
mas não impede. Depois de confirmado, o botão **📎 Comprovante** reenvia a foto.

### 2.5 Perguntas em linguagem natural

```
quanto gastei com uber esse mês?
quanto gastei no mercado em novembro?
qual foi minha maior despesa semana passada?
quanto recebi de freela este ano?
```

A IA só entende a pergunta e a transforma em filtro; os números vêm do banco, calculados pelo
código.

---

## 3. Confirmar, editar e desfazer

### Lançamento pendente (texto, voz, foto, recorrência)

| Botão | O que faz |
|---|---|
| ✅ Confirmar | Grava o lançamento |
| 🏷️ Categoria | Escolhe outra categoria (e subcategoria) |
| 🏦 Conta | Escolhe outra conta |
| ❌ Cancelar / ❌ Não desta vez | Descarta o pendente (na recorrência, só desta vez) |

Pendentes não aparecem no saldo, no extrato nem no `/desfazer`.

### Lançamento confirmado

| Botão | O que faz |
|---|---|
| ↩️ Desfazer | Exclui o lançamento |
| ✏️ Editar | Abre o menu de edição |
| 📎 Comprovante | Reenvia a foto (só se houver) |

No **✏️ Editar** aparecem **💰 Valor**, **📝 Descrição**, **📅 Data**, **🏷️ Categoria**,
**🏦 Conta**, **🗑️ Excluir** e **✅ Pronto**. O bot pergunta o novo valor e você responde à
mensagem dele, por exemplo `52,30`, `ifood jantar` ou `18/12`.
Em compras parceladas, ele pergunta antes: **Só esta parcela** ou **Esta e as próximas**.

### /desfazer

```
/desfazer
```

Mostra o último lançamento confirmado e pede **✅ Sim, desfazer** ou **Não**.

---

## 4. Consultar

### /saldo

```
/saldo
```

Saldo de cada conta e o total.

### /extrato

```
/extrato [período] [#categoria] [@conta] [texto]
```

```
/extrato
/extrato semana passada
/extrato novembro #alimentacao
/extrato @nubank
/extrato 30 dias uber
/extrato 01/12 a 15/12 @inter mercado
```

10 lançamentos por página, com **◀️ Mais recentes** / **Mais antigos ▶️**. Cada linha tem
**✏️ Editar ou excluir**.

### /gastos e /receitas

Totais por categoria, com os mesmos filtros do extrato:

```
/gastos
/gastos mês passado
/gastos ano #transporte
/gastos 7 dias @nubank
/receitas 2025
/receitas #freelance
```

Filtrando uma categoria, o resultado é aberto por subcategoria. O botão **📋 Lançamentos** abre o
extrato com o mesmo filtro.

---

## 5. Categorias

Categorias padrão — despesas: Alimentação, Transporte, Moradia, Saúde, Lazer, Educação,
Assinaturas, Compras, Outros. Receitas: Salário, Freelance, Rendimentos, Outros.

### /categorias (com botões)

```
/categorias
```

Lista tudo, com **⚙️ Gerenciar despesas** / **⚙️ Gerenciar receitas**. Em cada categoria:
**➕ Subcategoria**, **✏️ Renomear**, **🗄️ Arquivar**. Também **➕ Nova**.

### /categoria nova (em uma linha)

```
/categoria nova Pets
/categoria nova Padaria #alimentacao      ← subcategoria de Alimentação
/categoria nova receita Bônus
```

Regras: nome até 40 caracteres, no máximo 2 níveis, a `#tag` não se repete no mesmo tipo,
"Outros" não pode ser renomeada nem arquivada, e arquivar uma categoria arquiva as subcategorias.
Os lançamentos antigos ficam como estão.

---

## 6. Contas e transferências

### /contas (com botões)

```
/contas
```

Lista contas e cartões com o saldo. Botões: **➕ Nova conta ou cartão** (tipos: 🏦 Conta
corrente, 👛 Carteira, 🐷 Poupança, 💳 Cartão de crédito), e em cada conta **✏️ Renomear**,
**💰 Saldo inicial** (ex.: `1.500,00`, `0`, `-200`), **⭐ Tornar padrão**, **🗄️ Arquivar** e,
no cartão, **📅 Fechamento e vencimento** (ex.: `5 12` = fecha dia 5, vence dia 12).

A conta padrão não pode ser arquivada. Troque a padrão antes.

### /transferir

```
/transferir <valor> <origem> <destino>
```

```
/transferir 500 inter nubank
/transferir 200 inter poupanca
/transferir 50 nubank carteira
```

Transferências não contam como gasto nem receita.

---

## 7. Cartão de crédito, faturas e parcelas

Lance no cartão com `@cartao`; para parcelar, use `Nx`:

```
/gasto 89,90 farmácia @nubank
/gasto 3000 tv #compras @nubank 10x
comprei um sofá de 4500 em 10x no nubank
```

Os centavos que sobram vão para a 1ª parcela (ex.: R$ 1.000,00 em 3x = R$ 333,34 + 2 × R$
333,33). Parcelas futuras só entram no extrato e no saldo na data delas.

### /fatura

```
/fatura
/fatura nubank
```

Fatura fechada, aberta e próxima, com vencimento. Botão **💸 Pagar**.

### /pagar

```
/pagar nubank                ← paga o que já fechou, da conta padrão
/pagar nubank @inter         ← escolhe a conta de onde sai
/pagar nubank 500 @inter     ← paga um valor
```

Sem argumentos, o bot pergunta qual cartão. O pagamento é uma transferência da conta para o
cartão, confirmada com **✅ Pagar**.

---

## 8. Orçamentos

### /orcamento

```
/orcamento #alimentacao 1500
/orcamento #lazer 400
/orcamento #lazer 0          ← remove
```

Orçamento mensal por categoria de despesa (inclui as subcategorias).

### /orcamentos

```
/orcamentos
/orcamentos mês passado
/orcamentos novembro
```

Gasto vs. limite de cada categoria. No mês atual, a partir do dia 5, mostra também o ritmo
(se no passo atual vai estourar).

**Alertas:** ao confirmar ou editar uma despesa, o bot avisa uma vez por mês quando a categoria
passa de **80%** (⚠️) e de **100%** (🚨).

---

## 9. Recorrências

### /recorrente

```
/recorrente [receita] <valor> <descrição> [#categoria] [@conta] [quando]
```

| Quando | Exemplo |
|---|---|
| todo dia N | `todo dia 5` (31 = último dia do mês) |
| todo mês | `todo mês` (no dia de hoje) |
| dia da semana | `toda segunda` · `toda sexta` · `todo sábado` |
| toda semana | `toda semana` (no dia da semana de hoje) |
| todo ano | `todo ano 15/03` · `todo ano` |
| *(nada)* | todo mês, no dia de hoje |

```
/recorrente 1500 aluguel #moradia todo dia 5
/recorrente 55,90 netflix #assinaturas @nubank todo dia 12
/recorrente 120 diarista toda sexta
/recorrente 899 seguro do carro todo ano 15/03
/recorrente receita 5000 salário todo dia 5
```

No dia (às `RECURRING_AT`, 08:00 por padrão), o bot manda um lançamento pendente perguntando
**"Vence hoje. Foi pago?"**. Confirme, ajuste ou toque em **❌ Não desta vez** (a
recorrência continua). Recorrência não aceita parcelas.

### /recorrentes

```
/recorrentes
```

Lista as recorrências com **⏸️ pausar** / **▶️ retomar** e **🗑️ excluir**. Os lançamentos já
gerados continuam no extrato.

---

## 10. Relatórios e exportação

### /relatorio

```
/relatorio
/relatorio mês passado
/relatorio novembro
/relatorio 11/2025
```

Texto com totais vs. mês anterior, categorias (comparadas ao anterior e à média de 3 meses), os 3
maiores gastos, faturas que fecharam e insights da IA (ela só vê totais, nunca descrições). Vem
com dois gráficos: gastos por categoria e os últimos 6 meses.

### /exportar

```
/exportar [período] [csv|pdf]
```

```
/exportar
/exportar mês passado csv
/exportar 2025 pdf
/exportar 01/12 a 15/12
```

Manda o arquivo no chat. O CSV abre direto no Excel em português; o PDF tem um limite de linhas
(para períodos grandes, use CSV).

---

## 11. Importar extratos em PDF

Para montar o histórico dos últimos meses, ou de outra conta, mande o **PDF do extrato** (ou da
fatura do cartão) como arquivo, com a conta na legenda:

```
📄 extrato-inter-set-nov.pdf      legenda: @inter
📄 fatura-nubank-novembro.pdf     legenda: @nubank #mercado     (#tag vale para tudo)
```

Sem legenda, o bot pergunta de qual conta é. Até 10 MB, 50 páginas e 1.000 linhas de movimento
(`IMPORT_MAX_LINES`). O PDF não é guardado.

**1. Prévia, antes de qualquer envio para a IA.** O bot mostra quantas linhas leu, quantas
ficaram de fora (cabeçalho com nome, CPF e conta; rodapé) e o que mascarou:

```
📄 Extrato · Inter
Li 132 linhas de movimento em 3 páginas.
🚫 18 linhas sem data nem valor (cabeçalho com nome, CPF e conta; rodapé) ficaram de fora.
🔒 Mascarei: seu nome (3×), CPF (1×), nomes em Pix/TED (12×), números longos (4×).
Nada foi enviado para a IA ainda.
[👁️ Ver o que vai para a IA] [🤖 Categorizar] [❌ Cancelar]
```

- **👁️** manda um `.txt` com **exatamente** o texto que vai para a IA. Confira: se algo pessoal
  escapou, toque em ❌.
- O que é mascarado: CPF, CNPJ, números de cartão, agência e conta, e-mail, telefone, chave Pix,
  nomes depois de Pix/TED (`[pessoa]`), seu nome (`[você]`, se `IMPORT_OWNER_NAMES` estiver no
  `.env`) e números longos. Os valores e as datas ficam.
- PDF com senha: salve uma cópia sem senha (no app do banco, ou "imprimir → salvar como PDF").
  PDF escaneado (sem texto) ainda não é lido.

**2. 🤖 Categorizar.** A IA lê as linhas mascaradas e o bot confere cada uma: o valor tem que
estar escrito na linha, e a data não pode ser futura. A categoria vem da `#tag` da legenda; senão,
de uma regra que o bot já aprendeu; senão, da sugestão da IA; senão, Outros. Pode levar alguns
minutos num extrato grande.

**3. Resumo (pendente).** Nada entra no saldo até o ✅:

```
📥 Importação · Inter · 01/09 a 30/11/2026 (pendente)
127 lançamentos · saídas R$ 9.842,10 · entradas R$ 10.500,00
💸 Alimentação · 38 · R$ 2.310,45
💸 Transporte · 21 · R$ 640,90
💰 Salário · 3 · R$ 10.500,00
🔄 5 linhas parecem transferências entre suas contas
💰 Saldo final do extrato: R$ 1.234,56 em 30/11
🔁 14 lançamentos já estavam no bot (ficaram de fora)
⚠️ 2 linhas não entendi: lance à mão
[✅ Importar tudo] [🏷️ Revisar por categoria]
[🔄 Transferências (5)]
[🔁 Repetidos (14)] [⚠️ Não entendi (2)]
[❌ Cancelar]
```

| Botão | O que faz |
|---|---|
| **🏷️ Revisar por categoria** | Lista as categorias. Numa categoria, as linhas em páginas de 8: **✏️ n** troca a categoria de uma, **🏷️ Mover todas** leva a categoria inteira para outra. Cada troca ensina a regra para as próximas importações |
| **🔄 Transferências** | Linhas que parecem dinheiro entre as suas contas: o mesmo valor em outra conta até 2 dias antes ou depois, seu nome na descrição, "mesma titularidade" ou pagamento de fatura. **🔄 n** aceita (ou pergunta a conta), **↩️ n** desfaz. Se o outro lado já estava no bot (lançado à mão ou de outro extrato), ele é reaproveitado, não duplicado |
| **🔁 Repetidos** | O que ficou de fora por já estar no bot. **➕ n** inclui de volta (ex.: duas compras iguais no mesmo dia) |
| **⚠️ Não entendi** | As linhas que o bot não conseguiu conferir, com o texto original, para lançar com `/gasto` ou `/receita` |
| **✅ Importar tudo** | Grava tudo de uma vez. Não dispara alerta de orçamento (são meses passados) |
| **❌ Cancelar** | Descarta. O mesmo arquivo pode ser mandado de novo |

**4. Saldo.** Se o extrato tem o saldo final, o ✅ compara com o saldo do bot no mesmo dia:

```
✅ 127 lançamentos importados em Inter (01/09 a 30/11/2026).
💰 O saldo final do extrato em 30/11/2026 é R$ 1.234,56; no bot, R$ 980,00.
Ajustar o saldo inicial de Inter faz os dois baterem (de R$ 0,00 para R$ 254,56).
[💰 Ajustar o saldo inicial] [Agora não]
```

**Fatura do cartão:** compras são despesas e estornos são receitas no cartão. "Pagamento
recebido" é pulado: ele é a transferência da conta corrente (importe o extrato da conta, ou use
`/pagar`). Numa parcela ("3/10"), a data vai para o começo da fatura. As parcelas futuras não
são criadas: elas vêm na próxima fatura.

**Repetidos entre extratos:** mandar o mesmo arquivo de novo é recusado. Dois extratos que se
sobrepõem (outubro a dezembro, depois novembro a janeiro) não duplicam as linhas em comum.

### /importacoes

```
/importacoes
```

Lista as importações. Numa pendente, **📋 Ver** abre o resumo. Numa confirmada,
**↩️ Desfazer** exclui o lote inteiro, inclusive o que você editou depois; os lançamentos que as
transferências dela reaproveitaram voltam. Um ajuste do saldo inicial não volta (mude em
`/contas`).

---

## 12. Painel financeiro

Uma página com KPIs, gráficos, compromissos e pontos de atenção. Ela só mostra dados: lance e
edite pelo bot. Precisa de `DASHBOARD_ENABLED=true` no `.env` (veja
[OPERATIONS](OPERATIONS.md#painel)).

### /painel

```
/painel
```

O bot manda o link (`http://127.0.0.1:8080/painel?t=…`):
- O link abre só no navegador da máquina que roda o finAi. Na VPS, abra antes o túnel SSH do
  guia de operação.
- Ao abrir, o token sai da barra de endereço e vira um cookie de 12 h.
- Sem `DASHBOARD_TOKEN`, o link muda quando o app reinicia: peça `/painel` de novo.

No topo ficam os filtros: mês (até 24 meses atrás), conta e categoria. As abas:

| Aba | O que mostra |
|---|---|
| **Visão geral** | Receitas, despesas, sobra (e % da receita), patrimônio, reserva (meses que o saldo das contas cobre a despesa média), comprometido (% da renda já tomada por faturas, parcelas e contas fixas); os 3 pontos de atenção principais; os comentários da IA; receitas × despesas e patrimônio em 12 meses; saldo por conta |
| **Para onde vai** | Categorias do mês contra a média de 3 meses (e a tendência de 12 meses), fixo × variável, gasto por dia, maiores gastos e lugares onde você mais gasta |
| **Compromissos** | Saldo previsto nos próximos 30 dias, faturas abertas e fechadas, contas fixas a vencer, parcelas dos próximos meses |
| **Atenção** | Todos os pontos de atenção, do mais grave ao mais leve |
| **Lançamentos** | A lista do mês, com tipo e "descrição contém" |

Para chegar aos lançamentos:
- clique numa barra de categoria ou num ponto de atenção para ver a lista filtrada;
- clique no nome da categoria na tabela para abrir as subcategorias.

**Pontos de atenção** são regras fixas, sem IA, e cada um mostra o número que o explica:
- categoria ≥ 30% acima da média de 3 meses;
- orçamento em 80%, estourado ou no ritmo de passar;
- mês com despesa maior que a receita;
- reserva abaixo de 3 meses;
- comprometido acima de 30% da renda;
- conta fixa que ficou mais cara;
- gasto 3× acima do normal da categoria;
- gasto que se repete todo mês e ainda não é uma recorrência ("cadastre com `/recorrente`").

**Comentários da IA:** o botão **Gerar comentários** (Visão geral) pede à IA 3 a 5 frases
sobre o mês. Ela vê só os totais e as categorias, nunca descrições nem contas. Só chama a IA
quando você clica, e conta no `/uso` como insights.

### /painel arquivo

```
/painel arquivo
/painel arquivo mês passado
/painel arquivo 03/2026 resumido
```

Manda o painel do mês como um arquivo `.html` que abre em qualquer navegador, inclusive no
celular e sem internet. Os botões **📄 Arquivo do mês** e **📄 Resumido** do `/painel` fazem o
mesmo para o mês atual.
- O arquivo traz as abas Visão geral, Para onde vai, Compromissos e Atenção.
- É uma foto do momento: o rodapé diz quando foi gerado.
- O **resumido** não tem descrições, contas nem lugares. Use esse para mostrar a alguém.

---

## 13. Mensagens automáticas

| Quando | O quê |
|---|---|
| Todo dia, `RECURRING_AT` (08:00) | Pendentes das recorrências do dia ("Foi pago?") |
| Domingo, `WEEKLY_SUMMARY_AT` (20:00) | Resumo da semana (sem IA), com **📋 Lançamentos da semana** |
| Dia 1, `MONTHLY_SUMMARY_AT` (09:00) | Relatório do mês que fechou + fechamento dos orçamentos |
| Ao confirmar/editar despesa | Alerta de orçamento em 80% e 100% |
| Todo dia, 07:00 | Aviso só se o backup atrasou ou falhou |
| Quando houver erro | "🚨 Erro: …" (sem dados financeiros) |

Os resumos podem ser desligados no `.env` (veja `.env.example`).

---

## 14. Uso da IA e saúde do bot

### /uso

```
/uso
```

Consumo da IA no mês: chamadas, custo em US$, teto mensal e quanto foi por finalidade (texto,
voz, comprovante, perguntas, insights, importação de extratos). Ao atingir o teto, a IA para até
o mês seguinte; os comandos continuam funcionando.

### /status

```
/status
```

Versão, tempo no ar, banco, último backup, últimos jobs, IA no mês e erros nas últimas 24 h.

### /start e /ajuda

```
/ajuda
```

Lista os comandos com um exemplo de cada.

### Limites

Mais de 30 mensagens por minuto (`RATE_LIMIT_MESSAGES`): o bot avisa uma vez e ignora o resto.
Mais de 20 chamadas de IA por minuto (`RATE_LIMIT_AI`): a IA fica indisponível por um instante;
use os comandos.

---

## 15. Referência rápida

| Comando | Para quê | Exemplo |
|---|---|---|
| `/gasto` | Registrar despesa | `/gasto 45,90 ifood #delivery @nubank` |
| `/receita` | Registrar receita | `/receita 5000 salário #salario` |
| *texto livre* | Lançar ou perguntar com IA | `gastei 30 de pizza ontem` |
| *voz* | Lançar ou perguntar falando | 🎤 "recebi mil do freela" |
| *foto* | Lançar comprovante | 📷 + legenda `#mercado` |
| `/saldo` | Saldo das contas | `/saldo` |
| `/extrato` | Lançamentos filtrados | `/extrato novembro #alimentacao` |
| `/gastos` | Gastos por categoria | `/gastos mês passado` |
| `/receitas` | Receitas por categoria | `/receitas 2025` |
| `/desfazer` | Desfazer o último | `/desfazer` |
| `/categorias` | Gerenciar categorias | `/categorias` |
| `/categoria` | Criar categoria | `/categoria nova Padaria #alimentacao` |
| `/contas` | Gerenciar contas e cartões | `/contas` |
| `/transferir` | Transferir entre contas | `/transferir 500 inter nubank` |
| `/fatura` | Faturas do cartão | `/fatura nubank` |
| `/pagar` | Pagar fatura | `/pagar nubank 500 @inter` |
| *PDF* | Importar extrato ou fatura | 📄 + legenda `@inter` |
| `/importacoes` | Ver e desfazer importações | `/importacoes` |
| `/orcamento` | Definir orçamento | `/orcamento #alimentacao 1500` |
| `/orcamentos` | Ver orçamentos | `/orcamentos` |
| `/recorrente` | Criar recorrência | `/recorrente 1500 aluguel todo dia 5` |
| `/recorrentes` | Pausar/excluir recorrências | `/recorrentes` |
| `/relatorio` | Relatório com gráficos | `/relatorio mês passado` |
| `/exportar` | CSV ou PDF | `/exportar 2025 csv` |
| `/painel` | Painel no navegador | `/painel` |
| `/painel arquivo` | Painel num arquivo HTML | `/painel arquivo mês passado resumido` |
| `/uso` | Consumo da IA | `/uso` |
| `/status` | Saúde do bot | `/status` |
| `/ajuda` | Lista de comandos | `/ajuda` |
