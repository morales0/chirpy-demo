-- +goose Up
SET LOCAL lock_timeout = '2s';
-- pgls-ignore addingFieldWithDefault
ALTER TABLE users ADD hashed_password TEXT NOT NULL DEFAULT 'unset';

-- +goose Down
-- pgls-ignore banDropColumn
-- pgls-ignore multipleAlterTable
-- pgls-ignore runningStatementWhileHoldingAccessExclusive
ALTER TABLE users DROP hashed_password;
