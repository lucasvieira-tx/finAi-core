# 0042 — Fase 9: revisar a importação por categoria

- **Fase:** 9
- **Versão:** 1.1.0 (não lançada)
- **Branch:** `claude/gallant-fermi-a6b7dt` (escopo de `feat/f9-revisao`)
- **Data:** 2026-12-22
- **ADRs relacionadas:** 0017 §5 e §6

## O que mudou
Antes do ✅, o resumo da importação pendente ganhou dois botões:

- **🏷️ Revisar por categoria**
  - lista cada categoria exata (com a subcategoria), com quantidade e soma;
  - numa categoria, as linhas aparecem em páginas de 8, cada uma com data, valor e descrição;
  - **✏️ n** troca a categoria daquela linha;
  - **🏷️ Mover todas** leva a categoria inteira para outra;
  - cada troca **ensina a regra**: as próximas importações e o texto livre já usam a nova
    categoria.
- **🔁 Repetidos (n)**
  - lista as linhas que ficaram de fora por já estarem no bot;
  - as que só **pareciam** um lançamento existente (mesmo tipo, valor e dia, descrição parecida)
    podem voltar com **➕ n**, por exemplo duas compras iguais no mesmo dia;
  - a mesma linha de uma importação anterior não volta: seria a mesma compra.

## Por quê
Faltavam no plano da Fase 9: corrigir a categoria de muitas linhas de uma vez sem confirmar
uma a uma. Faltava também desfazer um falso repetido, o caso deixado em aberto na 0041.

## Como funciona
- **Queries** em `queries/imports.sql`:
  - `ImportCategoryGroups` agrupa pela categoria exata (o resumo continua pela raiz);
  - `ListImportGroupTransactions` traz as linhas de uma categoria, paginadas
    (`IS NOT DISTINCT FROM` para "sem categoria");
  - `GetImportTransaction` confere que a linha é daquela importação;
  - `MoveImportCategory` faz o `UPDATE … RETURNING description`;
  - `UnskipImportLine` diminui `lines_skipped` e alarga o período.
- **Store:**
  - `MoveImportCategory` move as linhas e grava as regras (uma por descrição) na mesma
    transação;
  - `IncludeImportLine` atualiza a importação e cria o lançamento pendente, também numa
    transação só.
- **App** (`app/imports_review.go`):
  - `Groups`, `Group(página)`, `LineKind`;
  - `SetLineCategory` usa o `Ledger.SetCategory`, que já aprende a regra;
  - `MoveCategory` confere que a categoria nova é ativa e do mesmo tipo;
  - `IncludeDuplicate` reserva a linha antes de gravar, então dois toques incluem uma vez só.
  - Tudo exige a importação pendente.
  - Os repetidos ficam em memória, ao lado das linhas não entendidas (`ImportSummary.Duplicates`).
- **Bot** (`telegram/imports_review.go`):
  - botões `imp:rev`, `grp`, `ln`/`lr`/`ls` (uma linha), `mv`/`mr`/`ms` (mover todas) e
    `dup`/`inc`;
  - os seletores de categoria reaproveitam `categoryRootButtons`/`categoryChildButtons`;
  - depois de trocar uma linha, o bot volta para a mesma categoria e página; se a categoria
    ficou vazia, volta para a lista.
- **Resumo:** sem a linha em branco sobrando no fim.

## Como testar
```bash
make test
```
- `internal/app/imports_review_test.go` cobre:
  - grupos;
  - uma linha para uma subcategoria, com a regra gravada;
  - linha de outra importação;
  - mover para uma categoria de outro tipo, que é recusado;
  - mover todas, com uma regra por descrição;
  - incluir um repetido uma vez só;
  - tudo bloqueado depois de confirmar;
  - repetido por marca de linha, que não volta.
- `internal/transport/telegram/imports_review_test.go` cobre o fluxo no bot:
  - 10 linhas em 2 páginas;
  - trocar uma linha;
  - mover 9;
  - ➕ incluir o Uber parecido;
  - o resumo atualizado;
  - os botões velhos depois de confirmar;
  - o `/saldo`.

## Configuração
Nenhuma variável nova, nem migration nova.

## Impactos e limitações
- A lista de repetidos fica em memória: se o bot reiniciar, a contagem continua no resumo, mas o
  botão 🔁 some.
- Mover uma categoria inteira grava uma regra por descrição. Descrições com códigos que mudam
  (ex.: número do pedido) geram regras que talvez não se repitam.
