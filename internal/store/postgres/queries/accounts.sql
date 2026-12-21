-- name: GetDefaultAccount :one
SELECT * FROM accounts WHERE is_default AND archived_at IS NULL;

-- name: GetAccount :one
SELECT * FROM accounts WHERE id = $1;

-- name: ListActiveAccounts :many
SELECT * FROM accounts WHERE archived_at IS NULL ORDER BY is_default DESC, name;

-- name: AccountBalances :many
-- Saldo = saldo inicial + receitas - despesas ± transferências, só de lançamentos confirmados,
-- não excluídos e já ocorridos (parcelas futuras não contam).
SELECT
    a.id,
    a.name,
    a.type,
    (a.initial_balance_cents + COALESCE(SUM(
        CASE
            WHEN t.kind = 'income'   AND t.account_id = a.id          THEN t.amount_cents
            WHEN t.kind = 'expense'  AND t.account_id = a.id          THEN -t.amount_cents
            WHEN t.kind = 'transfer' AND t.account_id = a.id          THEN -t.amount_cents
            WHEN t.kind = 'transfer' AND t.transfer_account_id = a.id THEN t.amount_cents
            ELSE 0
        END), 0))::BIGINT AS balance_cents
FROM accounts a
LEFT JOIN transactions t
    ON (t.account_id = a.id OR t.transfer_account_id = a.id)
   AND t.deleted_at IS NULL
   AND t.status = 'confirmed'
   AND t.occurred_at <= now()
WHERE a.archived_at IS NULL
GROUP BY a.id
ORDER BY a.is_default DESC, a.name;

-- name: CreateAccount :one
INSERT INTO accounts (name, type, initial_balance_cents, closing_day, due_day)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: RenameAccount :execrows
UPDATE accounts SET name = $2, updated_at = now() WHERE id = $1 AND archived_at IS NULL;

-- name: SetAccountInitialBalance :execrows
UPDATE accounts SET initial_balance_cents = $2, updated_at = now() WHERE id = $1 AND archived_at IS NULL;

-- name: SetCardDays :execrows
UPDATE accounts SET closing_day = $2, due_day = $3, updated_at = now()
WHERE id = $1 AND type = 'credit_card' AND archived_at IS NULL;

-- name: ClearDefaultAccount :exec
UPDATE accounts SET is_default = FALSE, updated_at = now() WHERE is_default;

-- name: MakeDefaultAccount :execrows
UPDATE accounts SET is_default = TRUE, updated_at = now() WHERE id = $1 AND archived_at IS NULL;

-- name: ArchiveAccount :execrows
-- A conta padrão não pode ser arquivada (troque a padrão antes).
UPDATE accounts SET archived_at = now(), updated_at = now()
WHERE id = $1 AND NOT is_default AND archived_at IS NULL;
