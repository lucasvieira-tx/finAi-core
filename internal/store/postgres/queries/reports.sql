-- Consultas da Fase 6 (ADR 0013). Todas contam só lançamentos confirmados, não excluídos e já
-- ocorridos, no intervalo [period_from, period_to). Filtros opcionais (NULL = todos):
-- kind; category_id (a categoria e as subcategorias dela); account_id (origem ou destino);
-- text (já em minúsculas, sem acento e com %, _ e \ escapados, procurado na descrição).

-- name: SumFiltered :one
SELECT COUNT(*)::BIGINT AS count, COALESCE(SUM(t.amount_cents), 0)::BIGINT AS cents
FROM transactions t
LEFT JOIN categories c ON c.id = t.category_id
WHERE t.deleted_at IS NULL AND t.status = 'confirmed' AND t.occurred_at <= now()
  AND t.occurred_at >= sqlc.arg(period_from) AND t.occurred_at < sqlc.arg(period_to)
  AND (sqlc.narg(kind)::TEXT IS NULL OR t.kind = sqlc.narg(kind)::TEXT)
  AND (sqlc.narg(category_id)::BIGINT IS NULL OR t.category_id = sqlc.narg(category_id)::BIGINT OR c.parent_id = sqlc.narg(category_id)::BIGINT)
  AND (sqlc.narg(account_id)::BIGINT IS NULL OR t.account_id = sqlc.narg(account_id)::BIGINT OR t.transfer_account_id = sqlc.narg(account_id)::BIGINT)
  AND (sqlc.narg(text)::TEXT IS NULL OR translate(lower(t.description), 'áàâãäéèêëíìîïóòôõöúùûüçñ', 'aaaaaeeeeiiiiooooouuuucn') LIKE '%' || sqlc.narg(text)::TEXT || '%' ESCAPE '\');

-- name: SumFilteredByCategory :many
-- Por categoria (a folha), com a raiz para agrupar no código. Sem categoria: id NULL.
SELECT t.category_id, c.name AS category_name, c.parent_id, p.name AS parent_name,
       COUNT(*)::BIGINT AS count, COALESCE(SUM(t.amount_cents), 0)::BIGINT AS cents
FROM transactions t
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN categories p ON p.id = c.parent_id
WHERE t.deleted_at IS NULL AND t.status = 'confirmed' AND t.occurred_at <= now()
  AND t.occurred_at >= sqlc.arg(period_from) AND t.occurred_at < sqlc.arg(period_to)
  AND (sqlc.narg(kind)::TEXT IS NULL OR t.kind = sqlc.narg(kind)::TEXT)
  AND (sqlc.narg(category_id)::BIGINT IS NULL OR t.category_id = sqlc.narg(category_id)::BIGINT OR c.parent_id = sqlc.narg(category_id)::BIGINT)
  AND (sqlc.narg(account_id)::BIGINT IS NULL OR t.account_id = sqlc.narg(account_id)::BIGINT OR t.transfer_account_id = sqlc.narg(account_id)::BIGINT)
  AND (sqlc.narg(text)::TEXT IS NULL OR translate(lower(t.description), 'áàâãäéèêëíìîïóòôõöúùûüçñ', 'aaaaaeeeeiiiiooooouuuucn') LIKE '%' || sqlc.narg(text)::TEXT || '%' ESCAPE '\')
GROUP BY t.category_id, c.name, c.parent_id, p.name
ORDER BY cents DESC;

-- name: ListFilteredViews :many
SELECT
    t.id, t.kind, t.amount_cents, t.description, t.occurred_at,
    t.installment_n, t.installment_total,
    EXISTS (SELECT 1 FROM attachments an
            WHERE an.deleted_at IS NULL AND (an.transaction_id = t.id OR an.transaction_id IN
                (SELECT g.id FROM transactions g WHERE g.installment_group_id = t.installment_group_id))) AS has_attachment,
    a.name AS account_name,
    ta.name AS transfer_account_name,
    c.name AS category_name,
    p.name AS parent_category_name
FROM transactions t
JOIN accounts a ON a.id = t.account_id
LEFT JOIN accounts ta ON ta.id = t.transfer_account_id
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN categories p ON p.id = c.parent_id
WHERE t.deleted_at IS NULL AND t.status = 'confirmed' AND t.occurred_at <= now()
  AND t.occurred_at >= sqlc.arg(period_from) AND t.occurred_at < sqlc.arg(period_to)
  AND (sqlc.narg(kind)::TEXT IS NULL OR t.kind = sqlc.narg(kind)::TEXT)
  AND (sqlc.narg(category_id)::BIGINT IS NULL OR t.category_id = sqlc.narg(category_id)::BIGINT OR c.parent_id = sqlc.narg(category_id)::BIGINT)
  AND (sqlc.narg(account_id)::BIGINT IS NULL OR t.account_id = sqlc.narg(account_id)::BIGINT OR t.transfer_account_id = sqlc.narg(account_id)::BIGINT)
  AND (sqlc.narg(text)::TEXT IS NULL OR translate(lower(t.description), 'áàâãäéèêëíìîïóòôõöúùûüçñ', 'aaaaaeeeeiiiiooooouuuucn') LIKE '%' || sqlc.narg(text)::TEXT || '%' ESCAPE '\')
ORDER BY t.occurred_at DESC, t.id DESC
LIMIT sqlc.arg(lim) OFFSET sqlc.arg(off);

-- name: SumByMonth :many
-- Receitas e despesas por mês (no fuso tz) no intervalo, para o gráfico de evolução.
SELECT (date_trunc('month', t.occurred_at AT TIME ZONE sqlc.arg(tz)::TEXT))::DATE AS month,
       t.kind, COALESCE(SUM(t.amount_cents), 0)::BIGINT AS cents
FROM transactions t
WHERE t.deleted_at IS NULL AND t.status = 'confirmed' AND t.occurred_at <= now()
  AND t.occurred_at >= sqlc.arg(period_from) AND t.occurred_at < sqlc.arg(period_to)
  AND t.kind IN ('income', 'expense')
GROUP BY 1, 2
ORDER BY 1, 2;

-- name: ListLargestExpenses :many
-- Os maiores gastos do período (uma parcela conta pelo valor dela).
SELECT t.id, t.amount_cents, t.description, t.occurred_at, c.name AS category_name, p.name AS parent_category_name
FROM transactions t
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN categories p ON p.id = c.parent_id
WHERE t.deleted_at IS NULL AND t.status = 'confirmed' AND t.occurred_at <= now()
  AND t.occurred_at >= sqlc.arg(period_from) AND t.occurred_at < sqlc.arg(period_to)
  AND t.kind = 'expense'
ORDER BY t.amount_cents DESC, t.occurred_at DESC
LIMIT sqlc.arg(lim);

-- name: ListExportRows :many
-- Lançamentos do filtro para o /exportar, do mais antigo ao mais novo (com a origem).
SELECT
    t.id, t.kind, t.amount_cents, t.description, t.occurred_at, t.source,
    t.installment_n, t.installment_total,
    EXISTS (SELECT 1 FROM attachments an
            WHERE an.deleted_at IS NULL AND (an.transaction_id = t.id OR an.transaction_id IN
                (SELECT g.id FROM transactions g WHERE g.installment_group_id = t.installment_group_id))) AS has_attachment,
    a.name AS account_name,
    ta.name AS transfer_account_name,
    c.name AS category_name,
    p.name AS parent_category_name
FROM transactions t
JOIN accounts a ON a.id = t.account_id
LEFT JOIN accounts ta ON ta.id = t.transfer_account_id
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN categories p ON p.id = c.parent_id
WHERE t.deleted_at IS NULL AND t.status = 'confirmed' AND t.occurred_at <= now()
  AND t.occurred_at >= sqlc.arg(period_from) AND t.occurred_at < sqlc.arg(period_to)
  AND (sqlc.narg(kind)::TEXT IS NULL OR t.kind = sqlc.narg(kind)::TEXT)
  AND (sqlc.narg(category_id)::BIGINT IS NULL OR t.category_id = sqlc.narg(category_id)::BIGINT OR c.parent_id = sqlc.narg(category_id)::BIGINT)
  AND (sqlc.narg(account_id)::BIGINT IS NULL OR t.account_id = sqlc.narg(account_id)::BIGINT OR t.transfer_account_id = sqlc.narg(account_id)::BIGINT)
  AND (sqlc.narg(text)::TEXT IS NULL OR translate(lower(t.description), 'áàâãäéèêëíìîïóòôõöúùûüçñ', 'aaaaaeeeeiiiiooooouuuucn') LIKE '%' || sqlc.narg(text)::TEXT || '%' ESCAPE '\')
ORDER BY t.occurred_at, t.id
LIMIT sqlc.arg(lim);
