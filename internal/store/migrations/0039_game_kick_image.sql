-- +goose Up
-- The game's Kick category image, for box art when Twitch has no id for the
-- game and no Kick campaign names it right now.
ALTER TABLE games ADD COLUMN kick_image_url TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE games DROP COLUMN kick_image_url;
