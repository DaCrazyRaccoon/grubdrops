package api

import (
	"cmp"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/grubdrops/grubdrops/internal/collect"
	"github.com/grubdrops/grubdrops/internal/discover"
	"github.com/grubdrops/grubdrops/internal/gameslug"
	"github.com/grubdrops/grubdrops/internal/platform"
	"github.com/grubdrops/grubdrops/internal/platform/twitch"
	"github.com/grubdrops/grubdrops/internal/store"
)

type discoverRewardJSON struct {
	Name     string `json:"name"`
	ImageURL string `json:"image_url"`
	Minutes  int    `json:"minutes"`
	// Type is item, badge or emote; empty when the platform does not say.
	Type string `json:"type,omitempty"`
}

type discoverCampaignJSON struct {
	ID        string               `json:"id"`
	Platform  string               `json:"platform"`
	Game      string               `json:"game"`
	BoxArtURL string               `json:"box_art_url"`
	Name      string               `json:"name"`
	StartsAt  *string              `json:"starts_at"`
	EndsAt    *string              `json:"ends_at"`
	LinkURL   string               `json:"link_url"`
	NeedsLink bool                 `json:"needs_link"`
	Upcoming  bool                 `json:"upcoming"`
	Rewards   []discoverRewardJSON `json:"rewards"`
}

// discoverPlatformJSON is one platform's outcome. Error is "" on success, else
// needs_android, timeout or failed. Count is live campaigns, Upcoming the
// ones not started yet.
type discoverPlatformJSON struct {
	OK       bool   `json:"ok"`
	Error    string `json:"error"`
	Count    int    `json:"count"`
	Upcoming int    `json:"upcoming"`
}

type discoverJSON struct {
	FetchedAt     *string                         `json:"fetched_at"`
	NextRefreshAt *string                         `json:"next_refresh_at"`
	Platforms     map[string]discoverPlatformJSON `json:"platforms"`
	Campaigns     []discoverCampaignJSON          `json:"campaigns"`
	// Upcoming lists campaigns not started yet, soonest first. Each moves to
	// Campaigns once its start passes, with no refetch.
	Upcoming []discoverCampaignJSON `json:"upcoming"`
	// Hidden lists the games the user hid from Discover, by group key. The
	// SPA filters them out; the campaigns above still include them.
	Hidden []store.HiddenGame `json:"hidden"`
}

func (s *server) routesDiscover(r chi.Router) {
	r.Get("/discover", func(w http.ResponseWriter, r *http.Request) { s.serveDiscover(w, r, false) })
	r.Post("/discover/refresh", func(w http.ResponseWriter, r *http.Request) { s.serveDiscover(w, r, true) })
	r.Post("/discover/hide", s.postDiscoverHidden(true))
	r.Post("/discover/unhide", s.postDiscoverHidden(false))
}

// maxHiddenLen bounds a hidden game's key and name, in bytes.
const maxHiddenLen = 200

// postDiscoverHidden hides a game from Discover, or with hide false shows it
// again: body {"key":"…","name":"…"}, key being the SPA's group key (the
// game slug). 204 on success; unhiding a game that is not hidden is a no-op.
func (s *server) postDiscoverHidden(hide bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Key  string `json:"key"`
			Name string `json:"name"`
		}
		if !readJSON(w, r, &body) {
			return
		}
		body.Key, body.Name = strings.TrimSpace(body.Key), strings.TrimSpace(body.Name)
		if body.Key == "" || len(body.Key) > maxHiddenLen || len(body.Name) > maxHiddenLen {
			writeErr(w, http.StatusBadRequest, "bad_request")
			return
		}
		if err := store.SetDiscoverHidden(r.Context(), s.d.Q, body.Key, cmp.Or(body.Name, body.Key), hide); err != nil {
			slog.Warn("api: save discover hidden game failed", "kind", "error", "key", body.Key, "err", err)
			writeErr(w, http.StatusInternalServerError, "internal")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *server) serveDiscover(w http.ResponseWriter, r *http.Request, refresh bool) {
	if s.d.Discover == nil {
		writeErr(w, http.StatusServiceUnavailable, "unavailable")
		return
	}
	snap := s.d.Discover.Get(r.Context(), refresh)
	out := discoverView(snap, s.d.Discover, s.chosenTwitchArt(r), time.Now())
	if hidden, err := store.ListDiscoverHidden(r.Context(), s.d.Q); err == nil {
		out.Hidden = hidden
	} else {
		slog.Warn("api: list discover hidden games failed", "kind", "error", "err", err)
	}
	writeJSON(w, http.StatusOK, out)
}

// chosenTwitchArt maps each chosen game with a known Twitch id, by
// gameslug.Slug of its name, to its id-form box art. Empty on error.
func (s *server) chosenTwitchArt(r *http.Request) map[string]string {
	out := map[string]string{}
	if s.d.Chosen == nil {
		return out
	}
	chosen, err := s.d.Chosen.List(r.Context())
	if err != nil {
		return out
	}
	for _, c := range chosen {
		if u := twitch.BoxArtURL("", c.TwitchGameID); u != "" {
			out[gameslug.Slug(c.Name)] = u
		}
	}
	return out
}

// discoverView builds the Discover body. chosenArt fills in, after the
// snapshot's own Twitch art, for games only a chosen game's id covers.
// Campaigns not started at now go to Upcoming.
func discoverView(snap discover.Snapshot, svc *discover.Service, chosenArt map[string]string, now time.Time) discoverJSON {
	out := discoverJSON{
		FetchedAt:     rfc3339(snap.FetchedAt),
		NextRefreshAt: rfc3339(svc.NextRefresh()),
		Platforms:     make(map[string]discoverPlatformJSON, len(snap.Results)),
		Campaigns:     []discoverCampaignJSON{},
		Upcoming:      []discoverCampaignJSON{},
		Hidden:        []store.HiddenGame{},
	}
	for name, res := range snap.Results {
		p := discoverPlatformJSON{OK: res.Err == nil, Error: discover.ErrCode(res.Err)}
		for _, c := range res.Campaigns {
			if campaignUpcoming(c, now) {
				p.Upcoming++
			} else {
				p.Count++
			}
		}
		out.Platforms[name] = p
	}
	art := twitchArtBySlug(snap)
	for k, u := range chosenArt {
		if art[k] == "" {
			art[k] = u
		}
	}
	for _, res := range snap.Results {
		for _, c := range res.Campaigns {
			cj := discoverCampaign(c, art)
			if campaignUpcoming(c, now) {
				cj.Upcoming = true
				out.Upcoming = append(out.Upcoming, cj)
			} else {
				out.Campaigns = append(out.Campaigns, cj)
			}
		}
	}
	sort.SliceStable(out.Campaigns, func(i, j int) bool {
		return byGame(out.Campaigns[i], out.Campaigns[j])
	})
	sort.SliceStable(out.Upcoming, func(i, j int) bool {
		a, b := out.Upcoming[i], out.Upcoming[j]
		if sa, sb := derefStr(a.StartsAt), derefStr(b.StartsAt); sa != sb {
			return sa < sb
		}
		return byGame(a, b)
	})
	return out
}

// byGame orders campaigns by game, then platform, then id.
func byGame(a, b discoverCampaignJSON) bool {
	if ga, gb := strings.ToLower(a.Game), strings.ToLower(b.Game); ga != gb {
		return ga < gb
	}
	if a.Platform != b.Platform {
		return a.Platform < b.Platform
	}
	return a.ID < b.ID
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// campaignUpcoming reports whether c has not started at now. The start time
// decides, so a cached catalog turns a campaign live on time; with no start
// time the platform's status does.
func campaignUpcoming(c platform.Campaign, now time.Time) bool {
	if !c.StartsAt.IsZero() {
		return c.StartsAt.After(now)
	}
	return c.Status == "upcoming"
}

// twitchArtBySlug maps each Twitch game in snap, by gameslug.Slug of its
// name, to its box art, so a Kick campaign without a category image can
// borrow the art of the same game.
func twitchArtBySlug(snap discover.Snapshot) map[string]string {
	out := map[string]string{}
	for _, c := range snap.Results["twitch"].Campaigns {
		k := gameslug.Slug(c.Game)
		if k == "" || out[k] != "" {
			continue
		}
		if u := twitch.BoxArtURL(c.BoxArtURL, c.GameID); u != "" {
			out[k] = u
		}
	}
	return out
}

// campaignBoxArt is the image the SPA loads for a campaign's game. Twitch:
// the GQL game.boxArtURL, then the IGDB id form. Kick: the category image
// through the /api/img/kick proxy, then the same game's Twitch art in this
// snapshot or from its chosen game's Twitch id. Both end with the name-keyed Twitch URL, which only older games
// answer.
func campaignBoxArt(c platform.Campaign, twitchArt map[string]string) string {
	switch c.Platform {
	case "twitch":
		if u := twitch.BoxArtURL(c.BoxArtURL, c.GameID); u != "" {
			return u
		}
	case "kick":
		if u := rewardImage("kick", c.BoxArtURL); u != "" {
			return u
		}
		if u := twitchArt[gameslug.Slug(c.Game)]; u != "" {
			return u
		}
	}
	return twitch.BoxArtByName(c.Game)
}

// campaignNeedsLink reports whether the account must link an external
// account before claiming. Kick sends a connect URL only for campaigns that
// need one. Twitch leaves self.isAccountConnected false on many campaigns
// that need no link, with an empty or twitch.tv accountLinkURL; only a
// publisher link page means a link is required.
func campaignNeedsLink(c platform.Campaign, link string) bool {
	if link == "" {
		return false
	}
	if c.Platform == "twitch" {
		return platform.TwitchNeedsLink(c)
	}
	return true
}

func discoverCampaign(c platform.Campaign, twitchArt map[string]string) discoverCampaignJSON {
	link := collect.SafeLinkURL(c.AccountLinkURL)
	needs := campaignNeedsLink(c, link)
	cj := discoverCampaignJSON{
		ID: c.ID, Platform: c.Platform, Game: c.Game, Name: c.Name,
		BoxArtURL: campaignBoxArt(c, twitchArt),
		StartsAt:  rfc3339(c.StartsAt), EndsAt: rfc3339(c.EndsAt),
		LinkURL: link, NeedsLink: needs, Rewards: []discoverRewardJSON{},
	}
	seen := map[discoverRewardJSON]bool{}
	for _, b := range c.Benefits {
		rw := discoverRewardJSON{Name: b.Name, ImageURL: rewardImage(c.Platform, b.ImageURL), Minutes: b.RequiredMinutes, Type: b.Type}
		if seen[rw] {
			continue
		}
		seen[rw] = true
		cj.Rewards = append(cj.Rewards, rw)
	}
	sort.SliceStable(cj.Rewards, func(i, j int) bool { return fewerMinutes(cj.Rewards[i].Minutes, cj.Rewards[j].Minutes) })
	return cj
}

// fewerMinutes orders drops by required watch minutes, shortest first. Drops
// with no watch time go last.
func fewerMinutes(a, b int) bool {
	if (a <= 0) != (b <= 0) {
		return b <= 0
	}
	return a < b
}

// rewardImage is the URL the SPA loads: Kick goes through the /api/img/kick
// proxy, other platforms use the CDN URL when it is http(s).
func rewardImage(platformName, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if platformName == "kick" {
		return "/api/img/kick?u=" + url.QueryEscape(raw)
	}
	return collect.SafeLinkURL(raw)
}
