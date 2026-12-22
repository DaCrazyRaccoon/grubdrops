-- name: ListGameLists :many
SELECT id, name, created_at FROM game_lists ORDER BY created_at, id;

-- name: GetGameList :one
SELECT id, name, created_at FROM game_lists WHERE id = ?;

-- name: CreateGameList :exec
INSERT INTO game_lists (id, name, created_at) VALUES (?, ?, ?);

-- name: RenameGameList :execrows
UPDATE game_lists SET name = ? WHERE id = ?;

-- name: DeleteGameList :execrows
DELETE FROM game_lists WHERE id = ?;

-- name: ListGameListGames :many
SELECT g.id, g.name, g.slug, g.twitch_game_id, g.twitch_name, g.kick_image_url
FROM game_list_games lg
JOIN games g ON g.id = lg.game_id
WHERE lg.list_id = ?
ORDER BY lg.rank;

-- name: ListAllGameListGames :many
SELECT lg.list_id, g.id, g.name, g.slug, g.twitch_game_id, g.twitch_name, g.kick_image_url
FROM game_list_games lg
JOIN games g ON g.id = lg.game_id
ORDER BY lg.list_id, lg.rank;

-- name: AddGameListGame :exec
INSERT INTO game_list_games (list_id, game_id, rank) VALUES (?, ?, ?);

-- name: ClearGameListGames :exec
DELETE FROM game_list_games WHERE list_id = ?;

-- name: ListGameListAccounts :many
SELECT id FROM accounts WHERE list_id = ? ORDER BY sort_order, created_at;

-- name: SetAccountList :exec
UPDATE accounts SET list_id = ?, updated_at = ? WHERE id = ?;

-- name: ListAccountSkips :many
SELECT game_id FROM account_skips WHERE account_id = ?;

-- name: ListAllAccountSkips :many
SELECT account_id, game_id FROM account_skips;

-- name: AddAccountSkip :exec
INSERT OR IGNORE INTO account_skips (account_id, game_id) VALUES (?, ?);

-- name: ClearAccountSkips :exec
DELETE FROM account_skips WHERE account_id = ?;

-- name: ListAccountExtras :many
SELECT g.id, g.name, g.slug, g.twitch_game_id, g.twitch_name, g.kick_image_url
FROM account_extras e
JOIN games g ON g.id = e.game_id
WHERE e.account_id = ?
ORDER BY e.rank;

-- name: ListAllAccountExtras :many
SELECT account_id, game_id FROM account_extras;

-- name: AddAccountExtra :exec
INSERT INTO account_extras (account_id, game_id, rank) VALUES (?, ?, ?);

-- name: ClearAccountExtras :exec
DELETE FROM account_extras WHERE account_id = ?;
