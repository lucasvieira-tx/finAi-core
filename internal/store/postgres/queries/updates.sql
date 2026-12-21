-- name: MarkUpdateProcessed :execrows
-- Retorna 1 se o update é novo, 0 se já foi processado (idempotência, RNF-09).
INSERT INTO processed_updates (update_id) VALUES ($1) ON CONFLICT (update_id) DO NOTHING;
