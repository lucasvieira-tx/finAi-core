-- Importação de extratos em PDF (ADR 0017 §9): cada arquivo vira uma importação; os lançamentos
-- dela nascem pendentes (source = 'import'), ligados por import_id, com uma marca por linha
-- (import_line_hash) que impede importar a mesma linha duas vezes na mesma conta.

-- +goose Up
CREATE TABLE imports (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id    BIGINT      NOT NULL REFERENCES accounts (id),
    file_sha256   TEXT        NOT NULL,
    period_from   DATE        NOT NULL,
    period_to     DATE        NOT NULL,
    status        TEXT        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'confirmed', 'cancelled')),
    lines_total   INTEGER     NOT NULL DEFAULT 0,
    lines_skipped INTEGER     NOT NULL DEFAULT 0,
    lines_failed  INTEGER     NOT NULL DEFAULT 0,
    -- saldo final impresso no extrato (ADR 0017 §7), para conferir o /saldo depois de importar
    closing_balance_cents BIGINT,
    closing_balance_on    DATE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    confirmed_at  TIMESTAMPTZ,
    deleted_at    TIMESTAMPTZ,
    CONSTRAINT imports_period CHECK (period_to >= period_from)
);
-- o mesmo arquivo não entra duas vezes (cancelada ou desfeita libera)
CREATE UNIQUE INDEX imports_file_uq ON imports (file_sha256) WHERE status <> 'cancelled' AND deleted_at IS NULL;

ALTER TABLE transactions ADD COLUMN import_id BIGINT REFERENCES imports (id);
ALTER TABLE transactions ADD COLUMN import_line_hash TEXT;
-- transferência entre suas contas que reaproveita um lançamento que já estava no bot: ele é
-- excluído ao confirmar a importação e volta se ela for desfeita
ALTER TABLE transactions ADD COLUMN import_merge_id BIGINT REFERENCES transactions (id);
CREATE INDEX transactions_import_idx ON transactions (import_id) WHERE import_id IS NOT NULL;
CREATE UNIQUE INDEX transactions_import_line_uq ON transactions (account_id, import_line_hash)
    WHERE import_line_hash IS NOT NULL AND deleted_at IS NULL;

ALTER TABLE transactions DROP CONSTRAINT transactions_source_check;
ALTER TABLE transactions ADD CONSTRAINT transactions_source_check
    CHECK (source IN ('command', 'text', 'audio', 'photo', 'recurring', 'import'));

-- +goose Down
ALTER TABLE transactions DROP CONSTRAINT transactions_source_check;
ALTER TABLE transactions ADD CONSTRAINT transactions_source_check
    CHECK (source IN ('command', 'text', 'audio', 'photo', 'recurring'));
DROP INDEX transactions_import_line_uq;
DROP INDEX transactions_import_idx;
ALTER TABLE transactions DROP COLUMN import_merge_id;
ALTER TABLE transactions DROP COLUMN import_line_hash;
ALTER TABLE transactions DROP COLUMN import_id;
DROP TABLE imports;
