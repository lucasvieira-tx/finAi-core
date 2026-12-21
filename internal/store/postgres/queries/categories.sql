-- name: GetCategory :one
SELECT * FROM categories WHERE id = $1;

-- name: ListActiveCategories :many
-- Raízes primeiro, depois subcategorias, em ordem alfabética.
SELECT * FROM categories
WHERE archived_at IS NULL AND kind = $1
ORDER BY parent_id NULLS FIRST, name;

-- name: CreateCategory :one
INSERT INTO categories (name, kind, parent_id) VALUES ($1, $2, $3)
RETURNING *;

-- name: RenameCategory :execrows
UPDATE categories SET name = $2, updated_at = now()
WHERE id = $1 AND archived_at IS NULL;

-- name: ArchiveCategory :execrows
-- Arquiva a categoria e as subcategorias dela. Os lançamentos continuam apontando para elas.
UPDATE categories SET archived_at = now(), updated_at = now()
WHERE (id = $1 OR parent_id = $1) AND archived_at IS NULL;
