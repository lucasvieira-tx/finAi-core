-- name: GetCategoryRule :one
-- Regra ativa para a descrição normalizada (ignora regras cuja categoria foi arquivada).
SELECT r.id, r.category_id
FROM category_rules r
JOIN categories c ON c.id = r.category_id
WHERE r.kind = $1 AND r.pattern = $2 AND c.archived_at IS NULL;

-- name: UpsertCategoryRule :exec
INSERT INTO category_rules (kind, pattern, category_id)
VALUES ($1, $2, $3)
ON CONFLICT (kind, pattern) DO UPDATE
SET category_id = EXCLUDED.category_id, updated_at = now();

-- name: TouchCategoryRule :exec
UPDATE category_rules SET hits = hits + 1 WHERE id = $1;
