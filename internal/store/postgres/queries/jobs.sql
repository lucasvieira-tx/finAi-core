-- name: ClaimJobRun :execrows
-- Marca o período do job como rodado. 0 linhas = já tinha rodado.
INSERT INTO job_runs (job, period) VALUES (sqlc.arg(job), sqlc.arg(period))
ON CONFLICT DO NOTHING;
