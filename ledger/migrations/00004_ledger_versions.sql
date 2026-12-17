-- +goose Up
CREATE TABLE ledger_versions (
    user_id bigint PRIMARY KEY,
    report_version bigint NOT NULL,
    budget_version bigint NOT NULL
);

-- +goose Down
DROP TABLE ledger_versions;
