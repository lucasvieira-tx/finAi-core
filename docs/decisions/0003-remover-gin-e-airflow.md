# 0003 — Remover Gin e Airflow/Temporal

- **Status:** Aceita
- **Data:** 2026-12-21
- **Aprovado por:** João Lucas (2026-12-21)

## Contexto
Sem dashboard, não há API REST pública: o único endpoint HTTP é o webhook do Telegram mais o
health check. Os jobs agendados (recorrências, resumos, alertas, backup) são poucos, leves e de
um único usuário.

## Decisão
- HTTP com **`net/http` da biblioteca padrão** (o roteador do Go 1.22+ já suporta métodos e
  parâmetros de rota).
- Agendamento com **scheduler interno** no próprio processo (`robfig/cron/v3`), com estado das
  execuções no banco para não perder nem duplicar jobs após um restart.

## Alternativas consideradas
- **Gin:** bom, mas desnecessário para 2 rotas. Pode voltar se um dashboard surgir.
- **Airflow/Temporal:** infraestrutura pesada (vários serviços, mais RAM na VPS) para meia dúzia
  de jobs diários.

## Consequências
- Menos dependências e menos memória na VPS
- Se os jobs crescerem muito, reavaliar (ADR nova)
