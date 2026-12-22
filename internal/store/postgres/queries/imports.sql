-- Importação de extratos (ADR 0017).

-- name: CreateImport :one
INSERT INTO imports (account_id, file_sha256, period_from, period_to, lines_total, lines_skipped, lines_failed)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: CreateImportedTransaction :one
INSERT INTO transactions (
    kind, amount_cents, description, occurred_at, account_id, category_id, status, source,
    import_id, import_line_hash
) VALUES (
    sqlc.arg(kind), sqlc.arg(amount_cents), sqlc.arg(description), sqlc.arg(occurred_at),
    sqlc.arg(account_id), sqlc.arg(category_id), 'pending', 'import', sqlc.arg(import_id),
    sqlc.arg(import_line_hash)
)
RETURNING id;

-- name: GetImport :one
SELECT i.*, a.name AS account_name
FROM imports i JOIN accounts a ON a.id = i.account_id
WHERE i.id = $1 AND i.deleted_at IS NULL;

-- name: FindImportBySHA256 :one
-- Uma importação ativa (pendente ou confirmada) do mesmo arquivo.
SELECT id, status, created_at FROM imports
WHERE file_sha256 = $1 AND status <> 'cancelled' AND deleted_at IS NULL
LIMIT 1;

-- name: ListImports :many
SELECT i.id, i.status, i.period_from, i.period_to, i.created_at, i.confirmed_at, a.name AS account_name,
       (SELECT COUNT(*) FROM transactions t WHERE t.import_id = i.id AND t.deleted_at IS NULL)::BIGINT AS tx_count
FROM imports i JOIN accounts a ON a.id = i.account_id
WHERE i.deleted_at IS NULL AND i.status <> 'cancelled'
ORDER BY i.created_at DESC, i.id DESC
LIMIT $1;

-- name: ExistingImportLineHashes :many
-- Marcas de linha que já estão no bot nesta conta (de uma importação anterior não desfeita).
SELECT import_line_hash::TEXT FROM transactions
WHERE account_id = sqlc.arg(account_id) AND deleted_at IS NULL
  AND import_line_hash = ANY (sqlc.arg(hashes)::TEXT[]);

-- name: ImportCategoryTotals :many
-- Resumo da importação: quantidade e soma por tipo e categoria raiz.
SELECT t.kind,
       COALESCE(p.name, c.name, '')::TEXT AS category_name,
       COUNT(*)::BIGINT AS tx_count,
       SUM(t.amount_cents)::BIGINT AS total_cents
FROM transactions t
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN categories p ON p.id = c.parent_id
WHERE t.import_id = $1 AND t.deleted_at IS NULL
GROUP BY t.kind, COALESCE(p.name, c.name, '')
ORDER BY t.kind, SUM(t.amount_cents) DESC;

-- name: ImportedTransactionDates :one
SELECT MIN(occurred_at)::TIMESTAMPTZ AS first_at, MAX(occurred_at)::TIMESTAMPTZ AS last_at
FROM transactions WHERE import_id = $1 AND deleted_at IS NULL;

-- name: ConfirmImportTransactions :execrows
UPDATE transactions SET status = 'confirmed', updated_at = now()
WHERE import_id = $1 AND status = 'pending' AND deleted_at IS NULL;

-- name: MarkImportConfirmed :execrows
UPDATE imports SET status = 'confirmed', confirmed_at = now()
WHERE id = $1 AND status = 'pending' AND deleted_at IS NULL;

-- name: CancelImportTransactions :execrows
UPDATE transactions SET deleted_at = now(), updated_at = now()
WHERE import_id = $1 AND status = 'pending' AND deleted_at IS NULL;

-- name: MarkImportCancelled :execrows
UPDATE imports SET status = 'cancelled'
WHERE id = $1 AND status = 'pending' AND deleted_at IS NULL;

-- name: DeleteImportTransactions :execrows
-- Desfazer importação: o lote inteiro, inclusive o que foi editado depois.
UPDATE transactions SET deleted_at = now(), updated_at = now()
WHERE import_id = $1 AND deleted_at IS NULL;

-- name: MarkImportDeleted :execrows
UPDATE imports SET deleted_at = now()
WHERE id = $1 AND status = 'confirmed' AND deleted_at IS NULL;
