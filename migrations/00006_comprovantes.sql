-- Comprovantes guardados no banco (ADR 0012): os bytes ficam em `data`, para o backup do banco
-- levar tudo junto; o telegram_file_id reenvia a imagem sem upload. Lançamento excluído há mais
-- de 30 dias tem os bytes apagados (data NULL, deleted_at preenchido).

-- +goose Up
CREATE TABLE attachments (
    id                      BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    transaction_id          BIGINT      NOT NULL REFERENCES transactions (id),
    kind                    TEXT        NOT NULL DEFAULT 'receipt' CHECK (kind IN ('receipt')),
    mime                    TEXT        NOT NULL CHECK (mime IN ('image/jpeg', 'image/png', 'image/webp')),
    size_bytes              INTEGER     NOT NULL CHECK (size_bytes > 0),
    sha256                  TEXT        NOT NULL CHECK (length(sha256) = 64),
    telegram_file_id        TEXT        NOT NULL DEFAULT '',
    telegram_file_unique_id TEXT        NOT NULL DEFAULT '',
    data                    BYTEA,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at              TIMESTAMPTZ,
    CONSTRAINT attachments_data_shape CHECK ((deleted_at IS NULL) = (data IS NOT NULL))
);
CREATE INDEX attachments_transaction_idx ON attachments (transaction_id) WHERE deleted_at IS NULL;
CREATE INDEX attachments_sha256_idx ON attachments (sha256) WHERE deleted_at IS NULL;

-- +goose Down
DROP TABLE attachments;
