-- +goose Up
-- +goose StatementBegin
CREATE TABLE account_blocked_channels (
    account_id  TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    channel     TEXT NOT NULL,
    created_at  INTEGER NOT NULL,
    PRIMARY KEY (account_id, channel)
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS account_blocked_channels;
-- +goose StatementEnd
