package api

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/grubdrops/grubdrops/internal/authcheck"
	"github.com/grubdrops/grubdrops/internal/platform"
	"github.com/grubdrops/grubdrops/internal/runner"
	"github.com/grubdrops/grubdrops/internal/store"
	"github.com/grubdrops/grubdrops/internal/store/gen"
)

func (s *server) routesAccounts(r chi.Router) {
	r.Get("/accounts", s.listAccounts)
	r.Post("/accounts", s.createAccount)
	r.Put("/accounts/order", s.putAccountsOrder)
	r.Patch("/accounts/{id}", s.renameAccount)
	r.Delete("/accounts/{id}", s.deleteAccount)
	r.Put("/accounts/{id}/enabled", s.setAccountEnabled)
	r.Put("/accounts/{id}/skip-sleep", s.setAccountSkipSleep)
	r.Put("/accounts/{id}/streaks-over-drops", s.setAccountStreaksOverDrops)
	r.Put("/accounts/{id}/points-mode", s.setAccountPointsMode)
	r.Post("/accounts/{id}/twitch/device", s.twitchDeviceStart)
	r.Get("/accounts/{id}/twitch/device", s.twitchDeviceStatus)
	r.Post("/accounts/{id}/kick/session", s.kickSession)
	r.Post("/accounts/{id}/recheck-links", s.postAccountRecheckLinks)
	r.Post("/accounts/{id}/check-login", s.postAccountCheckLogin)
	r.Post("/accounts/{id}/restart", s.postAccountRestart)
	r.Get("/accounts/{id}/games", s.getAccountGames)
	r.Put("/accounts/{id}/games", s.putAccountGames)
	r.Get("/accounts/{id}/blocked-channels", s.getBlockedChannels)
	r.Post("/accounts/{id}/blocked-channels", s.postBlockedChannel)
	r.Delete("/accounts/{id}/blocked-channels/{channel}", s.deleteBlockedChannel)
	r.Get("/login/twitch/android", s.twitchAndroidURL)
	r.Post("/login/twitch/android", s.twitchAndroidLogin)
}

type accountAuthJSON struct {
	OK        bool    `json:"ok"`
	Detail    string  `json:"detail"`
	CheckedAt *string `json:"checked_at"` // RFC 3339, null when unknown
}

type accountJSON struct {
	ID           string  `json:"id"`
	Platform     string  `json:"platform"`
	Name         string  `json:"name"`          // custom name, else the platform name
	PlatformName string  `json:"platform_name"` // the platform login
	AvatarURL    string  `json:"avatar_url"`
	State        string  `json:"state"`
	NeedsLogin   bool    `json:"needs_login"`
	Enabled      bool    `json:"enabled"`     // false: paused, the runner idles
	ListID       *string `json:"list_id"`     // the named list it mines, null = the shared list
	GameCount    int     `json:"game_count"`  // games it mines: its list minus its skips plus its extras
	SkipCount    int     `json:"skip_count"`  // its skips that are on its list
	ExtraCount   int     `json:"extra_count"` // its extra games that are not on its list
	SkipSleep    bool    `json:"skip_sleep"`  // true: ignores the sleep window
	PointsMode   string  `json:"points_mode"` // off, drops_points or points_only
	// StreaksOverDrops is default (the global setting), on or off: on lets
	// a Twitch drop watch leave for a Points watch channel owed its watch
	// streak, then come back.
	StreaksOverDrops string           `json:"streaks_over_drops"`
	Auth             *accountAuthJSON `json:"auth"` // null until a check has run
}

// checkedAt is nil when no check has run.
func checkedAt(sec int64) *string {
	if sec == 0 {
		return nil
	}
	return rfc3339(time.Unix(sec, 0))
}

func genAccountID() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return "acc_" + hex.EncodeToString(b[:])
}

func (s *server) listAccounts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	accs, err := s.d.Q.ListAllAccounts(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	states := map[string]string{}
	if s.d.Pool != nil {
		for _, sn := range s.d.Pool.Snapshots() {
			states[sn.AccountID] = string(sn.State)
		}
	}
	var counts map[string]store.GameCount
	if s.d.Lists != nil {
		if counts, err = s.d.Lists.Counts(ctx, accs); err != nil {
			slog.Warn("accounts: game counts failed", "kind", "error", "err", err)
		}
	}
	out := make([]accountJSON, 0, len(accs))
	for _, a := range accs {
		state := states[a.ID]
		if state == "" {
			state = string(runner.StateIdle)
		}
		_, hasSession, err := s.d.Sessions.Get(ctx, a.ID)
		if err != nil {
			slog.Warn("accounts: session lookup failed", "kind", "error", "account", a.ID, "err", err)
		}
		item := accountJSON{
			ID: a.ID, Platform: a.Platform, Name: store.AccountName(a), PlatformName: a.DisplayName,
			AvatarURL:  avatarSrc(a.Platform, a.AvatarUrl),
			State:      state,
			NeedsLogin: state == string(runner.StateNeedsLogin) || !hasSession,
			Enabled:    a.Enabled != 0,
			ListID:     listIDPtr(a.ListID),
			SkipSleep:  a.SkipSleep != 0,
			PointsMode: a.PointsMode,

			StreaksOverDrops: a.StreaksOverDrops,
		}
		if c, ok := counts[a.ID]; ok {
			item.GameCount, item.SkipCount, item.ExtraCount = c.Games, c.Skips, c.Extras
		}
		if res, ok := authcheck.Load(ctx, s.d.Q, a.ID); ok {
			item.Auth = &accountAuthJSON{OK: res.OK, Detail: res.Msg, CheckedAt: checkedAt(res.CheckedAt)}
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) createAccount(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Platform string `json:"platform"`
		Name     string `json:"name"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	name := strings.TrimSpace(body.Name)
	switch body.Platform {
	case "twitch":
		if name == "" {
			name = "Twitch account"
		}
	case "kick":
		if name == "" {
			name = "Kick account"
		}
	default:
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	id := genAccountID()
	now := time.Now().Unix()
	// A Kick account starts on Drops + points, as Kick accounts always ran
	// before they had a points mode: its Points watch channels fill idle
	// time. Set in the insert, so a failure cannot leave a row on `off`.
	mode := ""
	if body.Platform == "kick" {
		mode = string(platform.PointsDropsPoints)
	}
	if _, err := s.d.Q.CreateAccount(r.Context(), gen.CreateAccountParams{
		ID: id, Platform: body.Platform, DisplayName: name,
		Status: "idle", FingerprintJson: "{}", Enabled: 1,
		CreatedAt: now, UpdatedAt: now, PointsMode: mode,
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	s.accountChanged(id)
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

func (s *server) renameAccount(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		Name string `json:"name"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	// Empty clears the custom name: the account shows its platform name again.
	custom := strings.TrimSpace(body.Name)
	if utf8.RuneCountInString(custom) > store.AccountNameMax {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	acc, ok := s.account(w, r, id)
	if !ok {
		return
	}
	if err := s.d.Q.UpdateAccountCustomName(r.Context(), gen.UpdateAccountCustomNameParams{
		CustomName: custom, UpdatedAt: time.Now().Unix(), ID: id,
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	acc.CustomName = custom
	if s.d.AccountRenamed != nil {
		s.d.AccountRenamed(id, store.AccountName(acc))
	}
	// Not accountChanged: a rename must not reload the runner, only tell clients.
	if s.d.Hub != nil {
		s.d.Hub.Publish(Event{Name: EventAccounts, Data: struct{}{}})
	}
	w.WriteHeader(http.StatusNoContent)
}

// putAccountsOrder sets the display order of every account. ids must list each
// account exactly once; anything unknown, repeated or missing is a 400. Runners
// are not reloaded: mining stays parallel, the order only shapes lists.
func (s *server) putAccountsOrder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []string `json:"ids"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	ctx := r.Context()
	accts, err := s.d.Q.ListAllAccounts(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	if body.IDs == nil || len(body.IDs) != len(accts) {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	known := make(map[string]bool, len(accts))
	for _, a := range accts {
		known[a.ID] = true
	}
	for _, id := range body.IDs {
		if !known[id] {
			writeErr(w, http.StatusBadRequest, "bad_request")
			return
		}
		delete(known, id) // a repeat finds it gone
	}
	tx, err := s.d.DB.BeginTx(ctx, nil)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	defer tx.Rollback() //nolint:errcheck // no-op once Commit succeeds
	qtx := s.d.Q.WithTx(tx)
	for i, id := range body.IDs {
		if err := qtx.SetAccountSortOrder(ctx, gen.SetAccountSortOrderParams{SortOrder: int64(i + 1), ID: id}); err != nil {
			writeErr(w, http.StatusInternalServerError, "internal")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	if s.d.Hub != nil {
		s.d.Hub.Publish(Event{Name: EventAccounts, Data: struct{}{}})
	}
	w.WriteHeader(http.StatusNoContent)
}

// setAccountEnabled pauses or resumes mining for one account. The runner is
// rebuilt from the row, so a paused account idles and a resumed one mines.
func (s *server) setAccountEnabled(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Enabled == nil {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	acc, ok := s.account(w, r, id)
	if !ok {
		return
	}
	var v int64
	if *body.Enabled {
		v = 1
	}
	if err := s.d.Q.SetAccountEnabled(r.Context(), gen.SetAccountEnabledParams{
		Enabled: v, UpdatedAt: time.Now().Unix(), ID: id,
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	s.accountChanged(id)
	if acc.Enabled == 0 && v == 1 {
		s.rerunSkippedCanary(r.Context(), acc.Platform)
	}
	w.WriteHeader(http.StatusNoContent)
}

// setAccountSkipSleep turns the account's sleep window bypass on or off. The
// runner reads it live, so the change applies at once without stopping a
// watch the window does not stop.
func (s *server) setAccountSkipSleep(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		SkipSleep *bool `json:"skip_sleep"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.SkipSleep == nil {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	if _, ok := s.account(w, r, id); !ok {
		return
	}
	var v int64
	if *body.SkipSleep {
		v = 1
	}
	if err := s.d.Q.SetAccountSkipSleep(r.Context(), gen.SetAccountSkipSleepParams{
		SkipSleep: v, UpdatedAt: time.Now().Unix(), ID: id,
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	s.accountSettingsChanged(id)
	w.WriteHeader(http.StatusNoContent)
}

// setAccountStreaksOverDrops sets the account's Streaks over drops to
// default (follow the global setting), on or off. The runner reads it live:
// a drop watch looks at its next tick, and a streak watch already running
// ends as usual.
func (s *server) setAccountStreaksOverDrops(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		StreaksOverDrops *string `json:"streaks_over_drops"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.StreaksOverDrops == nil || !store.ValidStreaksMode(*body.StreaksOverDrops) {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	if _, ok := s.account(w, r, id); !ok {
		return
	}
	if err := s.d.Q.SetAccountStreaksOverDrops(r.Context(), gen.SetAccountStreaksOverDropsParams{
		StreaksOverDrops: *body.StreaksOverDrops, UpdatedAt: time.Now().Unix(), ID: id,
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	s.accountSettingsChanged(id)
	w.WriteHeader(http.StatusNoContent)
}

// setAccountPointsMode sets how the account treats channel points: off (no
// Force watch, no points requests), drops_points or points_only (no drops,
// only the Force watch channels). The runner reads it live: points claims
// start or stop on the current watch, a force watch ends when points turn
// off, points only ends a drop watch, leaving it lets a drop win at once,
// and an idle account may pick a force channel once points turn on. Twitch
// and Kick: an account on another platform gets 400
// points_unsupported_platform (see platform.EffectivePointsMode).
func (s *server) setAccountPointsMode(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		PointsMode *string `json:"points_mode"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.PointsMode == nil || !platform.PointsMode(*body.PointsMode).Valid() {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	mode := platform.PointsMode(*body.PointsMode)
	acc, ok := s.account(w, r, id)
	if !ok {
		return
	}
	if !platform.PointsSupported(acc.Platform) {
		writeErr(w, http.StatusBadRequest, "points_unsupported_platform")
		return
	}
	if err := s.d.Q.SetAccountPointsMode(r.Context(), gen.SetAccountPointsModeParams{
		PointsMode: string(mode), UpdatedAt: time.Now().Unix(), ID: id,
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	s.accountSettingsChanged(id)
	w.WriteHeader(http.StatusNoContent)
}

// getBlockedChannels lists the account's blocked channels, sorted. The
// runner never picks one for a campaign watch.
func (s *server) getBlockedChannels(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if _, ok := s.account(w, r, id); !ok {
		return
	}
	list, err := s.d.Q.ListBlockedChannels(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	if list == nil {
		list = []string{}
	}
	writeJSON(w, http.StatusOK, list)
}

// postBlockedChannel blocks a channel for the account. A watch on it
// switches away at once.
func (s *server) postBlockedChannel(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		Channel string `json:"channel"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	body.Channel = strings.TrimSpace(body.Channel)
	if body.Channel == "" {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	if _, ok := s.account(w, r, id); !ok {
		return
	}
	if err := s.d.Q.AddBlockedChannel(r.Context(), gen.AddBlockedChannelParams{
		AccountID: id, Channel: body.Channel, CreatedAt: time.Now().Unix(),
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	s.accountSettingsChanged(id)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) deleteBlockedChannel(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if _, ok := s.account(w, r, id); !ok {
		return
	}
	if err := s.d.Q.RemoveBlockedChannel(r.Context(), gen.RemoveBlockedChannelParams{
		AccountID: id, Channel: chi.URLParam(r, "channel"),
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	s.accountSettingsChanged(id)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) deleteAccount(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if _, ok := s.account(w, r, id); !ok {
		return
	}
	s.cancelTwitchFlow(id)
	if err := s.purgeAccount(r.Context(), id); err != nil {
		slog.Error("account purge failed", "kind", "error", "account", id, "err", err)
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	if s.d.AccountRemoved != nil {
		s.d.AccountRemoved(id)
	}
	w.WriteHeader(http.StatusNoContent)
}

// account loads an account or writes 404.
func (s *server) account(w http.ResponseWriter, r *http.Request, id string) (gen.Account, bool) {
	acc, err := s.d.Q.GetAccount(r.Context(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, "not_found")
		} else {
			writeErr(w, http.StatusInternalServerError, "internal")
		}
		return gen.Account{}, false
	}
	return acc, true
}

// accountGamesJSON is the list an account mines, null for the shared list,
// the game ids on it the account skips, and its extra games in rank order. A
// request names an extra by id, or by name alone as a list's games do.
type accountGamesJSON struct {
	ListID *string        `json:"list_id"`
	Skip   []string       `json:"skip"`
	Extra  []listGameJSON `json:"extra"`
}

// listIDPtr is a nullable list id as JSON: nil for the shared list.
func listIDPtr(id sql.NullString) *string {
	if !id.Valid {
		return nil
	}
	return &id.String
}

func (s *server) getAccountGames(w http.ResponseWriter, r *http.Request) {
	if s.d.Lists == nil {
		writeErr(w, http.StatusServiceUnavailable, "unavailable")
		return
	}
	a, ok := s.account(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	skip, err := s.d.Lists.Skips(r.Context(), a)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	extra, err := s.d.Lists.Extras(r.Context(), a.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusOK, accountGamesJSON{ListID: listIDPtr(a.ListID), Skip: skip, Extra: extraView(extra)})
}

// extraView is games as list game JSON; never nil.
func extraView(games []store.ChosenGame) []listGameJSON {
	out := make([]listGameJSON, 0, len(games))
	for _, g := range games {
		out = append(out, listGameJSON{ID: g.ID, Name: g.Name})
	}
	return out
}

// maxAccountSkips caps one account's skips; maxAccountExtras its extra games.
const (
	maxAccountSkips  = 100
	maxAccountExtras = 100
)

// putAccountGames puts the account on a named list, or the shared list for
// a null list_id, and replaces its skips. Skips of games not on that list are
// dropped. A missing extra keeps its extra games, a given one replaces them; an
// extra with an unknown id is refused, one with only a name finds or adds the game. The runner rebuilds with the new games.
func (s *server) putAccountGames(w http.ResponseWriter, r *http.Request) {
	if s.d.Lists == nil {
		writeErr(w, http.StatusServiceUnavailable, "unavailable")
		return
	}
	var in accountGamesJSON
	if !readJSON(w, r, &in) {
		return
	}
	a, ok := s.account(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	if len(in.Skip) > maxAccountSkips || len(in.Extra) > maxAccountExtras {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	var extra []string // nil: keep the account's extras
	if in.Extra != nil {
		if extra, ok = s.resolveListGames(r.Context(), w, in.Extra); !ok {
			return
		}
	}
	var listID sql.NullString
	if in.ListID != nil {
		listID = sql.NullString{String: *in.ListID, Valid: true}
	}
	kept, err := s.d.Lists.SetAccount(r.Context(), a.ID, listID, in.Skip, extra)
	if errors.Is(err, store.ErrNoList) {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	saved, err := s.d.Lists.Extras(r.Context(), a.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	s.accountChanged(a.ID)
	if s.d.Hub != nil {
		s.d.Hub.Publish(Event{Name: EventAccounts, Data: struct{}{}})
	}
	writeJSON(w, http.StatusOK, accountGamesJSON{ListID: listIDPtr(listID), Skip: kept, Extra: extraView(saved)})
}

// postAccountCheckLogin runs the account's auth probe now and returns the result.
func (s *server) postAccountCheckLogin(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if _, ok := s.account(w, r, id); !ok {
		return
	}
	if s.d.CheckLogin == nil {
		writeErr(w, http.StatusServiceUnavailable, "unavailable")
		return
	}
	res, err := s.d.CheckLogin(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	if s.d.Hub != nil {
		s.d.Hub.Publish(Event{Name: EventAccounts, Data: struct{}{}})
	}
	writeJSON(w, http.StatusOK, accountAuthJSON{OK: res.OK, Detail: res.Msg, CheckedAt: checkedAt(res.CheckedAt)})
}

// postAccountRestart rebuilds the account's runner from its stored row.
func (s *server) postAccountRestart(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if _, ok := s.account(w, r, id); !ok {
		return
	}
	s.accountChanged(id)
	w.WriteHeader(http.StatusNoContent)
}

// How a change reaches an account's runner. A rebuild stops the watch and
// starts a new runner, so it is kept for changes the runner cannot take live.
//
//	change                         applies   why
//	create account                 rebuild   no runner yet
//	pause / resume                 rebuild   a paused account has no runner
//	login (Twitch, Kick, paste)    rebuild   the session is baked into the runner
//	account game list, skips       rebuild   the game list is baked into the
//	                                         runner and its backend session
//	Restart                        rebuild   asked for
//	remove account                 remove    the runner goes
//	rename, account order          none      display only
//	skip sleep                     live      SleepUntil reads it; the sleep gate
//	                                         stops a watch only inside the window
//	channel points                 live      points claims start or stop on the
//	                                         watch; Force watch ends when off;
//	                                         points only ends a drop watch,
//	                                         leaving it rechecks for a drop; a
//	                                         no_games runner is rebuilt (roster)
//	mark collected                 live      the watched drop: re-pick at once;
//	                                         any other: rescan, the watch stays
//	mark uncollected               live      skip forgotten, rescan
//	sleep window, timezone         live      Pool.SettingsChangedAll: sleep gate
//	follow raids                   live      Pool.SettingsChangedAll: each watch
//	                                         subscribes to or drops its raids
//	priority mode, scan pace       rescan    Pool.RescanAll: a drop watch stays
//	                                         unless preempt switches; a Force
//	                                         watch ends only for a watchable drop
//	global games list              rebuild   after a 10 s settle (roster)
//	named list games, list delete  rebuild   its accounts, after a 10 s settle
//	                                         (roster)
//	force watch list               live      Pool.ForceListChanged (roster)
func (s *server) accountChanged(id string) {
	if s.d.AccountChanged != nil {
		s.d.AccountChanged(id)
	}
}

// accountSettingsChanged applies a saved live account setting (skip sleep,
// points mode) to the running runner.
func (s *server) accountSettingsChanged(id string) {
	if s.d.AccountSettingsChanged != nil {
		s.d.AccountSettingsChanged(id)
	}
}

// rootCtx is the long-lived context background login work runs on.
func (s *server) rootCtx() context.Context {
	if s.d.RootCtx != nil {
		return s.d.RootCtx
	}
	return context.Background()
}

// purgeAccount hard-deletes an account and every row that belongs to it in
// one transaction. Children are deleted explicitly so the purge does not rely
// on the foreign_keys pragma. claim_log and watch_minutes carry no account FK
// and are kept: history outlives the account.
func (s *server) purgeAccount(ctx context.Context, id string) error {
	tx, err := s.d.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op once Commit succeeds
	qtx := s.d.Q.WithTx(tx)

	if err := qtx.DeleteAccountSession(ctx, id); err != nil {
		return err
	}
	if err := qtx.ClearAccountSkips(ctx, id); err != nil {
		return err
	}
	if err := qtx.ClearAccountExtras(ctx, id); err != nil {
		return err
	}
	if err := qtx.ClearAccountGames(ctx, id); err != nil {
		return err
	}
	if err := qtx.DeleteAccountCampaignLinks(ctx, id); err != nil {
		return err
	}
	if err := qtx.DeleteAccountCampaignPriorities(ctx, sql.NullString{String: id, Valid: true}); err != nil {
		return err
	}
	if err := qtx.DeleteAccountProgress(ctx, id); err != nil {
		return err
	}
	if err := qtx.DeleteAccountClaims(ctx, id); err != nil {
		return err
	}
	if err := qtx.DeleteAccount(ctx, id); err != nil {
		return err
	}
	return tx.Commit()
}
