# 0049 — Fase 10: pontos de atenção

- **Fase:** 10
- **Versão:** 1.2.0 (planejada)
- **Branch:** `claude/gallant-fermi-a6b7dt` (escopo de `feat/f10-atencao`)
- **Data:** 2026-12-22
- **ADRs relacionadas:** 0018 §4, 0015

## O que mudou
Nova aba **Atenção**, e os 3 pontos principais no topo da Visão geral. Cada ponto mostra:
- a gravidade (ícone + rótulo + cor: Crítico, Importante, Atenção, Dica);
- um título com o número ("Alimentação 38% acima da média");
- o detalhe que o explica;
- um link para onde olhar (a categoria na aba Para onde vai ou a aba Compromissos).

## Por quê
ADR 0018 §4: dizer o que merece atenção, sem IA e sempre com o número.

## Como funciona
`app/attention.go`: `attentionFor` é uma função pura, sem banco, testada por tabela. Os
limiares são constantes `Attn…` no topo do arquivo. As regras:

| Regra | Quando | Gravidade |
|---|---|---|
| `categoria` | ≥ 30% acima da média de 3 meses **e** ≥ R$ 50 a mais | Atenção; Importante a partir de 60% |
| `orcamento` | ≥ 100% / ≥ 80% / no ritmo de passar (ADR 0015 §2) | Importante / Atenção / Atenção |
| `sobra` | despesas maiores que receitas no mês | Importante |
| `reserva` | abaixo de 3 meses (só sem filtro) | Atenção; Crítico abaixo de 1 mês |
| `comprometido` | acima de 30% da renda média (só sem filtro) | Atenção; Importante acima de 50% |
| `recorrencia` | ocorrência do mês ≥ 10% mais cara que a anterior | Atenção |
| `fora-do-padrao` | gasto ≥ 3× a mediana da categoria em 6 meses (≥ 5 gastos, ≥ R$ 100; fora fixos), até 5 | Dica |
| `assinatura` | mesma descrição, um lançamento por mês, valor até 5% diferente, 3 meses seguidos, sem `/recorrente` parecido, até 5 | Dica |

A ordem é pela gravidade e, dentro dela, pelo tamanho. `Ledger.Attention` busca os orçamentos
(sem filtro de conta) e as recorrências; o `Dashboard` já devolve `Attention`.

## Como testar
`go test ./internal/app/ -run TestAttentionRules` (sem banco) e
`./internal/dashboard/ -run AttentionTab`.

## Configuração
Nenhuma. Os limiares ficam no código (mudar é um commit).

## Impactos e limitações
- O "fora do padrão" compara com a categoria do lançamento (a subcategoria, se houver): uma
  categoria raiz que mistura gastos muito diferentes daria alarmes falsos.
- A "assinatura" depende de a descrição se repetir. Lançamentos com descrições diferentes para o
  mesmo serviço não são reconhecidos.
