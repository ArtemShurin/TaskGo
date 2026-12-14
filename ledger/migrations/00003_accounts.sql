-- +goose Up
CREATE TABLE users (
    id BIGSERIAL PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL
);

-- Owner 0 is reserved for pre-authentication records and the offline demo.
ALTER TABLE budgets ADD COLUMN user_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE expenses ADD COLUMN user_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE budgets DROP CONSTRAINT budgets_category_key;
ALTER TABLE budgets ADD CONSTRAINT budgets_owner_category UNIQUE (user_id, category);
CREATE INDEX expenses_owner_date ON expenses(user_id, date);
CREATE INDEX expenses_owner_category_date ON expenses(user_id, category, date);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
 IF EXISTS (SELECT 1 FROM users) OR EXISTS (SELECT 1 FROM budgets WHERE user_id <> 0)
 OR EXISTS (SELECT 1 FROM expenses WHERE user_id <> 0) THEN
   RAISE EXCEPTION 'Cannot remove ownership while accounts or private data exist';
 END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE expenses DROP COLUMN user_id;
ALTER TABLE budgets DROP COLUMN user_id;
ALTER TABLE budgets ADD CONSTRAINT budgets_category_key UNIQUE (category);
DROP TABLE users;
