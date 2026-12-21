-- Dados iniciais: conta padrão e categorias padrão (PRD RF-04). Personalizáveis depois pelo bot.

-- +goose Up
INSERT INTO accounts (name, type, is_default) VALUES ('Carteira', 'wallet', TRUE);

INSERT INTO categories (name, kind, icon) VALUES
    ('Alimentação', 'expense', '🍽️'),
    ('Transporte',  'expense', '🚗'),
    ('Moradia',     'expense', '🏠'),
    ('Saúde',       'expense', '💊'),
    ('Lazer',       'expense', '🎉'),
    ('Educação',    'expense', '📚'),
    ('Assinaturas', 'expense', '🔁'),
    ('Compras',     'expense', '🛍️'),
    ('Outros',      'expense', '📦'),
    ('Salário',     'income',  '💼'),
    ('Freelance',   'income',  '🧑‍💻'),
    ('Rendimentos', 'income',  '📈'),
    ('Outros',      'income',  '💰');

INSERT INTO categories (name, kind, parent_id)
SELECT sub.name, 'expense', parent.id
FROM (VALUES
    ('Alimentação', 'Mercado'),
    ('Alimentação', 'Restaurante'),
    ('Alimentação', 'Delivery'),
    ('Transporte',  'Combustível'),
    ('Transporte',  'App de transporte'),
    ('Transporte',  'Transporte público'),
    ('Moradia',     'Aluguel'),
    ('Moradia',     'Contas da casa')
) AS sub (parent_name, name)
JOIN categories parent ON parent.name = sub.parent_name AND parent.kind = 'expense' AND parent.parent_id IS NULL;

-- +goose Down
DELETE FROM categories WHERE parent_id IS NOT NULL;
DELETE FROM categories;
DELETE FROM accounts;
