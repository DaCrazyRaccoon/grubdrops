package store

import (
	"context"
	"database/sql"
	"testing"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"

	"github.com/grubdrops/grubdrops/internal/store/gen"
)

func gameListsEnv(t *testing.T) (*GameLists, *gen.Queries) {
	t.Helper()
	db, q := openV2(t)
	ctx := context.Background()
	for _, g := range []string{"g1", "g2", "g3"} {
		require.NoError(t, q.UpsertGame(ctx, gen.UpsertGameParams{ID: g, Name: "Name " + g, Slug: "slug-" + g, Priority: 100}))
	}
	seedAccount(t, q, "a1")
	seedAccount(t, q, "a2")
	return NewGameLists(db, q), q
}

func gameIDs(gs []ChosenGame) []string {
	out := []string{}
	for _, g := range gs {
		out = append(out, g.ID)
	}
	return out
}

func account(t *testing.T, q *gen.Queries, id string) gen.Account {
	t.Helper()
	a, err := q.GetAccount(context.Background(), id)
	require.NoError(t, err)
	return a
}

func TestGameLists_CRUD(t *testing.T) {
	gl, _ := gameListsEnv(t)
	ctx := context.Background()

	a, err := gl.Create(ctx, "Alts", []string{"g2", "g1", "g2"})
	require.NoError(t, err)
	require.Regexp(t, `^gl_[0-9a-f]{24}$`, a.ID)
	require.Equal(t, []string{"g2", "g1"}, gameIDs(a.Games), "a repeated game keeps its first place")
	b, err := gl.Create(ctx, "Empty", nil)
	require.NoError(t, err)
	require.Empty(t, b.Games)

	_, err = gl.Create(ctx, "Bad", []string{"nope"})
	require.Error(t, err, "an unknown game fails")

	all, err := gl.All(ctx)
	require.NoError(t, err)
	require.Len(t, all, 2, "the failed create left nothing")
	require.ElementsMatch(t, []string{"Alts", "Empty"}, []string{all[0].Name, all[1].Name})

	u, err := gl.Update(ctx, a.ID, "Mains", []string{"g3", "g1"})
	require.NoError(t, err)
	require.Equal(t, "Mains", u.Name)
	require.Equal(t, []string{"g3", "g1"}, gameIDs(u.Games))

	_, err = gl.Update(ctx, a.ID, "Mains", []string{"g1", "nope"})
	require.Error(t, err)
	got, err := gl.Get(ctx, a.ID)
	require.NoError(t, err)
	require.Equal(t, []string{"g3", "g1"}, gameIDs(got.Games), "a failed update keeps the old games")

	_, err = gl.Update(ctx, "gl_missing", "X", nil)
	require.ErrorIs(t, err, sql.ErrNoRows)
	_, err = gl.Get(ctx, "gl_missing")
	require.ErrorIs(t, err, sql.ErrNoRows)
	_, err = gl.Delete(ctx, "gl_missing")
	require.ErrorIs(t, err, sql.ErrNoRows)
}

func TestGameLists_SetAccountDropsSkipsOffList(t *testing.T) {
	gl, q := gameListsEnv(t)
	ctx := context.Background()
	c := NewChosenGames(gl.DB, q)
	require.NoError(t, c.Set(ctx, []string{"g1", "g2"}))
	l, err := gl.Create(ctx, "Alts", []string{"g3", "g2"})
	require.NoError(t, err)

	kept, err := gl.SetAccount(ctx, "a1", sql.NullString{String: l.ID, Valid: true}, []string{"g1", "g2", "g3", "nope"}, nil)
	require.NoError(t, err)
	require.Equal(t, []string{"g3", "g2"}, kept, "g1 and nope are not on the list; kept in list order")
	a := account(t, q, "a1")
	require.Equal(t, l.ID, a.ListID.String)
	skips, err := gl.Skips(ctx, a)
	require.NoError(t, err)
	require.Equal(t, []string{"g3", "g2"}, skips)

	kept, err = gl.SetAccount(ctx, "a1", sql.NullString{}, []string{"g1", "g3"}, nil)
	require.NoError(t, err)
	require.Equal(t, []string{"g1"}, kept, "shared list: g3 is not on it")
	require.False(t, account(t, q, "a1").ListID.Valid)

	_, err = gl.SetAccount(ctx, "a1", sql.NullString{String: "gl_missing", Valid: true}, nil, nil)
	require.ErrorIs(t, err, ErrNoList)
	require.False(t, account(t, q, "a1").ListID.Valid, "an unknown list changes nothing")
	skips, err = gl.Skips(ctx, account(t, q, "a1"))
	require.NoError(t, err)
	require.Equal(t, []string{"g1"}, skips)
}

func TestGameLists_MinedIsListMinusSkips(t *testing.T) {
	gl, q := gameListsEnv(t)
	ctx := context.Background()
	require.NoError(t, NewChosenGames(gl.DB, q).Set(ctx, []string{"g1", "g2", "g3"}))
	l, err := gl.Create(ctx, "Alts", []string{"g3", "g2", "g1"})
	require.NoError(t, err)

	_, err = gl.SetAccount(ctx, "a1", sql.NullString{}, []string{"g2"}, nil)
	require.NoError(t, err)
	mined, err := gl.Mined(ctx, account(t, q, "a1"))
	require.NoError(t, err)
	require.Equal(t, []string{"g1", "g3"}, gameIDs(mined), "shared list minus skips")

	_, err = gl.SetAccount(ctx, "a1", sql.NullString{String: l.ID, Valid: true}, []string{"g2"}, nil)
	require.NoError(t, err)
	mined, err = gl.Mined(ctx, account(t, q, "a1"))
	require.NoError(t, err)
	require.Equal(t, []string{"g3", "g1"}, gameIDs(mined), "named list minus skips, in list order")

	// A game added to the list reaches the account; a skipped one stays out.
	_, err = gl.Update(ctx, l.ID, "Alts", []string{"g2", "g1"})
	require.NoError(t, err)
	mined, err = gl.Mined(ctx, account(t, q, "a1"))
	require.NoError(t, err)
	require.Equal(t, []string{"g1"}, gameIDs(mined))
}

func TestGameLists_MinedAppendsExtras(t *testing.T) {
	gl, q := gameListsEnv(t)
	ctx := context.Background()
	require.NoError(t, NewChosenGames(gl.DB, q).Set(ctx, []string{"g1", "g2"}))
	l, err := gl.Create(ctx, "Alts", []string{"g1"})
	require.NoError(t, err)

	// Shared minus g1, plus g3 then g1: g1 is on the list, so it is not an extra.
	_, err = gl.SetAccount(ctx, "a1", sql.NullString{}, []string{"g1"}, []string{"g3", "g1", "g3"})
	require.NoError(t, err)
	extras, err := gl.Extras(ctx, "a1")
	require.NoError(t, err)
	require.Equal(t, []string{"g3", "g1"}, gameIDs(extras), "stored in order, a repeat kept once")
	mined, err := gl.Mined(ctx, account(t, q, "a1"))
	require.NoError(t, err)
	require.Equal(t, []string{"g2", "g3"}, gameIDs(mined), "extras last; a skipped list game stays out")

	// Extras given again follow the account to another list.
	_, err = gl.SetAccount(ctx, "a1", sql.NullString{String: l.ID, Valid: true}, nil, []string{"g2", "g3"})
	require.NoError(t, err)
	mined, err = gl.Mined(ctx, account(t, q, "a1"))
	require.NoError(t, err)
	require.Equal(t, []string{"g1", "g2", "g3"}, gameIDs(mined), "list games first, then extras in rank order")

	// A save that names no extras keeps them.
	_, err = gl.SetAccount(ctx, "a1", sql.NullString{String: l.ID, Valid: true}, nil, nil)
	require.NoError(t, err)
	extras, err = gl.Extras(ctx, "a1")
	require.NoError(t, err)
	require.Equal(t, []string{"g2", "g3"}, gameIDs(extras))

	// An extra the list gains is mined once, at its list position.
	_, err = gl.Update(ctx, l.ID, "Alts", []string{"g3", "g1"})
	require.NoError(t, err)
	mined, err = gl.Mined(ctx, account(t, q, "a1"))
	require.NoError(t, err)
	require.Equal(t, []string{"g3", "g1", "g2"}, gameIDs(mined))

	_, err = gl.SetAccount(ctx, "a1", sql.NullString{}, nil, []string{"nope"})
	require.Error(t, err, "an unknown extra fails")
	extras, err = gl.Extras(ctx, "a1")
	require.NoError(t, err)
	require.Equal(t, []string{"g2", "g3"}, gameIDs(extras), "a failed save changes nothing")
}

func TestGameLists_DeleteMovesAccountsToShared(t *testing.T) {
	gl, q := gameListsEnv(t)
	ctx := context.Background()
	require.NoError(t, NewChosenGames(gl.DB, q).Set(ctx, []string{"g1", "g2"}))
	l, err := gl.Create(ctx, "Alts", []string{"g1", "g3"})
	require.NoError(t, err)
	other, err := gl.Create(ctx, "Other", []string{"g1"})
	require.NoError(t, err)
	_, err = gl.SetAccount(ctx, "a1", sql.NullString{String: l.ID, Valid: true}, []string{"g1"}, nil)
	require.NoError(t, err)
	_, err = gl.SetAccount(ctx, "a2", sql.NullString{String: other.ID, Valid: true}, []string{"g1"}, nil)
	require.NoError(t, err)

	moved, err := gl.Delete(ctx, l.ID)
	require.NoError(t, err)
	require.Equal(t, []string{"a1"}, moved)
	a := account(t, q, "a1")
	require.False(t, a.ListID.Valid, "back on the shared list")
	rows, err := q.ListAccountSkips(ctx, "a1")
	require.NoError(t, err)
	require.Empty(t, rows, "skips cleared")
	var n int
	require.NoError(t, gl.DB.QueryRow(`SELECT count(*) FROM game_list_games WHERE list_id = ?`, l.ID).Scan(&n))
	require.Zero(t, n)

	require.Equal(t, other.ID, account(t, q, "a2").ListID.String, "other lists stay")
	skips, err := gl.Skips(ctx, account(t, q, "a2"))
	require.NoError(t, err)
	require.Equal(t, []string{"g1"}, skips)
}

func TestGameLists_Counts(t *testing.T) {
	gl, q := gameListsEnv(t)
	ctx := context.Background()
	require.NoError(t, NewChosenGames(gl.DB, q).Set(ctx, []string{"g1", "g2"}))
	l, err := gl.Create(ctx, "Alts", []string{"g1", "g2", "g3"})
	require.NoError(t, err)
	_, err = gl.SetAccount(ctx, "a1", sql.NullString{String: l.ID, Valid: true}, []string{"g3"}, nil)
	require.NoError(t, err)
	_, err = gl.SetAccount(ctx, "a2", sql.NullString{}, []string{"g2"}, nil)
	require.NoError(t, err)
	// g2 leaves the shared list: a2's skip of it stays stored but no longer counts.
	require.NoError(t, NewChosenGames(gl.DB, q).Set(ctx, []string{"g1"}))

	accts, err := q.ListAllAccounts(ctx)
	require.NoError(t, err)
	counts, err := gl.Counts(ctx, accts)
	require.NoError(t, err)
	require.Equal(t, GameCount{Games: 2, Skips: 1}, counts["a1"])
	require.Equal(t, GameCount{Games: 1, Skips: 0}, counts["a2"])

	// Extras on the list do not count; the others add to Games.
	_, err = gl.SetAccount(ctx, "a2", sql.NullString{}, nil, []string{"g1", "g3"})
	require.NoError(t, err)
	counts, err = gl.Counts(ctx, accts)
	require.NoError(t, err)
	require.Equal(t, GameCount{Games: 2, Extras: 1}, counts["a2"])
}

func TestChosenGames_InUseCoversUsedListsOnly(t *testing.T) {
	gl, q := gameListsEnv(t)
	ctx := context.Background()
	c := NewChosenGames(gl.DB, q)
	require.NoError(t, c.Set(ctx, []string{"g1"}))
	used, err := gl.Create(ctx, "Used", []string{"g2", "g1"})
	require.NoError(t, err)
	_, err = gl.Create(ctx, "Unused", []string{"g3"})
	require.NoError(t, err)
	_, err = gl.SetAccount(ctx, "a1", sql.NullString{String: used.ID, Valid: true}, []string{"g2"}, nil)
	require.NoError(t, err)

	got, err := c.InUse(ctx)
	require.NoError(t, err)
	require.Equal(t, []string{"g1", "g2"}, gameIDs(got), "a skip does not take a game out of use")
}

func TestChosenGames_InUseIncludesExtras(t *testing.T) {
	gl, q := gameListsEnv(t)
	ctx := context.Background()
	c := NewChosenGames(gl.DB, q)
	require.NoError(t, c.Set(ctx, []string{"g1"}))
	_, err := gl.SetAccount(ctx, "a1", sql.NullString{}, nil, []string{"g3"})
	require.NoError(t, err)

	got, err := c.InUse(ctx)
	require.NoError(t, err)
	require.Equal(t, []string{"g1", "g3"}, gameIDs(got))
}

func TestPurgeCascadesExtras(t *testing.T) {
	gl, q := gameListsEnv(t)
	ctx := context.Background()
	_, err := gl.SetAccount(ctx, "a1", sql.NullString{}, nil, []string{"g1"})
	require.NoError(t, err)
	require.NoError(t, q.DeleteAccount(ctx, "a1"))
	rows, err := q.ListAllAccountExtras(ctx)
	require.NoError(t, err)
	require.Empty(t, rows)
}

func TestPurgeCascadesSkips(t *testing.T) {
	gl, q := gameListsEnv(t)
	ctx := context.Background()
	require.NoError(t, NewChosenGames(gl.DB, q).Set(ctx, []string{"g1"}))
	_, err := gl.SetAccount(ctx, "a1", sql.NullString{}, []string{"g1"}, nil)
	require.NoError(t, err)
	require.NoError(t, q.DeleteAccount(ctx, "a1"))
	rows, err := q.ListAllAccountSkips(ctx)
	require.NoError(t, err)
	require.Empty(t, rows)
}

// Migration 0034 turns each account on its own list into a named list with
// the same games in the same order. Accounts on the global list get none.
func TestMigration0034OwnGamesBecomeNamedLists(t *testing.T) {
	ctx := context.Background()
	db := migratedTo(t, 33)
	for _, s := range []string{
		`INSERT OR IGNORE INTO games (id, name, slug, priority) VALUES ('m1','M1','m-1',0), ('m2','M2','m-2',0), ('m3','M3','m-3',0)`,
		`INSERT INTO accounts (id, platform, display_name, custom_name, status, fingerprint_json, enabled, created_at, updated_at, sort_order, own_games)
			VALUES ('a_own','twitch','login','Main','idle','{}',1,5,5,1,1),
			       ('a_dup','twitch','main','','idle','{}',1,6,6,2,1),
			       ('a_global','kick','glob','','idle','{}',1,7,7,3,0)`,
		`INSERT INTO account_games (account_id, game_id, rank) VALUES ('a_own','m3',0), ('a_own','m1',4), ('a_own','m2',2), ('a_global','m1',0), ('a_dup','m2',0)`,
	} {
		_, err := db.ExecContext(ctx, s)
		require.NoError(t, err, s)
	}
	require.NoError(t, goose.UpContext(ctx, db, "migrations"))

	q := gen.New(db)
	gl := NewGameLists(db, q)
	own := account(t, q, "a_own")
	require.True(t, own.ListID.Valid)
	l, err := gl.Get(ctx, own.ListID.String)
	require.NoError(t, err)
	require.Equal(t, "Main", l.Name, "named after the account")
	require.Equal(t, []string{"m3", "m2", "m1"}, gameIDs(l.Games), "rank order kept")

	dup := account(t, q, "a_dup")
	d, err := gl.Get(ctx, dup.ListID.String)
	require.NoError(t, err)
	require.Equal(t, "main 2", d.Name, "a repeated name gets a number")

	require.False(t, account(t, q, "a_global").ListID.Valid, "global list accounts stay on Shared")
	all, err := gl.All(ctx)
	require.NoError(t, err)
	require.Len(t, all, 2)

	var n int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM account_games`).Scan(&n))
	require.Equal(t, 5, n, "1.x rows stay for the import")

	require.NoError(t, goose.DownToContext(ctx, db, "migrations", 32))
	var flag int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT own_games FROM accounts WHERE id = 'a_own'`).Scan(&flag))
	require.Equal(t, 1, flag)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT own_games FROM accounts WHERE id = 'a_global'`).Scan(&flag))
	require.Equal(t, 0, flag)
}
