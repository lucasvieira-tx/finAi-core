-- name: RecordAICall :exec
INSERT INTO ai_calls (purpose, model, input_tokens, output_tokens, cost_micro_usd, latency_ms, success, error_kind)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: AIUsageSince :one
-- Chamadas e custo desde um instante (ex.: início do mês no fuso do app).
SELECT
    COUNT(*)::BIGINT                       AS calls,
    COALESCE(SUM(cost_micro_usd), 0)::BIGINT AS cost_micro_usd
FROM ai_calls
WHERE created_at >= $1;

-- name: AIUsageByPurposeSince :many
-- Chamadas e custo por finalidade desde um instante (para o /uso e o teto mensal).
SELECT
    purpose,
    COUNT(*)::BIGINT                         AS calls,
    COALESCE(SUM(cost_micro_usd), 0)::BIGINT AS cost_micro_usd
FROM ai_calls
WHERE created_at >= $1
GROUP BY purpose
ORDER BY cost_micro_usd DESC, purpose;
