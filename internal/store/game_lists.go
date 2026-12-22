package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"

	"github.com/grubdrops/grubdrops/internal/store/gen"
)

// ErrNoList is returned when an account is put on a list that does not exist.
var ErrNoList = errors.New("store: unknown game list")

// GameList is a named ranked game list. Accounts on it mine its games
// instead of the shared chosen list.
type GameList struct {
	ID    string
	Name  string
	Games []ChosenGame
}

// GameCount is what an account mines: Games is its list minus its skips plus
// its extras. Skips are the skips that are on its list, Extras the extras that
// are not.
type GameCount struct{ Games, Skips, Extras int }

// GameLists stores the named lists and each account's list and skips. An
// account with no list mines the shared chosen list.
type GameLists struct {
	DB *sql.DB
	Q  *gen.Queries
}

func NewGameLists(db *sql.DB, q *gen.Queries) *GameLists { return &GameLists{DB: db, Q: q} }

func newListID() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return "gl_" + hex.EncodeToString(b[:])
}

// All returns every list, oldest first, each with its games in rank order.
func (l *GameLists) All(ctx context.Context) ([]GameList, error) {
	lists, err := l.Q.ListGameLists(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := l.Q.ListAllGameListGames(ctx)
	if err != nil {
		return nil, err
	}
	games := make(map[string][]ChosenGame, len(lists))
	for _, r := range rows {
		games[r.ListID] = append(games[r.ListID], ChosenGame{ID: r.ID, Name: r.Name, Slug: r.Slug, TwitchGameID: r.TwitchGameID, TwitchName: r.TwitchName, KickImageURL: r.KickImageUrl})
	}
	out := make([]GameList, 0, len(lists))
	for _, gl := range lists {
		g := games[gl.ID]
		if g == nil {
			g = []ChosenGame{}
		}
		out = append(out, GameList{ID: gl.ID, Name: gl.Name, Games: g})
	}
	return out, nil
}

// Get returns one list with its games; sql.ErrNoRows when it does not exist.
func (l *GameLists) Get(ctx context.Context, id string) (GameList, error) {
	return getList(ctx, l.Q, id)
}

func getList(ctx context.Context, q *gen.Queries, id string) (GameList, error) {
	gl, err := q.GetGameList(ctx, id)
	if err != nil {
		return GameList{}, err
	}
	games, err := listGames(ctx, q, id)
	if err != nil {
		return GameList{}, err
	}
	return GameList{ID: gl.ID, Name: gl.Name, Games: games}, nil
}

func listGames(ctx context.Context, q *gen.Queries, id string) ([]ChosenGame, error) {
	rows, err := q.ListGameListGames(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]ChosenGame, 0, len(rows))
	for _, r := range rows {
		out = append(out, ChosenGame{ID: r.ID, Name: r.Name, Slug: r.Slug, TwitchGameID: r.TwitchGameID, TwitchName: r.TwitchName, KickImageURL: r.KickImageUrl})
	}
	return out, nil
}

// Create adds a list holding gameIDs in order. A repeated game ID keeps its
// first position; an unknown one fails on the foreign key and adds nothing.
func (l *GameLists) Create(ctx context.Context, name string, gameIDs []string) (GameList, error) {
	tx, err := l.DB.BeginTx(ctx, nil)
	if err != nil {
		return GameList{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := l.Q.WithTx(tx)
	id := newListID()
	if err := q.CreateGameList(ctx, gen.CreateGameListParams{ID: id, Name: name, CreatedAt: time.Now().Unix()}); err != nil {
		return GameList{}, err
	}
	if err := setListGames(ctx, q, id, gameIDs); err != nil {
		return GameList{}, err
	}
	gl, err := getList(ctx, q, id)
	if err != nil {
		return GameList{}, err
	}
	return gl, tx.Commit()
}

// Update replaces the list's name and games, like Create. It returns
// sql.ErrNoRows when the list does not exist.
func (l *GameLists) Update(ctx context.Context, id, name string, gameIDs []string) (GameList, error) {
	tx, err := l.DB.BeginTx(ctx, nil)
	if err != nil {
		return GameList{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := l.Q.WithTx(tx)
	n, err := q.RenameGameList(ctx, gen.RenameGameListParams{Name: name, ID: id})
	if err != nil {
		return GameList{}, err
	}
	if n == 0 {
		return GameList{}, sql.ErrNoRows
	}
	if err := q.ClearGameListGames(ctx, id); err != nil {
		return GameList{}, err
	}
	if err := setListGames(ctx, q, id, gameIDs); err != nil {
		return GameList{}, err
	}
	gl, err := getList(ctx, q, id)
	if err != nil {
		return GameList{}, err
	}
	return gl, tx.Commit()
}

func setListGames(ctx context.Context, q *gen.Queries, id string, gameIDs []string) error {
	seen := make(map[string]bool, len(gameIDs))
	for _, g := range gameIDs {
		if seen[g] {
			continue
		}
		if err := q.AddGameListGame(ctx, gen.AddGameListGameParams{ListID: id, GameID: g, Rank: int64(len(seen))}); err != nil {
			return err
		}
		seen[g] = true
	}
	return nil
}

// Delete removes a list. Accounts on it go back to the shared list with
// their skips cleared; their IDs are returned. It returns sql.ErrNoRows when
// the list does not exist.
func (l *GameLists) Delete(ctx context.Context, id string) ([]string, error) {
	tx, err := l.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	q := l.Q.WithTx(tx)
	accts, err := q.ListGameListAccounts(ctx, sql.NullString{String: id, Valid: true})
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	for _, a := range accts {
		if err := q.ClearAccountSkips(ctx, a); err != nil {
			return nil, err
		}
		if err := q.SetAccountList(ctx, gen.SetAccountListParams{UpdatedAt: now, ID: a}); err != nil {
			return nil, err
		}
	}
	n, err := q.DeleteGameList(ctx, id)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, sql.ErrNoRows
	}
	return accts, tx.Commit()
}

// Accounts returns the IDs of the accounts on the list, in account order.
func (l *GameLists) Accounts(ctx context.Context, id string) ([]string, error) {
	return l.Q.ListGameListAccounts(ctx, sql.NullString{String: id, Valid: true})
}

// baseGames is the list an account with list listID mines from, before
// its skips: that list's games, or the shared chosen list.
func baseGames(ctx context.Context, q *gen.Queries, listID sql.NullString) ([]ChosenGame, error) {
	if listID.Valid {
		return listGames(ctx, q, listID.String)
	}
	rows, err := q.ListChosenGames(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ChosenGame, 0, len(rows))
	for _, r := range rows {
		out = append(out, ChosenGame{ID: r.ID, Name: r.Name, Slug: r.Slug, TwitchGameID: r.TwitchGameID, TwitchName: r.TwitchName, KickImageURL: r.KickImageUrl})
	}
	return out, nil
}

func skipSet(ctx context.Context, q *gen.Queries, accountID string) (map[string]bool, error) {
	rows, err := q.ListAccountSkips(ctx, accountID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(rows))
	for _, id := range rows {
		out[id] = true
	}
	return out, nil
}

// Skips returns the account's skips that are on its current list, in list
// order. Stored skips of games no longer on the list are left out.
func (l *GameLists) Skips(ctx context.Context, a gen.Account) ([]string, error) {
	base, err := baseGames(ctx, l.Q, a.ListID)
	if err != nil {
		return nil, err
	}
	skips, err := skipSet(ctx, l.Q, a.ID)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, g := range base {
		if skips[g.ID] {
			out = append(out, g.ID)
		}
	}
	return out, nil
}

// Extras returns the account's extra games in rank order, including any that
// are now on its list.
func (l *GameLists) Extras(ctx context.Context, accountID string) ([]ChosenGame, error) {
	rows, err := l.Q.ListAccountExtras(ctx, accountID)
	if err != nil {
		return nil, err
	}
	out := make([]ChosenGame, 0, len(rows))
	for _, r := range rows {
		out = append(out, ChosenGame{ID: r.ID, Name: r.Name, Slug: r.Slug, TwitchGameID: r.TwitchGameID, TwitchName: r.TwitchName, KickImageURL: r.KickImageUrl})
	}
	return out, nil
}

// Mined returns the games the account mines in rank order: its list, or the
// shared chosen list, minus its skips, then its extras. An extra that is on
// the list is left out, so a game is mined once, at its list position.
func (l *GameLists) Mined(ctx context.Context, a gen.Account) ([]ChosenGame, error) {
	base, err := baseGames(ctx, l.Q, a.ListID)
	if err != nil {
		return nil, err
	}
	skips, err := skipSet(ctx, l.Q, a.ID)
	if err != nil {
		return nil, err
	}
	extras, err := l.Extras(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	onBase := make(map[string]bool, len(base))
	out := make([]ChosenGame, 0, len(base)+len(extras))
	for _, g := range base {
		onBase[g.ID] = true
		if !skips[g.ID] {
			out = append(out, g)
		}
	}
	for _, g := range extras {
		if !onBase[g.ID] {
			out = append(out, g)
		}
	}
	return out, nil
}

// SetAccount puts the account on listID, or the shared list when listID is
// not valid, and replaces its skips in one transaction. Skips of games not on
// that list are dropped. A nil extra keeps the account's extras; otherwise
// they are replaced, in the given order, a repeated one at its first place.
// An unknown extra fails on the foreign key and changes nothing. It returns
// the kept skips in list order, or ErrNoList when listID names no list.
func (l *GameLists) SetAccount(ctx context.Context, accountID string, listID sql.NullString, skip, extra []string) ([]string, error) {
	tx, err := l.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	q := l.Q.WithTx(tx)
	if listID.Valid {
		if _, err := q.GetGameList(ctx, listID.String); errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNoList
		} else if err != nil {
			return nil, err
		}
	}
	base, err := baseGames(ctx, q, listID)
	if err != nil {
		return nil, err
	}
	want := make(map[string]bool, len(skip))
	for _, id := range skip {
		want[id] = true
	}
	if err := q.SetAccountList(ctx, gen.SetAccountListParams{ListID: listID, UpdatedAt: time.Now().Unix(), ID: accountID}); err != nil {
		return nil, err
	}
	if err := q.ClearAccountSkips(ctx, accountID); err != nil {
		return nil, err
	}
	kept := []string{}
	for _, g := range base {
		if !want[g.ID] {
			continue
		}
		if err := q.AddAccountSkip(ctx, gen.AddAccountSkipParams{AccountID: accountID, GameID: g.ID}); err != nil {
			return nil, err
		}
		kept = append(kept, g.ID)
	}
	if extra != nil {
		if err := q.ClearAccountExtras(ctx, accountID); err != nil {
			return nil, err
		}
		added := make(map[string]bool, len(extra))
		for _, id := range extra {
			if added[id] {
				continue
			}
			if err := q.AddAccountExtra(ctx, gen.AddAccountExtraParams{AccountID: accountID, GameID: id, Rank: int64(len(added))}); err != nil {
				return nil, err
			}
			added[id] = true
		}
	}
	return kept, tx.Commit()
}

// Counts returns each account's GameCount, keyed by account ID.
func (l *GameLists) Counts(ctx context.Context, accts []gen.Account) (map[string]GameCount, error) {
	chosen, err := l.Q.ListChosenGames(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := l.Q.ListAllGameListGames(ctx)
	if err != nil {
		return nil, err
	}
	skipRows, err := l.Q.ListAllAccountSkips(ctx)
	if err != nil {
		return nil, err
	}
	extraRows, err := l.Q.ListAllAccountExtras(ctx)
	if err != nil {
		return nil, err
	}
	// Game sets keyed by list ID; "" is the shared list.
	lists := map[string]map[string]bool{"": make(map[string]bool, len(chosen))}
	for _, c := range chosen {
		lists[""][c.ID] = true
	}
	for _, r := range rows {
		if lists[r.ListID] == nil {
			lists[r.ListID] = map[string]bool{}
		}
		lists[r.ListID][r.ID] = true
	}
	skips := map[string][]string{}
	for _, s := range skipRows {
		skips[s.AccountID] = append(skips[s.AccountID], s.GameID)
	}
	extras := map[string][]string{}
	for _, e := range extraRows {
		extras[e.AccountID] = append(extras[e.AccountID], e.GameID)
	}
	out := make(map[string]GameCount, len(accts))
	for _, a := range accts {
		games := lists[a.ListID.String]
		c := GameCount{}
		for _, g := range skips[a.ID] {
			if games[g] {
				c.Skips++
			}
		}
		for _, g := range extras[a.ID] {
			if !games[g] {
				c.Extras++
			}
		}
		c.Games = len(games) - c.Skips + c.Extras
		out[a.ID] = c
	}
	return out, nil
}
