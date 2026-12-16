package store

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Migration 0038 keeps Streaks over drops on for accounts that had it, and
// moves the rest to default, which follows the global setting (off at
// first). Down maps on back to 1 and the rest to 0.
func TestMigration_StreaksOverDropsMode(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	b, err := migrationsFS.ReadFile("migrations/0038_account_streaks_over_drops_mode.sql")
	require.NoError(t, err)
	up, down, ok := strings.Cut(string(b), "-- +goose Down")
	require.True(t, ok)
	_, up, _ = strings.Cut(up, "-- +goose Up")

	_, err = db.ExecContext(ctx, down)
	require.NoError(t, err)
	for id, flag := range map[string]int{"on": 1, "off": 0} {
		_, err := db.ExecContext(ctx, `INSERT INTO accounts (id, platform, display_name, status, fingerprint_json, enabled, created_at, updated_at, streaks_over_drops)
			VALUES (?, 'twitch', ?, 'idle', '{}', 1, 0, 0, ?)`, id, id, flag)
		require.NoError(t, err)
	}
	_, err = db.ExecContext(ctx, up)
	require.NoError(t, err)
	for id, want := range map[string]string{"on": StreaksOn, "off": StreaksDefault} {
		var got string
		require.NoError(t, db.QueryRowContext(ctx, `SELECT streaks_over_drops FROM accounts WHERE id = ?`, id).Scan(&got))
		assert.Equal(t, want, got, id)
	}

	_, err = db.ExecContext(ctx, `UPDATE accounts SET streaks_over_drops = 'off' WHERE id = 'off'`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, down)
	require.NoError(t, err)
	for id, want := range map[string]int{"on": 1, "off": 0} {
		var got int
		require.NoError(t, db.QueryRowContext(ctx, `SELECT streaks_over_drops FROM accounts WHERE id = ?`, id).Scan(&got))
		assert.Equal(t, want, got, id)
	}
}
