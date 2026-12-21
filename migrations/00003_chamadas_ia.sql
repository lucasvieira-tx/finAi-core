-- Registro de cada chamada à IA (ADR 0008): custo, tokens e latência. Nunca o conteúdo.
-- Custo em micro-dólares (1 USD = 1.000.000), inteiro, pela mesma razão dos centavos.

-- +goose Up
CREATE TABLE ai_calls (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    purpose        TEXT        NOT NULL CHECK (btrim(purpose) <> ''),
    model          TEXT        NOT NULL,
    input_tokens   INTEGER     NOT NULL DEFAULT 0 CHECK (input_tokens >= 0),
    output_tokens  INTEGER     NOT NULL DEFAULT 0 CHECK (output_tokens >= 0),
    cost_micro_usd BIGINT      NOT NULL DEFAULT 0 CHECK (cost_micro_usd >= 0),
    latency_ms     INTEGER     NOT NULL DEFAULT 0 CHECK (latency_ms >= 0),
    success        BOOLEAN     NOT NULL,
    error_kind     TEXT,       -- ex.: timeout, unavailable, refused, truncated, invalid_output
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ai_calls_created_at_idx ON ai_calls (created_at);

-- +goose Down
DROP TABLE ai_calls;
