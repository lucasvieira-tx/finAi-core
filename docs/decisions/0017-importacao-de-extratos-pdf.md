# 0017 — Importação de extratos em PDF

- **Status:** Aceita
- **Data:** 2026-12-22
- **Aprovado por:** João Lucas (2026-12-22)

## Contexto
Hoje o histórico só começa no dia em que você passa a usar o bot. Quem tem várias contas precisa
lançar tudo à mão. O pedido é mandar os extratos em PDF dos últimos meses e o bot lançar e
categorizar tudo de uma vez. Isso dá um histórico inicial para `/relatorio`, `/orcamentos` e as
perguntas.

Restrições:
- **Só há PDF.** Os PDFs vêm do app ou do internet banking, com texto (não escaneados) e sem
  senha. OFX e CSV ficam de fora (ver alternativas).
- **Privacidade:** um extrato tem nome, CPF, agência e conta, endereço, saldos e nomes de quem
  mandou ou recebeu Pix. O que for para a OpenAI deve ser o mínimo para entender as linhas.
- **A IA sugere, você confirma** (ADR 0008). Mas são centenas de linhas: confirmar uma a uma não
  funciona.
- **A imagem é distroless e o binário é compilado sem CGO:** nada de `pdftotext` ou outro
  programa externo.
- O PDF de comprovante continua fora (ADR 0011). Esta ADR é só para extrato de conta e fatura de
  cartão.

## Decisão

**1. Entrada.** Você manda o PDF como arquivo, com a conta na legenda: `@inter`. Sem legenda, o
bot pergunta a conta com botões (ADR 0009).
- Limites: até 10 MB, 50 páginas e 1.000 lançamentos por arquivo.
- As datas aceitas vão de até 2 anos para trás até hoje.
- O mesmo arquivo (sha256) mandado de novo é recusado: "Esse extrato já foi importado em
  22/12".
- O PDF **não é guardado**: os bytes são descartados ao fim da importação. Ficam só os
  lançamentos e uma marca de cada linha.

**2. Leitura local do texto.** O texto sai do PDF no próprio bot, com
`github.com/ledongthuc/pdf` (Go puro, BSD-3, derivado do `rsc.io/pdf` do time do Go), agrupado em
linhas pela posição na página.
- **PDF sem texto** (escaneado ou com fonte que não decodifica): o bot avisa e não importa. Não
  há envio do PDF inteiro para a IA (ver alternativas).

**3. O que vai para a IA: só as linhas de movimento, com dados pessoais mascarados.** Esta é a
resposta para "dá para tirar as informações pessoais antes?". Sim, e o fluxo faz isso sozinho,
no código, antes de qualquer chamada:

a. **Só passam linhas com cara de lançamento**: as que têm uma data ou um valor em reais. O
   cabeçalho (nome, CPF, endereço, agência, conta) e o rodapé (SAC, ouvidoria, texto legal) não
   saem do bot. Cada linha vai numerada: `L17: 05/11 PIX ENVIADO [pessoa] -45,90`.

b. **Máscaras em toda linha que passa** (`internal/statement/redact.go`, com testes):

   | O quê | Vira |
   |---|---|
   | CPF (`123.456.789-01` ou 11 dígitos) | `[cpf]` |
   | CNPJ | `[cnpj]` |
   | Número de cartão (13–19 dígitos, `**** 1234`, `final 1234`) | `[cartão]` |
   | Agência e conta (`ag 0001 cc 12345-6`) | `[conta]` |
   | E-mail, telefone, chave Pix aleatória (UUID) | `[email]` · `[tel]` · `[chave]` |
   | Qualquer sequência de 6+ dígitos que não seja valor nem data | `[n]` |
   | Seu nome (`IMPORT_OWNER_NAMES`, ex.: `João Lucas Vieira`, também sem acento e em maiúsculas) | `[você]` |
   | Nome de pessoa depois de Pix/TED/DOC (`PIX ENVIADO MARIA SILVA`) | `[pessoa]` |

   Nomes de lojas e empresas ficam (`IFOOD`, `UBER *TRIP`, `SUPERMERCADO X`): sem eles não
   dá para categorizar. `[você]` também ajuda a achar transferências entre as suas contas
   (item 7).

c. **Você vê antes de enviar.** Depois da leitura, nada foi enviado ainda. O bot mostra:
   ```
   📄 Extrato @inter · 01/09 a 30/11
   Li 132 linhas. 🔒 Mascarei: seu nome (3×), CPF (1×), 12 nomes em Pix, 4 números.
   [👁️ Ver o que vai para a IA] [🤖 Categorizar] [❌ Cancelar]
   ```
   O 👁️ manda um `.txt` com exatamente o texto que seria enviado.

d. Também vão as listas de categorias e contas e a data de hoje, como no texto livre. O texto
   enviado e a resposta **nunca são logados**.

**4. A IA estrutura e categoriza; o código confere.** Chamadas de até 150 linhas, com *structured
outputs* (ADR 0008). Finalidade `import`, no mesmo teto mensal e no `/uso`. Para cada movimento,
a IA devolve:
`{line, date, description, amount_cents, kind, category_tag, own_transfer}`, mais o
`closing_balance` (saldo final), se houver.

A validação é do código:
- **O valor tem que aparecer escrito na linha `line`.** Isso barra valor inventado.
- `line` existe e não se repete.
- A data está no período e não é futura; `kind` é `income` ou `expense`.
- A categoria existe, senão vira Outros.

O que não passa vira "⚠️ 3 linhas não entendi", que o bot lista para você lançar à mão. A
descrição gravada é a da linha **original, sem máscara** (ela fica só no seu banco). A da IA serve
só para limpar o texto ("PIX ENVIADO [pessoa]" → "Pix enviado").

**5. Categoria:** `#tag` da legenda (vale para tudo) → regra aprendida (`category_rules`) pela
descrição original → sugestão da IA → Outros. As regras aprendidas valem mais que a IA, então a
segunda importação já sai mais certa.

**6. Uma importação pendente, confirmada de uma vez.**
- Os lançamentos nascem pendentes (`pending`), com `source = 'import'` e `import_id`. Pendentes
  ficam fora do saldo e do extrato, como hoje.
- O bot manda um resumo por categoria com:
  `[✅ Importar tudo] [🏷️ Revisar por categoria] [⚠️ Linhas que não entendi] [❌ Cancelar]`.
- **Revisar:** em cada categoria, listar as linhas (10 por página) e trocar a categoria de uma
  linha ou mover a categoria inteira. Cada troca ensina a regra, como no cartão de hoje.
- **Repetidos:** cada linha tem uma marca (conta + data + valor + tipo + descrição normalizada +
  ordem no dia). A marca que já existe numa importação anterior é pulada. Um lançamento já feito
  no bot com mesmo valor, dia e descrição parecida (a regra da ADR 0011) fica de fora e aparece
  como "🔁 14 já estavam no bot". Um toque inclui de volta.
- **`/importacoes`** lista as importações com **↩️ Desfazer importação**, que exclui o lote inteiro
  (exclusão lógica).
- **Efeitos colaterais:** confirmar uma importação **não dispara alerta de orçamento**. O resumo
  semanal e o mensal já trabalham pela data do lançamento, então meses antigos não aparecem como
  novidade.

**7. Várias contas: transferências e saldo.**
- **Transferência entre as suas contas.** Uma saída numa conta e uma entrada em outra, de mesmo
  valor, com até 2 dias de distância, ou uma linha com `[você]` ou `own_transfer`, viram sugestão:
  "🔄 5 parecem transferências entre suas contas". Ao aceitar, o par vira um único `transfer` (sem
  categoria). Se o outro lado já estava no bot (lançado à mão ou de outra importação), ele é
  reaproveitado, não duplicado. Se a outra conta ainda não foi importada, a linha fica como
  transferência para a conta escolhida.
- **Saldo.** Se o extrato tem o saldo final e ele está escrito na página, o bot oferece
  `💰 Ajustar o saldo inicial de @inter para bater com o extrato` (saldo inicial = saldo final −
  soma até a data). Assim, depois de importar, o `/saldo` bate com o banco.

**8. Fatura de cartão em PDF.** Na conta `@cartão`:
- **Compras:** viram despesas no cartão.
- **"Pagamento recebido":** é pulado. O pagamento já sai da conta corrente como transferência
  (ADR 0010), ou vira a sugestão do item 7.
- **Estornos e créditos:** viram receita no cartão.
- **Parcela "3/10":** vira **uma** despesa do valor da parcela, com a data movida para dentro do
  período da fatura (a data impressa costuma ser a da compra original). As parcelas futuras não
  são criadas, porque vêm na próxima fatura. O código não liga isso ao `installment_group_id` da
  ADR 0010: compras novas parceladas continuam pelo `/gasto … 10x`.

**9. Banco de dados** (uma migration nova, sem editar as antigas):
- Tabela `imports`:

  | Coluna | Para quê |
  |---|---|
  | `id`, `account_id` | Identificação e conta do extrato |
  | `file_sha256` | Arquivo, único entre as não canceladas |
  | `period_from`, `period_to` | Período do extrato |
  | `status` | `reading`, `pending`, `confirmed` ou `cancelled` |
  | `lines_total`, `lines_skipped`, `lines_failed` | Contagem das linhas |
  | `created_at`, `confirmed_at`, `deleted_at` | Datas |
- Em `transactions`: `import_id` (FK, nulo) e `import_line_hash` (nulo), com índice único em
  `(account_id, import_line_hash)` entre os não excluídos.
- O `CHECK` de `transactions.source` ganha `'import'` (um `DROP`/`ADD CONSTRAINT` na migration
  nova).

**10. Configuração (opcional):**

| Variável | Para quê |
|---|---|
| `IMPORT_ENABLED` | `false` desliga a importação (padrão `true`) |
| `IMPORT_OWNER_NAMES` | Seus nomes como aparecem nos extratos, separados por vírgula, para virar `[você]` |
| `IMPORT_MAX_LINES` | Teto de lançamentos por arquivo (padrão 1000) |

O modelo é o `OPENAI_MODEL`; nenhum modelo novo.

## Alternativas consideradas
- **Mandar o PDF inteiro para a OpenAI (entrada de arquivo):** funciona com qualquer layout e com
  PDF escaneado, sem biblioteca nova. Rejeitado como padrão: manda nome, CPF, conta e todos os
  saldos, não dá para mascarar nada e custa mais tokens. Pode voltar numa ADR futura como opção
  explícita ("este PDF não tem texto; enviar inteiro?"), se aparecer PDF escaneado de verdade.
- **Leitor por banco, sem IA para estruturar:** a mínima exposição (a IA só veria descrições para
  categorizar), mas exige um leitor para cada layout de cada banco, e eles mudam sem aviso.
  Rejeitado como base. Fica a porta aberta: um leitor dedicado pode entrar depois para um banco
  que a IA leia mal, sem mudar o resto do fluxo.
- **Só categorizar com a IA (sem datas e valores):** o código teria que achar sozinho data, valor
  e sinal em qualquer layout, que é o mesmo problema do item anterior. Datas e valores sem nome,
  CPF ou conta dizem pouco sobre você. Rejeitado.
- **`pdftotext` (poppler) ou outro binário:** lê melhor tabelas, mas precisa de um sistema na
  imagem (hoje distroless) e de CGO ou processo externo. Rejeitado.
- **`pdfcpu`:** é ótimo para manipular PDF, mas não extrai texto corrido de forma útil.
  Rejeitado.
- **OFX/CSV:** são exatos e não precisam de IA para ler. Fica para quando houver o arquivo; o
  fluxo a partir do item 4 é o mesmo.
- **Confirmar linha a linha:** são centenas de cartões. Rejeitado em favor do resumo com revisão.
- **Guardar o PDF em `attachments`:** daria para reprocessar depois, mas guardaria o documento
  com mais dado pessoal do bot. Rejeitado.

## Consequências
- Uma biblioteca nova (`ledongthuc/pdf`). Ela não tem tags de versão: o `go.mod` fixa um commit
  e o Dependabot avisa das novas.
- O que vai para a IA é texto de movimento mascarado e conferível pelo 👁️. Ainda vão descrições,
  datas e valores das linhas: sem isso não há categorização.
- O mascaramento é por padrão (regex), então pode deixar passar algo num layout novo. O 👁️ existe
  para isso. Uma máscara que faltar vira teste e correção.
- A leitura depende de o PDF ter texto. Se algum banco gerar só imagem, ele fica de fora até uma
  ADR futura.
- Os testes geram extratos falsos com o `fpdf` que já está no projeto (layouts parecidos com os
  dos bancos), e a IA é a falsa (httptest). Nenhum extrato real entra no repositório. A primeira
  importação real será na sua VPS.
- Custo: algumas chamadas por extrato (150 linhas por chamada), contadas no `/uso` como `import`
  e limitadas pelo teto mensal e pelo `RATE_LIMIT_AI`.
