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
