-- Recorrências (ADR 0015 §3): o modelo do lançamento e a regra de repetição em colunas. No dia,
-- o agendador cria um lançamento pendente (source = 'recurring') ligado por recurrence_id e
-- avança next_on na mesma transação.

-- +goose Up
CREATE TABLE recurrences (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    kind         TEXT        NOT NULL CHECK (kind IN ('expense', 'income')),
    amount_cents BIGINT      NOT NULL CHECK (amount_cents > 0),
    description  TEXT        NOT NULL CHECK (description <> ''),
    category_id  BIGINT      NOT NULL REFERENCES categories (id),
    account_id   BIGINT      NOT NULL REFERENCES accounts (id),
    frequency    TEXT        NOT NULL CHECK (frequency IN ('monthly', 'weekly', 'yearly')),
    day          SMALLINT    NOT NULL,
    month        SMALLINT,
    next_on      DATE        NOT NULL,
    paused_at    TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at   TIMESTAMPTZ,
    CONSTRAINT recurrences_rule CHECK (
        (frequency = 'monthly' AND day BETWEEN 1 AND 31 AND month IS NULL) OR
        (frequency = 'weekly'  AND day BETWEEN 1 AND 7  AND month IS NULL) OR
        (frequency = 'yearly'  AND day BETWEEN 1 AND 31 AND month BETWEEN 1 AND 12)
    )
);
CREATE INDEX recurrences_due_idx ON recurrences (next_on) WHERE deleted_at IS NULL AND paused_at IS NULL;

ALTER TABLE transactions ADD COLUMN recurrence_id BIGINT REFERENCES recurrences (id);
CREATE INDEX transactions_recurrence_idx ON transactions (recurrence_id) WHERE recurrence_id IS NOT NULL;

-- +goose Down
DROP INDEX transactions_recurrence_idx;
ALTER TABLE transactions DROP COLUMN recurrence_id;
DROP TABLE recurrences;
