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

-- name: ImportCategoryGroups :many
-- Revisão por categoria: a categoria exata de cada lançamento (com a raiz), quantidade e soma.
SELECT t.kind,
       t.category_id,
       COALESCE(c.name, '')::TEXT AS category_name,
       COALESCE(p.name, '')::TEXT AS parent_name,
       COUNT(*)::BIGINT AS tx_count,
       SUM(t.amount_cents)::BIGINT AS total_cents
FROM transactions t
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN categories p ON p.id = c.parent_id
WHERE t.import_id = $1 AND t.deleted_at IS NULL
GROUP BY t.kind, t.category_id, c.name, p.name
ORDER BY t.kind, SUM(t.amount_cents) DESC, t.category_id;

-- name: ListImportGroupTransactions :many
-- Lançamentos de uma categoria da importação, em ordem de data (paginado).
SELECT t.id, t.kind, t.amount_cents, t.description, t.occurred_at, t.category_id
FROM transactions t
WHERE t.import_id = sqlc.arg(import_id) AND t.kind = sqlc.arg(kind)
  AND t.category_id IS NOT DISTINCT FROM sqlc.narg(category_id)::BIGINT
  AND t.deleted_at IS NULL
ORDER BY t.occurred_at, t.id
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: GetImportTransaction :one
SELECT t.id, t.kind, t.description, t.category_id, t.status
FROM transactions t
WHERE t.id = sqlc.arg(id) AND t.import_id = sqlc.arg(import_id) AND t.deleted_at IS NULL;

-- name: MoveImportCategory :many
-- Move todos os lançamentos pendentes de uma categoria da importação para outra.
UPDATE transactions
SET category_id = sqlc.arg(to_category_id)
WHERE import_id = sqlc.arg(import_id) AND kind = sqlc.arg(kind)
  AND category_id IS NOT DISTINCT FROM sqlc.narg(from_category_id)::BIGINT
  AND status = 'pending' AND deleted_at IS NULL
RETURNING description;

-- name: UnskipImportLine :execrows
-- Uma linha repetida voltou para a importação pendente: ajusta a contagem e o período.
UPDATE imports
SET lines_skipped = GREATEST(lines_skipped - 1, 0),
    period_from = LEAST(period_from, sqlc.arg(day)::DATE),
    period_to = GREATEST(period_to, sqlc.arg(day)::DATE)
WHERE id = sqlc.arg(id) AND status = 'pending' AND deleted_at IS NULL;
