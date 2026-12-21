-- name: CreatePendingInput :exec
INSERT INTO pending_inputs (chat_id, message_id, action, target_id, payload, expires_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: GetPendingInput :one
SELECT * FROM pending_inputs WHERE chat_id = $1 AND message_id = $2;

-- name: DeletePendingInput :exec
DELETE FROM pending_inputs WHERE chat_id = $1 AND message_id = $2;

-- name: DeletePendingInputsByAction :exec
-- Uma pergunta nova substitui as abertas da mesma ação; aproveita para limpar as vencidas.
DELETE FROM pending_inputs
WHERE chat_id = $1 AND (action = $2 OR expires_at < $3);
