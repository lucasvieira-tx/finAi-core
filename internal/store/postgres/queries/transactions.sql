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

-- name: ListTransactionViews :many
-- Extrato: lançamentos confirmados mais recentes primeiro, com nomes de conta e categoria.
SELECT
    t.id, t.kind, t.amount_cents, t.description, t.occurred_at, t.status, t.created_at,
    a.name AS account_name,
    ta.name AS transfer_account_name,
    c.name AS category_name,
    p.name AS parent_category_name
FROM transactions t
JOIN accounts a ON a.id = t.account_id
LEFT JOIN accounts ta ON ta.id = t.transfer_account_id
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN categories p ON p.id = c.parent_id
WHERE t.deleted_at IS NULL AND t.status = 'confirmed'
ORDER BY t.occurred_at DESC, t.id DESC
LIMIT $1 OFFSET $2;

-- name: GetTransactionView :one
SELECT
    t.id, t.kind, t.amount_cents, t.description, t.occurred_at, t.status, t.created_at,
    t.category_id, t.account_id,
    a.name AS account_name,
    ta.name AS transfer_account_name,
    c.name AS category_name,
    p.name AS parent_category_name
FROM transactions t
JOIN accounts a ON a.id = t.account_id
LEFT JOIN accounts ta ON ta.id = t.transfer_account_id
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN categories p ON p.id = c.parent_id
WHERE t.id = $1 AND t.deleted_at IS NULL;

-- name: GetLastCreatedTransactionID :one
-- O lançamento confirmado registrado por último (o alvo do /desfazer), independente da data
-- em que ocorreu. Pendentes ficam de fora: eles têm o próprio botão de cancelar.
SELECT id FROM transactions
WHERE deleted_at IS NULL AND status = 'confirmed'
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: SoftDeleteTransaction :execrows
UPDATE transactions SET deleted_at = now(), updated_at = now()
WHERE id = $1 AND deleted_at IS NULL;

-- name: ConfirmTransaction :execrows
UPDATE transactions SET status = 'confirmed', updated_at = now()
WHERE id = $1 AND status = 'pending' AND deleted_at IS NULL;

-- name: CancelPendingTransaction :execrows
UPDATE transactions SET deleted_at = now(), updated_at = now()
WHERE id = $1 AND status = 'pending' AND deleted_at IS NULL;

-- name: SetPendingTransactionCategory :execrows
UPDATE transactions SET category_id = $2, updated_at = now()
WHERE id = $1 AND status = 'pending' AND deleted_at IS NULL;

-- name: SetPendingTransactionAccount :execrows
UPDATE transactions SET account_id = $2, updated_at = now()
WHERE id = $1 AND status = 'pending' AND deleted_at IS NULL AND kind <> 'transfer';
