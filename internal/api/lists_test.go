package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grubdrops/grubdrops/internal/store"
)

func TestLists_CRUD(t *testing.T) {
	e, _, lc, _ := gameListsEnv(t)
	ch, cancel := e.s.d.Hub.Subscribe()
	defer cancel()
	_, tok := e.session()

	resp, b := e.do("GET", "/api/lists", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.JSONEq(t, `{"lists":[]}`, string(b))

	resp, b = e.do("POST", "/api/lists", tok, map[string]any{
		"name":  "  Alts ",
		"games": []map[string]string{{"id": "g2"}, {"name": "  Brand New Game "}, {"id": "g1"}, {"id": "g2"}},
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(b))
	var got gameListJSON
	unmarshal(t, b, &got)
	assert.Regexp(t, `^gl_[0-9a-f]+$`, got.ID)
	assert.Equal(t, "Alts", got.Name)
	require.Len(t, got.Games, 3, "a repeated game keeps its first place")
	assert.Equal(t, []string{"g2", "Brand New Game", "g1"}, []string{got.Games[0].ID, got.Games[1].Name, got.Games[2].ID})
	assert.Equal(t, EventLists, recv(t, ch).Name)

	chosen, err := store.NewChosenGames(e.s.d.DB, e.s.d.Q).List(context.Background())
	require.NoError(t, err)
	assert.Len(t, chosen, 2, "a typed game is not added to the shared list")

	// A typed name matching a stored row reuses it.
	resp, b = e.do("PUT", "/api/lists/"+got.ID, tok, map[string]any{
		"name": "Mains", "games": []map[string]string{{"name": "game g3"}, {"id": "g1"}},
	})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(b))
	unmarshal(t, b, &got)
	assert.Equal(t, "Mains", got.Name)
	assert.Equal(t, []listGameJSON{{ID: "g3", Name: "Game g3"}, {ID: "g1", Name: "Game g1"}}, got.Games)
	assert.Empty(t, lc.list(), "no account on the list: nothing to reload")

	second := e.createList(tok, "Second")
	resp, b = e.do("GET", "/api/lists", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var all struct {
		Lists []gameListJSON `json:"lists"`
	}
	unmarshal(t, b, &all)
	require.Len(t, all.Lists, 2)
	assert.ElementsMatch(t, []string{got.ID, second}, []string{all.Lists[0].ID, all.Lists[1].ID})
	for _, l := range all.Lists {
		assert.NotNil(t, l.Games, "games is an array, never null")
	}

	resp, _ = e.do("DELETE", "/api/lists/"+second, tok, nil)
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
	resp, _ = e.do("DELETE", "/api/lists/"+second, tok, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp, _ = e.do("PUT", "/api/lists/gl_missing", tok, map[string]any{"name": "X", "games": []any{}})
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestLists_NameRules(t *testing.T) {
	e, _, _, _ := gameListsEnv(t)
	_, tok := e.session()
	alts := e.createList(tok, "Alts")
	e.createList(tok, "Other")

	for name, want := range map[string]int{
		"   ":                   http.StatusBadRequest,
		strings.Repeat("é", 41): http.StatusBadRequest,
		"alts":                  http.StatusConflict,
		" ALTS ":                http.StatusConflict,
		"shared LIST":           http.StatusConflict,
		strings.Repeat("é", 40): http.StatusCreated,
		"Mains":                 http.StatusCreated,
	} {
		resp, b := e.do("POST", "/api/lists", tok, map[string]any{"name": name, "games": []any{}})
		require.Equal(t, want, resp.StatusCode, name)
		if want == http.StatusConflict {
			assert.JSONEq(t, `{"error":"name_taken"}`, string(b), name)
		}
	}

	// Renaming to its own name in another case is fine; to another list's is not.
	resp, _ := e.do("PUT", "/api/lists/"+alts, tok, map[string]any{"name": "ALTS", "games": []any{}})
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	resp, _ = e.do("PUT", "/api/lists/"+alts, tok, map[string]any{"name": "other", "games": []any{}})
	assert.Equal(t, http.StatusConflict, resp.StatusCode)
}

func TestLists_Rejects(t *testing.T) {
	e, _, _, _ := gameListsEnv(t)
	_, tok := e.session()
	tooMany := make([]map[string]string, maxListGames+1)
	for i := range tooMany {
		tooMany[i] = map[string]string{"id": "g1"}
	}
	for name, games := range map[string][]map[string]string{
		"unknown id": {{"id": "nope"}},
		"empty name": {{"name": "  "}},
		"too many":   tooMany,
	} {
		resp, _ := e.do("POST", "/api/lists", tok, map[string]any{"name": "L", "games": games})
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, name)
	}
	lists, err := e.s.d.Q.ListGameLists(context.Background())
	require.NoError(t, err)
	assert.Empty(t, lists)

	for i := range maxLists {
		_, err := e.s.d.Lists.Create(context.Background(), fmt.Sprintf("L%d", i), nil)
		require.NoError(t, err)
	}
	resp, _ := e.do("POST", "/api/lists", tok, map[string]any{"name": "One more", "games": []any{}})
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "max lists")
}

func TestLists_UpdateReloadsAccountsOnIt(t *testing.T) {
	e, _, lc, id := gameListsEnv(t)
	_, tok := e.session()
	lid := e.createList(tok, "Alts", map[string]string{"id": "g1"}, map[string]string{"id": "g3"})
	resp, b := e.do("PUT", "/api/accounts/"+id+"/games", tok, map[string]any{"list_id": lid, "skip": []string{"g3"}})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(b))
	other := e.createAccount("kick", "Beta")

	// Rename only: the games stay, no reload.
	resp, _ = e.do("PUT", "/api/lists/"+lid, tok, map[string]any{"name": "Renamed", "games": []map[string]string{{"id": "g1"}, {"id": "g3"}}})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Empty(t, lc.list())

	resp, _ = e.do("PUT", "/api/lists/"+lid, tok, map[string]any{"name": "Renamed", "games": []map[string]string{{"id": "g2"}, {"id": "g1"}, {"id": "g3"}}})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, [][]string{{id}}, lc.list(), "only accounts on the list reload")
	assert.Equal(t, accountCountsJSON{ID: id, ListID: &lid, GameCount: 2, SkipCount: 1}, e.accountCounts(id), "the new game reaches the account")
	assert.Equal(t, accountCountsJSON{ID: other, GameCount: 2}, e.accountCounts(other))
}

func TestLists_DeleteMovesAccountsToShared(t *testing.T) {
	e, _, lc, id := gameListsEnv(t)
	ch, cancel := e.s.d.Hub.Subscribe()
	defer cancel()
	_, tok := e.session()
	lid := e.createList(tok, "Alts", map[string]string{"id": "g1"}, map[string]string{"id": "g3"})
	resp, _ := e.do("PUT", "/api/accounts/"+id+"/games", tok, map[string]any{"list_id": lid, "skip": []string{"g1"}})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	for len(ch) > 0 {
		<-ch
	}

	resp, _ = e.do("DELETE", "/api/lists/"+lid, tok, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	assert.Equal(t, [][]string{{id}}, lc.list())
	assert.Equal(t, EventLists, recv(t, ch).Name)
	assert.Equal(t, EventAccounts, recv(t, ch).Name)

	_, b := e.do("GET", "/api/accounts/"+id+"/games", "", nil)
	assert.JSONEq(t, `{"list_id":null,"skip":[],"extra":[]}`, string(b))
	assert.Equal(t, accountCountsJSON{ID: id, GameCount: 2}, e.accountCounts(id), "skips cleared: g1 is on Shared too")
}
