-- +goose Up
-- Games an account mines on top of its list, after the list's games in rank
-- order. An account mines its list minus its skips plus its extras.
-- +goose StatementBegin
CREATE TABLE account_extras (
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    game_id    TEXT NOT NULL REFERENCES games(id),
    rank       INTEGER NOT NULL,
    PRIMARY KEY (account_id, game_id)
);
-- +goose StatementEnd

CREATE INDEX idx_account_extras_rank ON account_extras(account_id, rank);

-- +goose Down
DROP INDEX idx_account_extras_rank;
DROP TABLE account_extras;
