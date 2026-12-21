-- name: CreateAttachment :one
INSERT INTO attachments (transaction_id, kind, mime, size_bytes, sha256, telegram_file_id, telegram_file_unique_id, data)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id;

-- name: GetTransactionAttachment :one
-- O comprovante de um lançamento não excluído (o mais recente, se houver mais de um). Para
-- parcelas, vale o anexo de qualquer parcela do mesmo parcelamento.
SELECT a.id, a.transaction_id, a.mime, a.size_bytes, a.telegram_file_id, a.data
FROM attachments a
JOIN transactions t ON t.id = a.transaction_id
JOIN transactions x ON x.id = sqlc.arg(transaction_id)
WHERE a.deleted_at IS NULL AND t.deleted_at IS NULL AND x.deleted_at IS NULL
  AND (t.id = x.id OR t.installment_group_id = x.installment_group_id)
ORDER BY a.id DESC
LIMIT 1;

-- name: FindAttachmentBySHA256 :one
-- Lançamento (não excluído) que já tem esta mesma imagem: aviso de comprovante repetido.
SELECT a.transaction_id
FROM attachments a
JOIN transactions t ON t.id = a.transaction_id
WHERE a.sha256 = $1 AND a.deleted_at IS NULL AND t.deleted_at IS NULL
ORDER BY a.id DESC
LIMIT 1;

-- name: SetAttachmentFileID :exec
-- Depois de reenviar pelos bytes (file_id antigo inválido), guarda o file_id novo.
UPDATE attachments SET telegram_file_id = $2 WHERE id = $1;

-- name: PurgeDeletedAttachments :execrows
-- Apaga os bytes dos comprovantes de lançamentos excluídos antes de older_than.
UPDATE attachments AS a SET data = NULL, deleted_at = now()
FROM transactions AS t
WHERE t.id = a.transaction_id AND a.deleted_at IS NULL
  AND t.deleted_at IS NOT NULL AND t.deleted_at < sqlc.arg(older_than)::TIMESTAMPTZ;
