package api

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grubdrops/grubdrops/internal/store"
	"github.com/grubdrops/grubdrops/internal/store/gen"
)

// listCalls records ListChanged calls.
type listCalls struct {
	mu    sync.Mutex
	calls [][]string
}

func (l *listCalls) on(ids []string) {
	l.mu.Lock()
	l.calls = append(l.calls, append([]string(nil), ids...))
	l.mu.Unlock()
}

func (l *listCalls) list() [][]string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([][]string(nil), l.calls...)
}

// gameListsEnv serves the account and list routes with games g1 to g3, g1
// and g2 on the shared list, and one account.
func gameListsEnv(t *testing.T) (*env, *calls, *listCalls, string) {
	t.Helper()
	e, c := accountsEnv(t)
	lc := &listCalls{}
	e.s.d.Lists = store.NewGameLists(e.s.d.DB, e.s.d.Q)
	e.s.d.ListChanged = lc.on
	e.s.routesLists(e.s.protected)
	ctx := context.Background()
	for _, g := range []string{"g1", "g2", "g3"} {
		require.NoError(t, e.s.d.Q.UpsertGame(ctx, gen.UpsertGameParams{ID: g, Name: "Game " + g, Slug: "game-" + g}))
	}
	require.NoError(t, store.NewChosenGames(e.s.d.DB, e.s.d.Q).Set(ctx, []string{"g1", "g2"}))
	return e, c, lc, e.createAccount("twitch", "Alpha")
}

// createList posts a list and returns its id.
func (e *env) createList(tok, name string, games ...map[string]string) string {
	e.t.Helper()
	if games == nil {
		games = []map[string]string{}
	}
	resp, b := e.do("POST", "/api/lists", tok, map[string]any{"name": name, "games": games})
	require.Equal(e.t, http.StatusCreated, resp.StatusCode, string(b))
	return jsonField(e.t, b, "id")
}

type accountCountsJSON struct {
	ID         string  `json:"id"`
	ListID     *string `json:"list_id"`
	GameCount  int     `json:"game_count"`
	SkipCount  int     `json:"skip_count"`
	ExtraCount int     `json:"extra_count"`
}

func (e *env) accountCounts(id string) accountCountsJSON {
	e.t.Helper()
	_, b := e.do("GET", "/api/accounts", "", nil)
	var list []accountCountsJSON
	unmarshal(e.t, b, &list)
	for _, a := range list {
		if a.ID == id {
			return a
		}
	}
	e.t.Fatalf("account %s not listed", id)
	return accountCountsJSON{}
}

func TestAccountGames_SetAndRead(t *testing.T) {
	e, c, _, id := gameListsEnv(t)
	_, tok := e.session()

	resp, b := e.do("GET", "/api/accounts/"+id+"/games", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.JSONEq(t, `{"list_id":null,"skip":[],"extra":[]}`, string(b))
	assert.Equal(t, accountCountsJSON{ID: id, GameCount: 2}, e.accountCounts(id))

	lid := e.createList(tok, "Alts", map[string]string{"id": "g3"}, map[string]string{"id": "g2"}, map[string]string{"id": "g1"})

	before := len(c.changedList())
	resp, b = e.do("PUT", "/api/accounts/"+id+"/games", tok, map[string]any{"list_id": lid, "skip": []string{"g1", "g2", "nope"}})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(b))
	assert.JSONEq(t, `{"list_id":"`+lid+`","skip":["g2","g1"],"extra":[]}`, string(b), "unknown skips dropped, list order")
	assert.Equal(t, []string{id}, c.changedList()[before:], "the runner reloads")
	assert.Equal(t, accountCountsJSON{ID: id, ListID: &lid, GameCount: 1, SkipCount: 2}, e.accountCounts(id))

	_, b = e.do("GET", "/api/accounts/"+id+"/games", "", nil)
	assert.JSONEq(t, `{"list_id":"`+lid+`","skip":["g2","g1"],"extra":[]}`, string(b))

	// Back to Shared: g3 is not on it, so its skip is dropped.
	resp, b = e.do("PUT", "/api/accounts/"+id+"/games", tok, map[string]any{"list_id": nil, "skip": []string{"g3", "g2"}})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(b))
	assert.JSONEq(t, `{"list_id":null,"skip":["g2"],"extra":[]}`, string(b))
	assert.Equal(t, accountCountsJSON{ID: id, GameCount: 1, SkipCount: 1}, e.accountCounts(id))

	// Deleting the account removes its skips.
	resp, _ = e.do("DELETE", "/api/accounts/"+id, tok, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	rows, err := e.s.d.Q.ListAllAccountSkips(context.Background())
	require.NoError(t, err)
	assert.Empty(t, rows)
}

func TestAccountGames_Extras(t *testing.T) {
	e, c, _, id := gameListsEnv(t)
	_, tok := e.session()
	put := func(body map[string]any) (int, string) {
		resp, b := e.do("PUT", "/api/accounts/"+id+"/games", tok, body)
		return resp.StatusCode, string(b)
	}

	before := len(c.changedList())
	// g3 is off the shared list; g1 is on it, so it is no extra to count.
	code, b := put(map[string]any{"list_id": nil, "skip": []string{"g2"}, "extra": []map[string]string{{"id": "g3"}, {"id": "g1"}}})
	require.Equal(t, http.StatusOK, code, b)
	assert.JSONEq(t, `{"list_id":null,"skip":["g2"],"extra":[{"id":"g3","name":"Game g3"},{"id":"g1","name":"Game g1"}]}`, b)
	assert.Equal(t, []string{id}, c.changedList()[before:], "the runner reloads")
	assert.Equal(t, accountCountsJSON{ID: id, GameCount: 2, SkipCount: 1, ExtraCount: 1}, e.accountCounts(id))
	_, got := e.do("GET", "/api/accounts/"+id+"/games", "", nil)
	assert.JSONEq(t, b, string(got))

	// A save without extra, like picking a list, keeps them.
	lid := e.createList(tok, "Alts", map[string]string{"id": "g2"})
	code, b = put(map[string]any{"list_id": lid, "skip": []string{}})
	require.Equal(t, http.StatusOK, code, b)
	assert.JSONEq(t, `{"list_id":"`+lid+`","skip":[],"extra":[{"id":"g3","name":"Game g3"},{"id":"g1","name":"Game g1"}]}`, b)

	// Replace-all: an empty extra clears them.
	code, b = put(map[string]any{"list_id": nil, "skip": []string{}, "extra": []map[string]string{}})
	require.Equal(t, http.StatusOK, code, b)
	assert.JSONEq(t, `{"list_id":null,"skip":[],"extra":[]}`, b)

	// An extra given by name alone adds the game, and another account naming it reuses the row.
	code, b = put(map[string]any{"list_id": nil, "skip": []string{}, "extra": []map[string]string{{"name": "Brand New Game"}}})
	require.Equal(t, http.StatusOK, code, b)
	var got1 accountGamesJSON
	unmarshal(t, []byte(b), &got1)
	require.Len(t, got1.Extra, 1)
	newID := got1.Extra[0].ID
	assert.NotEmpty(t, newID)
	assert.Equal(t, "Brand New Game", got1.Extra[0].Name)
	acct, err := e.s.d.Q.GetAccount(context.Background(), id)
	require.NoError(t, err)
	mined, err := e.s.d.Lists.Mined(context.Background(), acct)
	require.NoError(t, err)
	assert.Equal(t, []string{"g1", "g2", newID}, gameIDsOf(mined), "mined after the list")

	other := e.createAccount("kick", "Beta")
	resp, b2 := e.do("PUT", "/api/accounts/"+other+"/games", tok, map[string]any{"list_id": nil, "skip": []string{}, "extra": []map[string]string{{"name": " brand  new game "}}})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(b2))
	var got2 accountGamesJSON
	unmarshal(t, b2, &got2)
	require.Len(t, got2.Extra, 1)
	assert.Equal(t, newID, got2.Extra[0].ID, "same game row")
	all, err := e.s.d.Q.ListAllGames(context.Background())
	require.NoError(t, err)
	n := 0
	for _, g := range all {
		if g.ID == newID {
			n++
		}
	}
	assert.Equal(t, 1, n)

	// Deleting the accounts removes their extras.
	for _, aid := range []string{id, other} {
		resp, _ = e.do("DELETE", "/api/accounts/"+aid, tok, nil)
		require.Equal(t, http.StatusNoContent, resp.StatusCode)
	}
	rows, err := e.s.d.Q.ListAllAccountExtras(context.Background())
	require.NoError(t, err)
	assert.Empty(t, rows)
}

func TestAccountGames_Rejects(t *testing.T) {
	e, c, _, id := gameListsEnv(t)
	_, tok := e.session()
	before := len(c.changedList())
	many := make([]string, maxAccountSkips+1)
	for i := range many {
		many[i] = "g1"
	}
	tooManyExtras := make([]map[string]string, maxAccountExtras+1)
	for i := range tooManyExtras {
		tooManyExtras[i] = map[string]string{"id": "g1"}
	}
	for name, body := range map[string]map[string]any{
		"unknown list":    {"list_id": "gl_missing", "skip": []string{}},
		"too many skips":  {"list_id": nil, "skip": many},
		"unknown extra":   {"list_id": nil, "skip": []string{}, "extra": []map[string]string{{"id": "g1"}, {"id": "nope"}}},
		"too many extras": {"list_id": nil, "skip": []string{}, "extra": tooManyExtras},
	} {
		resp, _ := e.do("PUT", "/api/accounts/"+id+"/games", tok, body)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, name)
	}
	resp, _ := e.do("PUT", "/api/accounts/acc_missing/games", tok, map[string]any{"list_id": nil})
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	a, err := e.s.d.Q.GetAccount(context.Background(), id)
	require.NoError(t, err)
	assert.False(t, a.ListID.Valid)
	assert.Len(t, c.changedList(), before)
	rows, err := e.s.d.Q.ListAllAccountExtras(context.Background())
	require.NoError(t, err)
	assert.Empty(t, rows, "a refused save stores nothing")
}
