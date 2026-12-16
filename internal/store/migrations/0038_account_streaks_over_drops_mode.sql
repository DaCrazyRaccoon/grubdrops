-- +goose Up
-- Streaks over drops per account becomes default, on or off. default follows
-- the global setting, which starts off. Accounts that had it on stay on; the
-- rest follow the global setting, so nothing changes until it is turned on.
ALTER TABLE accounts ADD COLUMN streaks_over_drops_mode TEXT NOT NULL DEFAULT 'default';
UPDATE accounts SET streaks_over_drops_mode = 'on' WHERE streaks_over_drops = 1;
ALTER TABLE accounts DROP COLUMN streaks_over_drops;
ALTER TABLE accounts RENAME COLUMN streaks_over_drops_mode TO streaks_over_drops;

-- +goose Down
ALTER TABLE accounts ADD COLUMN streaks_over_drops_flag INTEGER NOT NULL DEFAULT 0;
UPDATE accounts SET streaks_over_drops_flag = 1 WHERE streaks_over_drops = 'on';
ALTER TABLE accounts DROP COLUMN streaks_over_drops;
ALTER TABLE accounts RENAME COLUMN streaks_over_drops_flag TO streaks_over_drops;
