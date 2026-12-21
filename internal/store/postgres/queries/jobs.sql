-- name: ClaimJobRun :execrows
-- Marca o período do job como rodado. 0 linhas = já tinha rodado.
INSERT INTO job_runs (job, period) VALUES (sqlc.arg(job), sqlc.arg(period))
ON CONFLICT DO NOTHING;

-- name: LastJobRuns :many
-- Última execução gravada de cada job (para o /status).
SELECT job, max(ran_at)::timestamptz AS ran_at
FROM job_runs
GROUP BY job
ORDER BY job;

-- name: DatabaseSize :one
-- Tamanho do banco em bytes (para o /status).
SELECT pg_database_size(current_database())::bigint AS bytes;
