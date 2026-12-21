-- name: CreateTransaction :one
INSERT INTO transactions (
    kind, amount_cents, description, occurred_at, account_id, category_id,
    transfer_account_id, status, source
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9
)
RETURNING *;

-- name: GetTransaction :one
SELECT * FROM transactions WHERE id = $1 AND deleted_at IS NULL;
