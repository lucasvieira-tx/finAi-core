-- Perguntas abertas do bot (ADR 0009): o bot pede um texto com resposta forçada e guarda aqui o
-- que está esperando. Só uma mensagem que responde à pergunta (reply_to_message) é usada.

-- +goose Up
CREATE TABLE pending_inputs (
    chat_id    BIGINT      NOT NULL,
    message_id BIGINT      NOT NULL,
    action     TEXT        NOT NULL CHECK (btrim(action) <> ''),
    target_id  BIGINT      NOT NULL DEFAULT 0,
    payload    TEXT        NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (chat_id, message_id)
);
CREATE INDEX pending_inputs_action_idx ON pending_inputs (chat_id, action);

-- +goose Down
DROP TABLE pending_inputs;
