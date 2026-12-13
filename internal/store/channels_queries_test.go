package store

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grubdrops/grubdrops/internal/store/gen"
)

func TestQueries_AccountChannels(t *testing.T) {
	db := openTest(t)
	q := gen.New(db)
	ctx := context.Background()
	now := time.Now().Unix()

	_, err := q.CreateAccount(ctx, gen.CreateAccountParams{
		ID: "acc-1", Platform: "kick", DisplayName: "k",
		Status: "idle", FingerprintJson: "{}", Enabled: 1,
		CreatedAt: now, UpdatedAt: now,
	})
	require.NoError(t, err)

	require.NoError(t, q.AddAccountChannel(ctx, gen.AddAccountChannelParams{
		AccountID: "acc-1", Channel: "adrianozendejas32", Rank: 0,
	}))
	require.NoError(t, q.AddAccountChannel(ctx, gen.AddAccountChannelParams{
		AccountID: "acc-1", Channel: "xqc", Rank: 0,
	}))
	// Upsert same channel must not duplicate (PK conflict path).
	require.NoError(t, q.AddAccountChannel(ctx, gen.AddAccountChannelParams{
		AccountID: "acc-1", Channel: "xqc", Rank: 0,
	}))

	rows, err := q.ListAccountChannels(ctx, "acc-1")
	require.NoError(t, err)
	got := []string{}
	for _, r := range rows {
		got = append(got, r.Channel)
	}
	assert.ElementsMatch(t, []string{"adrianozendejas32", "xqc"}, got)

	require.NoError(t, q.RemoveAccountChannel(ctx, gen.RemoveAccountChannelParams{
		AccountID: "acc-1", Channel: "xqc",
	}))
	rows, err = q.ListAccountChannels(ctx, "acc-1")
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, "adrianozendejas32", rows[0].Channel)

	require.NoError(t, q.ClearAccountChannels(ctx, "acc-1"))
	rows, err = q.ListAccountChannels(ctx, "acc-1")
	require.NoError(t, err)
	assert.Empty(t, rows)
}

func TestQueries_BlockedChannels(t *testing.T) {
	db := openTest(t)
	q := gen.New(db)
	ctx := context.Background()
	now := time.Now().Unix()
	for _, id := range []string{"acc-1", "acc-2"} {
		_, err := q.CreateAccount(ctx, gen.CreateAccountParams{
			ID: id, Platform: "kick", DisplayName: id,
			Status: "idle", FingerprintJson: "{}", Enabled: 1,
			CreatedAt: now, UpdatedAt: now,
		})
		require.NoError(t, err)
	}
	add := func(acc, ch string) {
		require.NoError(t, q.AddBlockedChannel(ctx, gen.AddBlockedChannelParams{AccountID: acc, Channel: ch, CreatedAt: now}))
	}
	add("acc-1", "XQC")
	add("acc-1", "xqc") // same channel, any case
	add("acc-1", "Amouranth")
	add("acc-2", "xqc")

	got, err := q.ListBlockedChannels(ctx, "acc-1")
	require.NoError(t, err)
	assert.Equal(t, []string{"amouranth", "xqc"}, got)

	require.NoError(t, q.RemoveBlockedChannel(ctx, gen.RemoveBlockedChannelParams{AccountID: "acc-1", Channel: "XQC"}))
	got, err = q.ListBlockedChannels(ctx, "acc-1")
	require.NoError(t, err)
	assert.Equal(t, []string{"amouranth"}, got)

	_, err = db.ExecContext(ctx, `DELETE FROM accounts WHERE id = 'acc-2'`)
	require.NoError(t, err)
	got, err = q.ListBlockedChannels(ctx, "acc-2")
	require.NoError(t, err)
	assert.Empty(t, got)
}
