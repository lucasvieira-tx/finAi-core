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
    t.installment_n, t.installment_total,
    EXISTS (SELECT 1 FROM attachments an
            WHERE an.deleted_at IS NULL AND (an.transaction_id = t.id OR an.transaction_id IN
                (SELECT g.id FROM transactions g WHERE g.installment_group_id = t.installment_group_id))) AS has_attachment,
    a.name AS account_name,
    ta.name AS transfer_account_name,
    c.name AS category_name,
    p.name AS parent_category_name
FROM transactions t
JOIN accounts a ON a.id = t.account_id
LEFT JOIN accounts ta ON ta.id = t.transfer_account_id
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN categories p ON p.id = c.parent_id
-- Parcelas futuras ficam de fora até a data delas (aparecem no /fatura).
WHERE t.deleted_at IS NULL AND t.status = 'confirmed' AND t.occurred_at <= now()
ORDER BY t.occurred_at DESC, t.id DESC
LIMIT $1 OFFSET $2;

-- name: GetTransactionView :one
SELECT
    t.id, t.kind, t.amount_cents, t.description, t.occurred_at, t.status, t.source, t.created_at,
    t.category_id, t.account_id, t.installment_group_id, t.installment_n, t.installment_total,
    COALESCE((SELECT SUM(g.amount_cents) FROM transactions g
              WHERE g.installment_group_id = t.installment_group_id AND g.deleted_at IS NULL), 0)::BIGINT AS group_total_cents,
    EXISTS (SELECT 1 FROM attachments an
            WHERE an.deleted_at IS NULL AND (an.transaction_id = t.id OR an.transaction_id IN
                (SELECT g.id FROM transactions g WHERE g.installment_group_id = t.installment_group_id))) AS has_attachment,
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
-- Exclui o lançamento e, se for parcela, todo o parcelamento.
UPDATE transactions SET deleted_at = now(), updated_at = now()
WHERE deleted_at IS NULL AND (transactions.id = sqlc.arg(id) OR transactions.installment_group_id = (SELECT x.installment_group_id FROM transactions x WHERE x.id = sqlc.arg(id)));

-- As operações em pendentes valem para o lançamento e todo o parcelamento dele.

-- name: ConfirmTransaction :execrows
UPDATE transactions SET status = 'confirmed', updated_at = now()
WHERE status = 'pending' AND deleted_at IS NULL AND (transactions.id = sqlc.arg(id) OR transactions.installment_group_id = (SELECT x.installment_group_id FROM transactions x WHERE x.id = sqlc.arg(id)));

-- name: CancelPendingTransaction :execrows
UPDATE transactions SET deleted_at = now(), updated_at = now()
WHERE status = 'pending' AND deleted_at IS NULL AND (transactions.id = sqlc.arg(id) OR transactions.installment_group_id = (SELECT x.installment_group_id FROM transactions x WHERE x.id = sqlc.arg(id)));

-- name: SetPendingTransactionCategory :execrows
UPDATE transactions SET category_id = sqlc.arg(category_id), updated_at = now()
WHERE status = 'pending' AND deleted_at IS NULL AND (transactions.id = sqlc.arg(id) OR transactions.installment_group_id = (SELECT x.installment_group_id FROM transactions x WHERE x.id = sqlc.arg(id)));

-- name: SetPendingTransactionAccount :execrows
UPDATE transactions SET account_id = sqlc.arg(account_id), updated_at = now()
WHERE status = 'pending' AND deleted_at IS NULL AND kind <> 'transfer' AND (transactions.id = sqlc.arg(id) OR transactions.installment_group_id = (SELECT x.installment_group_id FROM transactions x WHERE x.id = sqlc.arg(id)));

-- name: CreateInstallment :one
INSERT INTO transactions (
    kind, amount_cents, description, occurred_at, account_id, category_id,
    status, source, installment_group_id, installment_n, installment_total
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
)
RETURNING *;

-- name: CardPeriodTotal :one
-- Total de uma fatura: despesas menos receitas (estornos) do cartão no período [de, até).
SELECT COALESCE(SUM(CASE WHEN kind = 'expense' THEN amount_cents
                         WHEN kind = 'income'  THEN -amount_cents
                         ELSE 0 END), 0)::BIGINT AS total_cents
FROM transactions
WHERE account_id = $1 AND deleted_at IS NULL AND status = 'confirmed'
  AND occurred_at >= sqlc.arg(from_at) AND occurred_at < sqlc.arg(to_at);

-- Edição de lançamento confirmado. Com following = true, vale também para as parcelas seguintes
-- do mesmo parcelamento (installment_n maior); sem parcelamento, só o próprio lançamento.

-- name: EditConfirmedTransactions :execrows
-- Campos nulos não mudam; shift_seconds desloca a data (a mesma diferença em todas as parcelas).
UPDATE transactions AS t SET
    amount_cents = COALESCE(sqlc.narg(amount_cents)::BIGINT, t.amount_cents),
    description  = COALESCE(sqlc.narg(description)::TEXT, t.description),
    occurred_at  = t.occurred_at + make_interval(secs => COALESCE(sqlc.narg(shift_seconds)::BIGINT, 0)),
    category_id  = COALESCE(sqlc.narg(category_id)::BIGINT, t.category_id),
    account_id   = COALESCE(sqlc.narg(account_id)::BIGINT, t.account_id),
    updated_at   = now()
FROM transactions AS x
WHERE x.id = sqlc.arg(id) AND x.deleted_at IS NULL AND x.status = 'confirmed'
  AND t.deleted_at IS NULL
  AND (t.id = x.id OR (sqlc.arg(following)::BOOLEAN AND t.installment_group_id = x.installment_group_id AND t.installment_n > x.installment_n));

-- name: SoftDeleteConfirmedTransactions :execrows
UPDATE transactions AS t SET deleted_at = now(), updated_at = now()
FROM transactions AS x
WHERE x.id = sqlc.arg(id) AND x.deleted_at IS NULL AND x.status = 'confirmed'
  AND t.deleted_at IS NULL
  AND (t.id = x.id OR (sqlc.arg(following)::BOOLEAN AND t.installment_group_id = x.installment_group_id AND t.installment_n > x.installment_n));

-- name: FindSimilarTransactions :many
-- Candidatos a comprovante repetido: mesmo tipo e valor (total do parcelamento, se houver) no
-- mesmo dia. A descrição parecida é conferida no código.
SELECT t.id, t.description, t.occurred_at
FROM transactions t
WHERE t.deleted_at IS NULL AND t.kind = sqlc.arg(kind)
  AND t.occurred_at >= sqlc.arg(day_start) AND t.occurred_at < sqlc.arg(day_end)
  AND (t.installment_n IS NULL OR t.installment_n = 1)
  AND (t.amount_cents = sqlc.arg(amount_cents) OR (t.installment_group_id IS NOT NULL AND
       (SELECT SUM(g.amount_cents) FROM transactions g
        WHERE g.installment_group_id = t.installment_group_id AND g.deleted_at IS NULL) = sqlc.arg(amount_cents)))
ORDER BY t.id DESC
LIMIT 10;

-- name: CountPending :one
-- Lançamentos esperando confirmação (um parcelamento conta uma vez). Uma importação pendente
-- tem o próprio resumo e fica de fora.
SELECT COUNT(DISTINCT COALESCE(installment_group_id::TEXT, id::TEXT))::BIGINT
FROM transactions WHERE status = 'pending' AND deleted_at IS NULL AND import_id IS NULL;
