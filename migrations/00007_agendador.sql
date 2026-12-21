-- Agendador (ADR 0015 §1): cada job periódico grava a chave do período antes de rodar. Só roda
-- quem conseguiu gravar, então um reinício não repete um resumo.

-- +goose Up
CREATE TABLE job_runs (
    job    TEXT        NOT NULL CHECK (job <> ''),
    period TEXT        NOT NULL CHECK (period <> ''),
    ran_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (job, period)
);

-- +goose Down
DROP TABLE job_runs;
