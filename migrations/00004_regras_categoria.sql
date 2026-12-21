-- Regras de categoria aprendidas: quando o usuário troca a categoria de um lançamento, a
-- descrição normalizada passa a apontar para a categoria escolhida (ADR 0008 §3).

-- +goose Up
CREATE TABLE category_rules (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    kind        TEXT        NOT NULL CHECK (kind IN ('income', 'expense')),
    pattern     TEXT        NOT NULL CHECK (btrim(pattern) <> ''),
    category_id BIGINT      NOT NULL REFERENCES categories (id),
    hits        INTEGER     NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX category_rules_kind_pattern_uq ON category_rules (kind, pattern);

-- +goose Down
DROP TABLE category_rules;
