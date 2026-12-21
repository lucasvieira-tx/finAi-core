-- Orçamentos (ADR 0015 §2): um limite mensal por categoria de despesa, válido todo mês até ser
-- trocado ou removido. budget_alerts garante um alerta por nível (80/100) por mês.

-- +goose Up
CREATE TABLE budgets (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    category_id BIGINT      NOT NULL UNIQUE REFERENCES categories (id),
    limit_cents BIGINT      NOT NULL CHECK (limit_cents > 0),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE budget_alerts (
    budget_id BIGINT      NOT NULL REFERENCES budgets (id) ON DELETE CASCADE,
    month     DATE        NOT NULL CHECK (extract(day FROM month) = 1),
    level     SMALLINT    NOT NULL CHECK (level IN (80, 100)),
    sent_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (budget_id, month, level)
);

-- +goose Down
DROP TABLE budget_alerts;
DROP TABLE budgets;
