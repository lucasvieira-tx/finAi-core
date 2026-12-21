-- name: GetCategory :one
SELECT * FROM categories WHERE id = $1;

-- name: ListActiveCategories :many
-- Raízes primeiro, depois subcategorias, em ordem alfabética.
SELECT * FROM categories
WHERE archived_at IS NULL AND kind = $1
ORDER BY parent_id NULLS FIRST, name;
