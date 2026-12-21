-- name: CreateRecurrence :one
INSERT INTO recurrences (kind, amount_cents, description, category_id, account_id, frequency, day, month, next_on)
VALUES (sqlc.arg(kind), sqlc.arg(amount_cents), sqlc.arg(description), sqlc.arg(category_id), sqlc.arg(account_id),
        sqlc.arg(frequency), sqlc.arg(day), sqlc.narg(month), sqlc.arg(next_on))
RETURNING id;

-- name: ListRecurrences :many
-- Recorrências não excluídas, com os nomes para exibir (as pausadas também).
SELECT r.id, r.kind, r.amount_cents, r.description, r.category_id, r.account_id, r.frequency, r.day, r.month,
       r.next_on, r.paused_at, c.name AS category_name, p.name AS parent_category_name, a.name AS account_name
FROM recurrences r
JOIN categories c ON c.id = r.category_id
LEFT JOIN categories p ON p.id = c.parent_id
JOIN accounts a ON a.id = r.account_id
WHERE r.deleted_at IS NULL
  AND (sqlc.narg(id)::BIGINT IS NULL OR r.id = sqlc.narg(id)::BIGINT)
  AND (sqlc.narg(due_on)::DATE IS NULL OR (r.paused_at IS NULL AND r.next_on <= sqlc.narg(due_on)::DATE))
ORDER BY r.next_on, r.id;

-- name: PauseRecurrence :execrows
UPDATE recurrences SET paused_at = now() WHERE id = sqlc.arg(id) AND deleted_at IS NULL AND paused_at IS NULL;

-- name: ResumeRecurrence :execrows
UPDATE recurrences SET paused_at = NULL, next_on = sqlc.arg(next_on)
WHERE id = sqlc.arg(id) AND deleted_at IS NULL AND paused_at IS NOT NULL;

-- name: DeleteRecurrence :execrows
UPDATE recurrences SET deleted_at = now() WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: AdvanceRecurrence :execrows
-- Avança a próxima data só se ela ainda for a que foi lida (evita rodar duas vezes).
UPDATE recurrences SET next_on = sqlc.arg(next_on)
WHERE id = sqlc.arg(id) AND next_on = sqlc.arg(from_on) AND deleted_at IS NULL AND paused_at IS NULL;

-- name: CreateRecurringTransaction :one
-- Lançamento pendente gerado por uma recorrência.
INSERT INTO transactions (kind, amount_cents, description, occurred_at, account_id, category_id, status, source, recurrence_id)
VALUES (sqlc.arg(kind), sqlc.arg(amount_cents), sqlc.arg(description), sqlc.arg(occurred_at), sqlc.arg(account_id),
        sqlc.arg(category_id), 'pending', 'recurring', sqlc.arg(recurrence_id))
RETURNING id;
