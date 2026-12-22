# 0041 — Fase 9: importação de extratos no bot

- **Fase:** 9
- **Versão:** 1.1.0 (não lançada)
- **Branch:** `claude/gallant-fermi-a6b7dt` (escopo de `feat/f9-importacao`)
- **Data:** 2026-12-22
- **ADRs relacionadas:** 0017 §1, §3c, §4, §5, §6, §9 e §10

## O que mudou
Agora dá para mandar o PDF do extrato no bot. O fluxo:
1. O bot lê o PDF e mostra uma prévia: quantas linhas leu, quantas ficaram de fora (cabeçalho,
   rodapé) e o que mascarou. Nada foi enviado à IA ainda.
2. **👁️ Ver o que vai para a IA** manda um `.txt` com exatamente o texto que será enviado.
3. **🤖 Categorizar** manda esse texto para a IA. O bot confere cada movimento e monta uma
   importação pendente, com resumo por categoria.
4. **✅ Importar tudo** grava tudo de uma vez. **❌ Cancelar** descarta.

`/importacoes` lista as importações, com **↩️ Desfazer** para o lote inteiro.

## Por quê
Ter um histórico inicial e lançar várias contas sem digitar mês a mês (ADR 0017).

## Como funciona
- **Banco** (`migrations/00010_importacoes.sql`):
  - tabela `imports`;
  - `transactions.import_id` e `import_line_hash`, com índice único por conta entre os não
    excluídos;
  - `source = 'import'`;
  - um arquivo só pode ter uma importação ativa (índice único parcial em `file_sha256`).
  - `CountPending` (resumo semanal e `/status`) ignora os pendentes de importação.
- **Leitura** (`app.Importer.Read`): confere o tamanho (10 MB) e se o arquivo já foi importado,
  lê `@conta` e `#categoria` da legenda e chama `statement.Read`. O resultado fica **só em
  memória**, como rascunho, por até 1 hora e no máximo 10 de uma vez. O PDF não é guardado.
  - *Diferença da ADR:* não há a fase `reading` na tabela `imports`. A linha só é criada
    depois da IA, então uma importação abandonada não deixa nada no banco.
- **IA** (`Categorize`):
  - blocos de 100 linhas (a ADR permite até 150), com as 8 linhas anteriores como contexto;
  - finalidade `import`, timeout de 2 min (campo novo `ai.Request.Timeout`), até 12 mil tokens
    de saída.
- **Conferência:**
  - a linha citada pela IA tem que estar no bloco e aparecer uma vez só;
  - **o valor tem que estar escrito na linha original**;
  - o tipo é despesa ou receita;
  - a data vai de 2 anos atrás até hoje.
  - O que falha, ou a linha com valor que a IA deixou de fora (menos saldo, total e limite), vai
    para "⚠️ não entendi", com o texto original. Essa lista fica em memória.
- **Descrição:** a linha original sem datas e valores. Ela não tem máscara: a descrição fica só
  no seu banco.
- **Categoria:** `#tag` da legenda (quando existe para o tipo) → regra aprendida → sugestão da
  IA → Outros.
- **Repetidos:**
  - a mesma marca de linha (conta + dia + tipo + valor + descrição + ordem entre as iguais) de
    uma importação anterior;
  - ou um lançamento do mesmo tipo, valor e dia com descrição parecida. Cada lançamento existente
    absorve uma linha só, então duas compras iguais no mesmo dia contam como duas.
  - Os repetidos ficam de fora e aparecem como "🔁 N já estavam no bot".
- **Gravação:** a importação e todos os lançamentos pendentes entram numa transação só
  (`Store.CreateImportWithTransactions`). Confirmar, cancelar e desfazer também agem no lote,
  em transação.
- **Orçamento:** confirmar uma importação não dispara alerta de orçamento.
- **No bot** (`telegram/imports.go`):
  - `HandleMedia(MediaFile)` trata o PDF (pelo MIME ou pela extensão). Outros arquivos recebem a
    mensagem de antes.
  - Sem `@conta`, o bot pergunta a conta com botões.
  - O 🤖 responde o botão na hora e mostra "Lendo N linhas…". Se a IA falhar, aparecem
    🤖 Tentar de novo e ❌ Cancelar, e o rascunho continua.
  - Os botões são `imp:<ação>:<chave|id>`.
- **Configuração:** `IMPORT_ENABLED`, `IMPORT_OWNER_NAMES` e `IMPORT_MAX_LINES` (1–5000).
  `Media.FileName` é novo. No `/uso`, aparece "importação de extratos".
- **statement:** `Statement.Dropped` conta as linhas sem data nem valor, para a prévia.

## Como testar
```bash
make test   # integração com Postgres (Docker ou TEST_DATABASE_URL)
```
- `internal/app/imports_test.go` cobre:
  - o fluxo inteiro: regra aprendida vencendo a IA, valor inventado, data futura, linha
    esquecida, pendente fora do saldo e do extrato, confirmar, arquivo repetido, desfazer e
    reimportar;
  - repetidos (marca de linha, lançamento à mão, duas compras iguais) e cancelamento;
  - 230 linhas em 3 blocos, com o contexto;
  - erros.
- `internal/transport/telegram/imports_test.go` cobre:
  - o fluxo pelo bot: escolher a conta, prévia, 👁️ sem dados pessoais, 🤖, ⚠️, ✅, `/saldo`,
    `/extrato`, `/importacoes` e ↩️;
  - cancelar antes da IA, IA fora do ar com Tentar de novo, outros arquivos, PDF falso, conta
    inexistente e PDF sem texto.

A migration foi conferida subindo, descendo e subindo de novo.

No bot real: mande um PDF de extrato com `@conta` na legenda, toque em 👁️, confira o `.txt`,
toque em 🤖 e, se o resumo estiver certo, em ✅.

## Configuração
- Migration `00010` (roda sozinha com `MIGRATE_ON_START`).
- Variáveis novas, todas com padrão: `IMPORT_ENABLED=true`, `IMPORT_OWNER_NAMES=` (recomendado:
  seus nomes como aparecem nos extratos) e `IMPORT_MAX_LINES=1000`.
- Rollback: o `down` da 00010 falha se já houver lançamentos com `source = 'import'`. Desfaça as
  importações (ou exclua esses lançamentos) antes de voltar a versão.

## Impactos e limitações
- Ficam para as próximas etapas:
  - revisar por categoria e "incluir de volta" um repetido (`feat/f9-revisao`);
  - transferências entre contas, ajuste do saldo e detalhes da fatura de cartão
    (`feat/f9-contas`).
- O rascunho e a lista de "não entendi" ficam em memória: um reinício pede o PDF de novo, e a
  lista some (o resumo continua com a contagem).
- A busca de repetidos olha todas as contas, como a do comprovante. Um gasto igual no mesmo dia
  em outra conta pode ser tomado por repetido. Ele aparece na contagem, e a revisão vai permitir
  incluir de volta.
- A regra aprendida usa a descrição inteira do banco. Descrições com códigos que mudam a cada
  compra não reaproveitam a regra.
- A IA ainda não foi testada com um extrato real: a primeira importação real será na sua VPS.
