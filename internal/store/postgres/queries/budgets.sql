-- name: UpsertBudget :one
-- Cria ou troca o limite da categoria.
INSERT INTO budgets (category_id, limit_cents) VALUES (sqlc.arg(category_id), sqlc.arg(limit_cents))
ON CONFLICT (category_id) DO UPDATE SET limit_cents = EXCLUDED.limit_cents, updated_at = now()
RETURNING id;

-- name: DeleteBudget :execrows
DELETE FROM budgets WHERE category_id = sqlc.arg(category_id);

-- name: ListBudgets :many
-- Orçamentos de categorias ativas (arquivar a categoria tira o orçamento da lista).
SELECT b.id, b.category_id, b.limit_cents, c.name AS category_name, c.parent_id, p.name AS parent_name
FROM budgets b
JOIN categories c ON c.id = b.category_id AND c.archived_at IS NULL
LEFT JOIN categories p ON p.id = c.parent_id
ORDER BY coalesce(p.name, c.name), c.parent_id NULLS FIRST, c.name;

-- name: ClaimBudgetAlert :execrows
-- Marca o alerta do nível no mês. 0 linhas = já tinha sido enviado.
INSERT INTO budget_alerts (budget_id, month, level) VALUES (sqlc.arg(budget_id), sqlc.arg(month), sqlc.arg(level))
ON CONFLICT DO NOTHING;
