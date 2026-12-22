-- name: ListAllGames :many
SELECT id, name, slug, priority, twitch_game_id, twitch_name, kick_image_url FROM games ORDER BY name;

-- name: UpsertGame :exec
INSERT INTO games (id, name, slug, priority)
VALUES (?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET name = excluded.name, slug = excluded.slug;

-- account_games holds 1.x per-account lists, read only by the 1.x import.
-- The account purge still clears an account's rows.

-- name: ClearAccountGames :exec
DELETE FROM account_games WHERE account_id = ?;

-- name: ListGlobalGames :many
SELECT g.id, g.name, g.slug, gg.rank
FROM global_games gg
JOIN games g ON g.id = gg.game_id
ORDER BY gg.rank ASC;

-- name: AddGlobalGame :exec
INSERT INTO global_games (game_id, rank)
VALUES (?, ?)
ON CONFLICT(game_id) DO UPDATE SET rank = excluded.rank;

-- name: ClearGlobalGames :exec
DELETE FROM global_games;

-- name: SetGameTwitchID :exec
UPDATE games SET twitch_game_id = sqlc.arg(twitch_game_id) WHERE id = sqlc.arg(id) AND twitch_game_id <> sqlc.arg(twitch_game_id);

-- name: SetGameTwitchName :execrows
UPDATE games SET twitch_name = sqlc.arg(twitch_name) WHERE id = sqlc.arg(id) AND twitch_name <> sqlc.arg(twitch_name);

-- name: ListGamesInUse :many
SELECT DISTINCT g.id, g.name, g.slug, g.twitch_game_id, g.twitch_name, g.kick_image_url
FROM games g
WHERE g.id IN (SELECT game_id FROM chosen_games)
   OR g.id IN (SELECT lg.game_id FROM game_list_games lg JOIN accounts a ON a.list_id = lg.list_id)
   OR g.id IN (SELECT game_id FROM account_extras)
ORDER BY g.name;

-- name: SetGameKickImage :exec
UPDATE games SET kick_image_url = sqlc.arg(kick_image_url) WHERE id = sqlc.arg(id) AND kick_image_url <> sqlc.arg(kick_image_url);
