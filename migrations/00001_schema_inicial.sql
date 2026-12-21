-- Schema inicial: contas, categorias, transações e idempotência de updates do Telegram.
-- Valores monetários sempre em centavos (BIGINT). Ver docs/PRD.md §8.

-- +goose Up
CREATE TABLE accounts (
    id                    BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name                  TEXT        NOT NULL CHECK (btrim(name) <> ''),
    type                  TEXT        NOT NULL CHECK (type IN ('checking', 'wallet', 'savings', 'credit_card')),
    initial_balance_cents BIGINT      NOT NULL DEFAULT 0,
    closing_day           SMALLINT    CHECK (closing_day BETWEEN 1 AND 31),
    due_day               SMALLINT    CHECK (due_day BETWEEN 1 AND 31),
    is_default            BOOLEAN     NOT NULL DEFAULT FALSE,
    archived_at           TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- dia de fechamento/vencimento só faz sentido em cartão de crédito
    CONSTRAINT accounts_card_days CHECK (type = 'credit_card' OR (closing_day IS NULL AND due_day IS NULL))
);
CREATE UNIQUE INDEX accounts_name_active_uq ON accounts (lower(name)) WHERE archived_at IS NULL;
-- no máximo uma conta padrão
CREATE UNIQUE INDEX accounts_single_default_uq ON accounts (is_default) WHERE is_default;

CREATE TABLE categories (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        TEXT        NOT NULL CHECK (btrim(name) <> ''),
    kind        TEXT        NOT NULL CHECK (kind IN ('income', 'expense')),
    parent_id   BIGINT      REFERENCES categories (id),
    icon        TEXT,
    archived_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT categories_not_own_parent CHECK (parent_id IS DISTINCT FROM id)
);
-- nome único entre irmãs ativas do mesmo tipo (raízes usam parent 0)
CREATE UNIQUE INDEX categories_name_active_uq
    ON categories (kind, COALESCE(parent_id, 0), lower(name)) WHERE archived_at IS NULL;
CREATE INDEX categories_parent_idx ON categories (parent_id);

CREATE TABLE transactions (
    id                   BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    kind                 TEXT        NOT NULL CHECK (kind IN ('income', 'expense', 'transfer')),
    amount_cents         BIGINT      NOT NULL CHECK (amount_cents > 0),
    description          TEXT        NOT NULL DEFAULT '',
    occurred_at          TIMESTAMPTZ NOT NULL,
    account_id           BIGINT      NOT NULL REFERENCES accounts (id),
    category_id          BIGINT      REFERENCES categories (id),
    transfer_account_id  BIGINT      REFERENCES accounts (id),
    status               TEXT        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'confirmed')),
    source               TEXT        NOT NULL CHECK (source IN ('command', 'text', 'audio', 'photo', 'recurring')),
    installment_group_id UUID,
    installment_n        SMALLINT,
    installment_total    SMALLINT,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at           TIMESTAMPTZ,
    -- transferência: tem conta destino diferente da origem e não tem categoria
    CONSTRAINT transactions_transfer_shape CHECK (
        (kind = 'transfer' AND transfer_account_id IS NOT NULL AND transfer_account_id <> account_id AND category_id IS NULL)
        OR (kind <> 'transfer' AND transfer_account_id IS NULL)
    ),
    -- parcelas: os três campos andam juntos e n está em 1..total
    CONSTRAINT transactions_installment_shape CHECK (
        (installment_group_id IS NULL AND installment_n IS NULL AND installment_total IS NULL)
        OR (installment_group_id IS NOT NULL AND installment_total >= 2 AND installment_n BETWEEN 1 AND installment_total)
    )
);
CREATE INDEX transactions_occurred_at_idx ON transactions (occurred_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX transactions_account_idx ON transactions (account_id, occurred_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX transactions_category_idx ON transactions (category_id, occurred_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX transactions_installment_idx ON transactions (installment_group_id) WHERE installment_group_id IS NOT NULL;

-- Idempotência: cada update_id do Telegram é processado uma única vez (RNF-09).
CREATE TABLE processed_updates (
    update_id    BIGINT PRIMARY KEY,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE processed_updates;
DROP TABLE transactions;
DROP TABLE categories;
DROP TABLE accounts;
