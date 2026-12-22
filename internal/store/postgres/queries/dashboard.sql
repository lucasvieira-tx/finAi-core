-- Painel local (ADR 0018). Só leitura; as contas são feitas no app.

-- name: DashboardRows :many
-- Receitas e despesas confirmadas e já ocorridas no intervalo, com a categoria raiz e a origem
-- (recorrência ou parcelamento) para o fixo × variável.
SELECT
    t.id, t.kind, t.amount_cents, t.description, t.occurred_at, t.account_id,
    t.recurrence_id,
    (t.installment_group_id IS NOT NULL AND COALESCE(t.installment_total, 1) > 1)::BOOLEAN AS installment,
    c.id AS category_id, c.name AS category_name,
    COALESCE(p.id, c.id, 0)::BIGINT AS root_id, COALESCE(p.name, c.name, 'Sem categoria')::TEXT AS root_name
FROM transactions t
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN categories p ON p.id = c.parent_id
WHERE t.deleted_at IS NULL AND t.status = 'confirmed' AND t.occurred_at <= now()
  AND t.occurred_at >= sqlc.arg(period_from) AND t.occurred_at < sqlc.arg(period_to)
  AND t.kind IN ('income', 'expense')
ORDER BY t.occurred_at, t.id;

-- name: AccountMonthlyFlows :many
-- Quanto cada conta ativa mudou em cada mês (no fuso tz), desde o começo: com o saldo inicial,
-- dá o saldo no fim de qualquer mês.
SELECT f.account_id, f.month, SUM(f.cents)::BIGINT AS cents
FROM (
    SELECT t.account_id,
           (date_trunc('month', t.occurred_at AT TIME ZONE sqlc.arg(tz)::TEXT))::DATE AS month,
           CASE WHEN t.kind = 'income' THEN t.amount_cents ELSE -t.amount_cents END AS cents
    FROM transactions t
    WHERE t.deleted_at IS NULL AND t.status = 'confirmed' AND t.occurred_at <= now()
    UNION ALL
    SELECT t.transfer_account_id,
           (date_trunc('month', t.occurred_at AT TIME ZONE sqlc.arg(tz)::TEXT))::DATE,
           t.amount_cents
    FROM transactions t
    WHERE t.deleted_at IS NULL AND t.status = 'confirmed' AND t.occurred_at <= now()
      AND t.kind = 'transfer' AND t.transfer_account_id IS NOT NULL
) f
JOIN accounts a ON a.id = f.account_id AND a.archived_at IS NULL
GROUP BY 1, 2
ORDER BY 2, 1;

-- name: FutureInstallments :many
-- Parcelas confirmadas que ainda vão cair (depois de agora e antes de until), por mês e conta.
SELECT (date_trunc('month', t.occurred_at AT TIME ZONE sqlc.arg(tz)::TEXT))::DATE AS month,
       t.account_id, SUM(t.amount_cents)::BIGINT AS cents, COUNT(*)::BIGINT AS count
FROM transactions t
WHERE t.deleted_at IS NULL AND t.status = 'confirmed' AND t.kind = 'expense'
  AND t.installment_group_id IS NOT NULL AND t.occurred_at > now() AND t.occurred_at < sqlc.arg(until)
GROUP BY 1, 2
ORDER BY 1, 2;
