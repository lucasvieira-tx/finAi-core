-- name: GetDefaultAccount :one
SELECT * FROM accounts WHERE is_default AND archived_at IS NULL;

-- name: GetAccount :one
SELECT * FROM accounts WHERE id = $1;

-- name: ListActiveAccounts :many
SELECT * FROM accounts WHERE archived_at IS NULL ORDER BY is_default DESC, name;
