# 0002 — PostgreSQL em vez de MongoDB

- **Status:** Aceita
- **Data:** 2026-12-21
- **Aprovado por:** João Lucas (2026-12-21)

## Contexto
Os dados são altamente relacionais (transação → conta, categoria, orçamento, parcelas) e o
núcleo do produto são **agregações** para relatórios (somas por período, categoria e conta).
Precisamos de precisão monetária e consistência transacional (ex.: transferência = dois lados).

## Decisão
**PostgreSQL 17** (em Docker), com valores em centavos (`BIGINT`) e migrations em SQL versionado.

## Alternativas consideradas
- **MongoDB** (original): flexível, mas agregações e integridade referencial são mais
  trabalhosas, e não há ganho real para um esquema que é estável.
- **SQLite**: o mais simples de operar (um arquivo, backup = copiar o arquivo) e suficiente para
  um usuário. Fica como alternativa válida. Perde em concorrência e em tipos/funções de data,
  e migrar depois dá trabalho.

## Consequências
- SQL facilita relatórios (`GROUP BY`, `date_trunc`, window functions)
- Foreign keys e transações garantem consistência
- Exige um container a mais na VPS (custo baixo de operação)
