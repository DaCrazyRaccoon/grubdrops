package api

import (
	"context"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/grubdrops/grubdrops/internal/collect"
	"github.com/grubdrops/grubdrops/internal/gameslug"
	"github.com/grubdrops/grubdrops/internal/plan"
	"github.com/grubdrops/grubdrops/internal/platform/twitch"
	"github.com/grubdrops/grubdrops/internal/store"
	"github.com/grubdrops/grubdrops/internal/store/gen"
)

const maxGameSearch = 10

type gameCampaignJSON struct {
	ID       string  `json:"id"`
	Platform string  `json:"platform"`
	Name     string  `json:"name"`
	Drops    int     `json:"drops"`
	EndsAt   *string `json:"ends_at"`
}

// needsLinkJSON is an account that must link an external account before the
// game's drops can be claimed. URL is http(s) or "".
type needsLinkJSON struct {
	AccountID   string `json:"account_id"`
	AccountName string `json:"account_name"`
	Platform    string `json:"platform"`
	URL         string `json:"url"`
}

// pausedHolderJSON is a paused account with a drop of the game left to mine.
type pausedHolderJSON struct {
	AccountID   string `json:"account_id"`
	AccountName string `json:"account_name"`
	Platform    string `json:"platform"`
}

type gameJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
	// TwitchName is Twitch's name for the game, "" until known. Twitch
	// campaigns can name a renamed game this way.
	TwitchName string `json:"twitch_name"`
	Priority   int    `json:"priority"`
	BoxArtURL  string `json:"box_art_url"`
	State      string `json:"state"`
	// OpensAt is when the next repeat day opens on an enabled account,
	// set only in state next_day; null when the platform gave no time.
	OpensAt   *string            `json:"opens_at"`
	Campaigns []gameCampaignJSON `json:"campaigns"`
	NeedsLink []needsLinkJSON    `json:"needs_link"`
	// PausedHolders lists the paused accounts with a drop of the game left
	// to mine, in account order.
	PausedHolders []pausedHolderJSON `json:"paused_holders"`
}

type gamesJSON struct {
	Games []gameJSON `json:"games"`
	// Listed are the games off the Shared list that a named list some
	// account mines holds, by name. Their Priority is 0.
	Listed     []gameJSON `json:"listed"`
	LastScanAt *string    `json:"last_scan_at"`
	NextScanAt *string    `json:"next_scan_at"`
}

type gameHitJSON struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	BoxArtURL string `json:"box_art_url"`
	Chosen    bool   `json:"chosen"`
	Priority  *int   `json:"priority"`
}

// boxArtURL is the Twitch directory box art for a game: the IGDB id form
// when the Twitch game id is known, which works for newer games where the
// name form redirects to a placeholder.
func boxArtURL(name, twitchID string) string {
	if u := twitch.BoxArtURL("", twitchID); u != "" {
		return u
	}
	return twitch.BoxArtByName(name)
}

// storedArt is a stored game's box art: the Twitch id form, then its saved
// Kick category image through the /api/img/kick proxy, then the name-keyed
// Twitch URL, which only older games answer.
func storedArt(name, twitchID, kickImage string) string {
	if twitchID == "" {
		if u := rewardImage("kick", kickImage); u != "" {
			return u
		}
	}
	return boxArtURL(name, twitchID)
}

// kickCategoryArt is the first Kick category image among cs, through the
// /api/img/kick proxy, else fallback. A game with no Twitch id is often
// Kick-only, and the name-keyed Twitch URL has nothing for it.
func kickCategoryArt(cs []collect.CampaignSummary, fallback string) string {
	for _, c := range cs {
		if c.Platform != "kick" {
			continue
		}
		if u := rewardImage("kick", c.BoxArtURL); u != "" {
			return u
		}
	}
	return fallback
}

func (s *server) routesGames(r chi.Router) {
	r.Get("/games", s.handleGamesList)
	r.Post("/games", s.handleGamesAdd)
	r.Put("/games", s.handleGamesReorder)
	r.Get("/games/search", s.handleGamesSearch)
	r.Get("/games/resolve", s.handleGameResolve)
	r.Post("/games/scan", s.handleGamesScan)
}

func (s *server) gamesChanged() {
	if s.d.GamesChanged != nil {
		s.d.GamesChanged()
	}
}

// gamesView builds the chosen games in priority order, then the games only
// named lists hold, with their live state.
func (s *server) gamesView(r *http.Request) (gamesJSON, error) {
	chosen, err := s.d.Chosen.List(r.Context())
	if err != nil {
		return gamesJSON{}, err
	}
	shared := len(chosen)
	inUse, err := s.d.Chosen.InUse(r.Context())
	if err != nil {
		return gamesJSON{}, err
	}
	onShared := make(map[string]bool, shared)
	for _, c := range chosen {
		onShared[c.ID] = true
	}
	for _, c := range inUse {
		if !onShared[c.ID] {
			chosen = append(chosen, c)
		}
	}
	games := make([]plan.Game, len(chosen))
	for i, c := range chosen {
		games[i] = plan.Game{Name: c.Name, Slug: c.Slug, TwitchName: c.TwitchName}
	}
	var statuses []collect.GameStatus
	if s.d.Board != nil {
		statuses = s.d.Board.Games(games)
	}
	mining := map[int]bool{}
	var next time.Time
	var accts []gen.Account
	acctsOK := false
	if s.d.Q != nil {
		if a, err := s.d.Q.ListAllAccounts(r.Context()); err == nil {
			accts, acctsOK = a, true
		}
	}
	names := make(map[string]string, len(accts))
	for _, a := range accts {
		names[a.ID] = store.AccountName(a)
	}
	paused := pausedAccounts(accts)
	holders := s.pausedHolders(r.Context(), games, statuses, accts, time.Now())
	if s.d.Pool != nil {
		snaps := s.d.Pool.Snapshots()
		if acctsOK {
			next = earliestNextScan(snaps, paused)
		}
		for _, snap := range snaps {
			if snap.Current == nil {
				continue
			}
			if i, ok := plan.Match(games, snap.Current.Campaign.Game); ok {
				mining[i] = true
			}
		}
	}
	out := gamesJSON{Games: make([]gameJSON, 0, shared), Listed: make([]gameJSON, 0, len(chosen)-shared)}
	var last time.Time
	for i, c := range chosen {
		g := gameJSON{
			ID: c.ID, Name: c.Name, Slug: c.Slug, TwitchName: c.TwitchName,
			BoxArtURL: storedArt(c.Name, c.TwitchGameID, c.KickImageURL), State: "no_campaign",
			Campaigns: []gameCampaignJSON{}, NeedsLink: []needsLinkJSON{},
			PausedHolders: holders[i],
		}
		if i < shared {
			g.Priority = i + 1
		}
		if i < len(statuses) {
			if c.TwitchGameID == "" {
				g.BoxArtURL = kickCategoryArt(statuses[i].Campaigns, g.BoxArtURL)
			}
			for _, cs := range statuses[i].Campaigns {
				cj := gameCampaignJSON{
					ID: cs.ID, Platform: cs.Platform, Name: cs.Name, Drops: cs.Drops,
					EndsAt: rfc3339(cs.EndsAt),
				}
				g.Campaigns = append(g.Campaigns, cj)
			}
			// Accounts no longer in the store are dropped.
			for _, n := range statuses[i].NeedsLink {
				name, ok := names[n.AccountID]
				if !ok {
					continue
				}
				g.NeedsLink = append(g.NeedsLink, needsLinkJSON{
					AccountID: n.AccountID, AccountName: name, Platform: n.Platform,
					URL: collect.SafeLinkURL(n.URL),
				})
			}
			if statuses[i].LastScanAt.After(last) {
				last = statuses[i].LastScanAt
			}
		}
		// A paused account's last scan stays on the board, so only an
		// enabled (or unknown) account's queue makes the game wait. A game
		// only paused accounts hold reads paused: nothing mines it until one
		// resumes.
		var opens *time.Time
		if i < len(statuses) {
			opens = cooldownActive(statuses[i].Cooldowns, paused)
		}
		switch {
		case mining[i]:
			g.State = "mining"
		case i < len(statuses) && queuedByActive(statuses[i].QueuedBy, paused):
			g.State = "waiting"
		case opens != nil:
			// Every drop left waits on a repeat day's window.
			g.State = "next_day"
			g.OpensAt = rfc3339(*opens)
		case len(g.PausedHolders) > 0:
			g.State = "paused"
		case len(g.Campaigns) > 0:
			// Every drop is claimed or skipped on every account.
			g.State = "done"
		}
		if i < shared {
			out.Games = append(out.Games, g)
		} else {
			out.Listed = append(out.Listed, g)
		}
	}
	out.LastScanAt = rfc3339(last)
	out.NextScanAt = rfc3339(next)
	return out, nil
}

// queuedByActive reports whether an account not in paused has a drop left.
func queuedByActive(ids []string, paused map[string]bool) bool {
	for _, id := range ids {
		if !paused[id] {
			return true
		}
	}
	return false
}

// cooldownActive returns the earliest open time of a repeat day on an
// account not in paused (zero when none gave a time), or nil when no such
// account waits on one.
func cooldownActive(cs []collect.Cooldown, paused map[string]bool) *time.Time {
	var out *time.Time
	for _, c := range cs {
		if paused[c.AccountID] {
			continue
		}
		switch {
		case out == nil:
			u := c.Until
			out = &u
		case !c.Until.IsZero() && (out.IsZero() || c.Until.Before(*out)):
			*out = c.Until
		}
	}
	return out
}

// heldStates are the stored drop states with minutes left to mine or a
// claim left to make.
var heldStates = map[string]bool{
	collect.StateEligible: true, collect.StateAccruing: true, collect.StateClaimable: true,
}

// pausedHolders lists, per game, the paused accounts with a drop of it left
// to mine, in accts order. A paused account runs no scans, so it reads the
// account's last board scan and, since that is gone after a restart, its
// stored drop states. Drops past their end do not count. Every entry is
// non-nil.
func (s *server) pausedHolders(ctx context.Context, games []plan.Game, statuses []collect.GameStatus, accts []gen.Account, now time.Time) [][]pausedHolderJSON {
	out := make([][]pausedHolderJSON, len(games))
	for i := range out {
		out[i] = []pausedHolderJSON{}
	}
	for _, a := range accts {
		if a.Enabled != 0 {
			continue
		}
		held := make([]bool, len(games))
		for i, st := range statuses {
			for _, id := range st.QueuedBy {
				if id == a.ID {
					held[i] = true
				}
			}
		}
		if s.d.Q != nil {
			rows, err := s.d.Q.ListDropStatesForAccount(ctx, a.ID)
			if err != nil {
				slog.Warn("games: read paused drop states failed", "kind", "error", "account", a.ID, "err", err)
			}
			for _, r := range rows {
				if !heldStates[r.State] || (r.EndsAt != 0 && r.EndsAt <= now.Unix()) {
					continue
				}
				if i, ok := plan.Match(games, r.Game); ok {
					held[i] = true
				}
			}
		}
		for i, h := range held {
			if h {
				out[i] = append(out[i], pausedHolderJSON{
					AccountID: a.ID, AccountName: store.AccountName(a), Platform: a.Platform,
				})
			}
		}
	}
	return out
}

func (s *server) handleGamesList(w http.ResponseWriter, r *http.Request) {
	v, err := s.gamesView(r)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// gameRowID is the games-table id for a typed name; false when the name has
// no usable slug.
func gameRowID(name string) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" || gameslug.Slug(name) == "" {
		return "", false
	}
	return gameslug.ID(name), true
}

// matchGameRow finds the stored row for a typed name. An existing row with
// the same slug but another id (seeded by a migration) wins, since slug is
// unique. It returns that row's id, or id unchanged when none matches.
func matchGameRow(all []gen.Game, id, name string) (string, bool) {
	slug := gameslug.Slug(strings.TrimSpace(name))
	for _, g := range all {
		if g.ID == id || g.Slug == slug {
			return g.ID, true
		}
	}
	return id, false
}

// insertGame adds a games row for a typed name. Stored rows keep their name
// and slug, so callers insert only when matchGameRow found none.
func (s *server) insertGame(ctx context.Context, id, name string) error {
	name = strings.TrimSpace(name)
	return s.d.Q.UpsertGame(ctx, gen.UpsertGameParams{ID: id, Name: name, Slug: gameslug.Slug(name)})
}

func (s *server) handleGamesAdd(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if plat, slug, isLink := parseCategoryLink(in.Name); isLink {
		name, ok := s.categoryName(w, r, plat, slug)
		if !ok {
			return
		}
		in.Name = name
	}
	id, ok := gameRowID(in.Name)
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	all, err := s.d.Q.ListAllGames(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	id, exists := matchGameRow(all, id, in.Name)
	chosen, err := s.d.Chosen.List(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	ids := make([]string, 0, len(chosen)+1)
	for i, c := range chosen {
		if c.ID == id {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "conflict", "priority": i + 1})
			return
		}
		ids = append(ids, c.ID)
	}
	if !exists {
		if err := s.insertGame(r.Context(), id, in.Name); err != nil {
			writeErr(w, http.StatusInternalServerError, "internal")
			return
		}
	}
	if err := s.d.Chosen.Set(r.Context(), append(ids, id)); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	v, err := s.gamesView(r)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	s.gamesChanged()
	writeJSON(w, http.StatusCreated, v.Games[len(v.Games)-1])
}

func (s *server) handleGamesReorder(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []string `json:"ids"`
	}
	if !readJSON(w, r, &in) || !s.validGameIDs(w, r, in.IDs) {
		return
	}
	if err := s.d.Chosen.Set(r.Context(), in.IDs); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	s.gamesChanged()
	writeJSON(w, http.StatusOK, map[string]int{"applies_in_s": int(s.d.GamesSettle.Round(time.Second) / time.Second)})
}

// handleGamesScan asks every runner to rescan campaigns now.
func (s *server) handleGamesScan(w http.ResponseWriter, r *http.Request) {
	s.d.Pool.RescanAll()
	w.WriteHeader(http.StatusAccepted)
}

// validGameIDs writes 400 and returns false when ids is missing or names a
// game that is not in the games table.
func (s *server) validGameIDs(w http.ResponseWriter, r *http.Request, ids []string) bool {
	if ids == nil {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return false
	}
	all, err := s.d.Q.ListAllGames(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return false
	}
	known := make(map[string]bool, len(all))
	for _, g := range all {
		known[g.ID] = true
	}
	for _, id := range ids {
		if !known[id] {
			writeErr(w, http.StatusBadRequest, "bad_request")
			return false
		}
	}
	return true
}

func (s *server) handleGamesSearch(w http.ResponseWriter, r *http.Request) {
	out := []gameHitJSON{}
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	if q == "" {
		writeJSON(w, http.StatusOK, out)
		return
	}
	all, err := s.d.Q.ListAllGames(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	chosen, err := s.d.Chosen.List(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	prio := make(map[string]int, len(chosen))
	for i, c := range chosen {
		prio[c.ID] = i + 1
	}
	have := make(map[string]bool, len(all))
	for _, g := range all {
		have[g.Slug] = true
		if len(out) == maxGameSearch || !strings.Contains(strings.ToLower(g.Name), q) {
			continue
		}
		hit := gameHitJSON{ID: g.ID, Name: g.Name, BoxArtURL: storedArt(g.Name, g.TwitchGameID, g.KickImageUrl)}
		if p, ok := prio[g.ID]; ok {
			hit.Chosen, hit.Priority = true, &p
		}
		out = append(out, hit)
	}
	writeJSON(w, http.StatusOK, s.discoverHits(out, q, have))
}

// discoverHits appends to out, up to maxGameSearch, the games in the cached
// Discover catalog whose name contains q and whose slug is not in have.
// They carry no id: adding one inserts its games row. The search never
// fetches the catalog, so typing does not wait on the platforms.
func (s *server) discoverHits(out []gameHitJSON, q string, have map[string]bool) []gameHitJSON {
	if len(out) == maxGameSearch || s.d.Discover == nil {
		return out
	}
	snap, ok := s.d.Discover.Cached()
	if !ok {
		return out
	}
	twitchArt := twitchArtBySlug(snap)
	for _, p := range slices.Sorted(maps.Keys(snap.Results)) {
		for _, c := range snap.Results[p].Campaigns {
			slug := gameslug.Slug(c.Game)
			if slug == "" || have[slug] || !strings.Contains(strings.ToLower(c.Game), q) {
				continue
			}
			have[slug] = true
			out = append(out, gameHitJSON{Name: c.Game, BoxArtURL: campaignBoxArt(c, twitchArt)})
			if len(out) == maxGameSearch {
				return out
			}
		}
	}
	return out
}
