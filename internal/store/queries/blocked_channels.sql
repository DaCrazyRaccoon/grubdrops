-- name: ListBlockedChannels :many
SELECT channel FROM account_blocked_channels
WHERE account_id = ?
ORDER BY channel ASC;

-- name: AddBlockedChannel :exec
INSERT OR IGNORE INTO account_blocked_channels (account_id, channel, created_at)
VALUES (sqlc.arg(account_id), lower(sqlc.arg(channel)), sqlc.arg(created_at));

-- name: RemoveBlockedChannel :exec
DELETE FROM account_blocked_channels
WHERE account_id = sqlc.arg(account_id) AND channel = lower(sqlc.arg(channel));
