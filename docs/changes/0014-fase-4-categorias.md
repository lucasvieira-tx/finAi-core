# 0014 — Categorias pelo bot: criar, subcategoria, renomear e arquivar

- **Fase:** 4
- **Versão:** 0.5.0 (em andamento)
- **Branch:** `feat/f4-categorias`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0009

## O que mudou
O `/categorias` continua listando as categorias e as #tags, e agora traz botões:
**➕ Nova despesa · ➕ Nova receita · ⚙️ Gerenciar despesas · ⚙️ Gerenciar receitas**.
Em "Gerenciar", cada categoria abre um menu com as subcategorias, **➕ Subcategoria**,
**✏️ Renomear** e **🗄️ Arquivar** (com confirmação). O nome é pedido com uma pergunta (ADR 0009):
é só responder à mensagem do bot.

Para criar em uma linha: `/categoria nova Pets`, `/categoria nova Padaria #alimentacao`
(subcategoria de Alimentação), `/categoria nova receita Bônus`.

## Por quê
PRD RF-04 (listar, criar, renomear, arquivar e criar subcategorias). Plano da Fase 4.

## Como funciona
- **Regras de nome:** até 40 caracteres, com letras ou números. A #tag (nome sem acento,
  espaço e pontuação) não pode repetir a de outra categoria ativa do **mesmo tipo**, nem de uma
  subcategoria: assim `#tag` nunca fica ambígua. "Pets" em despesa e em receita pode.
- **Dois níveis:** subcategoria só em categoria principal; ela herda o tipo da principal.
- **Arquivar** uma principal arquiva as subcategorias junto. Arquivada some do `/categorias`, das
  #tags, do seletor 🏷️, das regras aprendidas e da lista enviada à IA; os lançamentos antigos
  continuam com ela (o extrato mostra o nome). O nome pode ser usado de novo depois.
- **"Outros"** (principal) não pode ser renomeada nem arquivada: é o destino padrão.
- Resposta inválida (nome repetido, vazio, longo demais) volta como nova pergunta com o motivo.

| Arquivo | Papel |
|---|---|
| `internal/app/categories.go` | `Category`, `CreateCategory`, `RenameCategory`, `ArchiveCategory` e as regras |
| `internal/transport/telegram/categories.go` | `/categorias`, `/categoria`, botões `cat:*`, perguntas `cat_new`/`cat_rename` |
| `internal/store/postgres/queries/categories.sql` | `CreateCategory`, `RenameCategory`, `ArchiveCategory` |

## Como testar
```bash
make test
```
Cobertos: criar raiz e subcategoria (tipo herdado, tag nova funcionando no `/gasto`), nomes
inválidos e repetidos (maiúsculas, pontuação, tag de subcategoria), três níveis, renomear (para a
própria tag, para tag existente), proteção do "Outros", arquivar com subcategorias (somem da
lista e das tags, histórico mantido, nome reutilizável), todos os botões e voltas, perguntas com
erro reaberto, escape de HTML e as variações do `/categoria nova`.

No Telegram:
```
/categorias → ⚙️ Gerenciar despesas → Alimentação → ➕ Subcategoria → (responda) Padaria
/gasto 12 pão #padaria   → Padaria (Alimentação)
/categoria nova Pets
```

## Configuração
Nenhuma (sem migration nova).

## Impactos e limitações
- Não há "desarquivar" pelo bot: crie de novo com o mesmo nome (os lançamentos antigos ficam
  com a arquivada).
- Mover uma subcategoria para outra principal ou trocar o tipo não é possível.
