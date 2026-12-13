package api

import (
	"context"
	"net/http"
	"sort"

	"github.com/go-chi/chi/v5"

	"github.com/grubdrops/grubdrops/internal/collect"
	"github.com/grubdrops/grubdrops/internal/store"
)

type campaignCellJSON struct {
	AccountID   string  `json:"account_id"`
	AccountName string  `json:"account_name"`
	Platform    string  `json:"platform"`
	State       string  `json:"state"`
	Reason      string  `json:"reason"`
	Minutes     int     `json:"minutes"`
	ClaimedAt   *string `json:"claimed_at"`
	// OpensAt: when a cooldown day opens, null when not cooling down or
	// the platform gave no time.
	OpensAt *string `json:"opens_at"`
	// Queued: the drop is in the account's runner plan (current, Up next
	// or Blocked), so POST /api/claims accepts it.
	Queued bool `json:"queued"`
}

type campaignDropJSON struct {
	ID              string             `json:"id"`
	Name            string             `json:"name"`
	ImageURL        string             `json:"image_url"`
	RequiredMinutes int                `json:"required_minutes"`
	Day             int                `json:"day,omitempty"`
	Days            int                `json:"days,omitempty"`
	Accounts        []campaignCellJSON `json:"accounts"`
}

type campaignDetailJSON struct {
	ID        string             `json:"id"`
	Platform  string             `json:"platform"`
	Game      string             `json:"game"`
	Name      string             `json:"name"`
	BoxArtURL string             `json:"box_art_url"`
	StartsAt  *string            `json:"starts_at"`
	EndsAt    *string            `json:"ends_at"`
	Live      bool               `json:"live"`
	LinkURL   string             `json:"link_url"`
	Drops     []campaignDropJSON `json:"drops"`
}

func (s *server) routesCampaigns(r chi.Router) {
	r.Get("/campaigns/{platform}/{id}", s.getCampaign)
}

// getCampaign shows one campaign with every drop and each account's state on
// it. The board's latest scans supply the live view; the claim log marks
// claims and stands in alone once no scan sees the campaign.
func (s *server) getCampaign(w http.ResponseWriter, r *http.Request) {
	pf, id := chi.URLParam(r, "platform"), chi.URLParam(r, "id")
	if pf != "twitch" && pf != "kick" {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	ctx := r.Context()
	var claims []store.ClaimEntry
	if s.d.Claims != nil {
		c, err := s.d.Claims.ForCampaign(ctx, pf, id)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "internal")
			return
		}
		claims = c
	}
	var (
		detail collect.CampaignDetail
		live   bool
	)
	if s.d.Board != nil {
		detail, live = s.d.Board.Campaign(pf, id)
	}
	// Accounts that don't list the game scan it as a shell row with no drops;
	// the Discover catalog has them.
	if len(detail.Drops) == 0 && len(claims) == 0 {
		if out, ok := s.catalogCampaign(ctx, pf, id); ok {
			writeJSON(w, http.StatusOK, out)
			return
		}
	}
	if !live && len(claims) == 0 {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	accts, err := s.d.Q.ListAllAccounts(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	names := make(map[string]string, len(accts))
	platforms := make(map[string]string, len(accts))
	for _, a := range accts {
		names[a.ID] = store.AccountName(a)
		platforms[a.ID] = a.Platform
	}

	out := campaignDetailJSON{ID: id, Platform: pf, Live: live, Drops: []campaignDropJSON{}}
	if live {
		c := detail.Campaign
		c.Platform = pf
		out.Game, out.Name = c.Game, c.Name
		out.BoxArtURL = campaignBoxArt(c, nil)
		out.StartsAt, out.EndsAt = rfc3339(c.StartsAt), rfc3339(c.EndsAt)
		out.LinkURL = detail.LinkURL
	} else {
		first := claims[0]
		out.Game, out.Name = first.Game, first.CampaignName
		out.BoxArtURL = boxArtURL(first.Game, "")
	}

	planned := plannedDrops(s.d.Pool)
	idx := map[string]int{}
	for _, d := range detail.Drops {
		dj := campaignDropJSON{ID: d.ID, Name: d.Name, ImageURL: d.ImageURL, RequiredMinutes: d.RequiredMinutes, Day: d.Day, Days: d.Days, Accounts: []campaignCellJSON{}}
		for _, c := range d.Cells {
			dj.Accounts = append(dj.Accounts, campaignCellJSON{
				AccountID: c.AccountID, Platform: c.Platform, State: c.State, Reason: c.Reason, Minutes: c.Minutes,
				OpensAt: rfc3339(c.OpensAt), Queued: planned[c.AccountID][d.ID],
			})
		}
		idx[d.ID] = len(out.Drops)
		out.Drops = append(out.Drops, dj)
	}
	// Claims override the board: a logged claim is final.
	for _, e := range claims {
		i, ok := idx[e.BenefitID]
		if !ok {
			i = len(out.Drops)
			idx[e.BenefitID] = i
			out.Drops = append(out.Drops, campaignDropJSON{
				ID: e.BenefitID, Name: e.BenefitName, ImageURL: e.ImageURL, Accounts: []campaignCellJSON{},
			})
		}
		d := &out.Drops[i]
		if d.Name == "" {
			d.Name = e.BenefitName
		}
		if d.ImageURL == "" {
			d.ImageURL = e.ImageURL
		}
		cell := -1
		for j := range d.Accounts {
			if d.Accounts[j].AccountID == e.AccountID {
				cell = j
				break
			}
		}
		if cell < 0 {
			cell = len(d.Accounts)
			d.Accounts = append(d.Accounts, campaignCellJSON{AccountID: e.AccountID, Platform: e.Platform})
		}
		c := &d.Accounts[cell]
		c.State, c.Reason, c.Queued, c.OpensAt = collect.StateClaimed, "", false, nil
		if c.Minutes < d.RequiredMinutes {
			c.Minutes = d.RequiredMinutes
		}
		c.ClaimedAt = rfc3339(e.ClaimedAt)
	}
	// Shortest drop first; a daily chest group keeps its day order.
	sort.SliceStable(out.Drops, func(i, j int) bool {
		a, b := out.Drops[i], out.Drops[j]
		if a.Day > 0 && b.Day > 0 {
			return a.Day < b.Day
		}
		return fewerMinutes(a.RequiredMinutes, b.RequiredMinutes)
	})

	// Accounts no longer in the store are dropped. Images go through the same
	// rewrite as Discover, so Kick art loads via the proxy.
	for i := range out.Drops {
		out.Drops[i].ImageURL = rewardImage(pf, out.Drops[i].ImageURL)
		kept := out.Drops[i].Accounts[:0]
		for _, c := range out.Drops[i].Accounts {
			name, ok := names[c.AccountID]
			if !ok {
				continue
			}
			c.AccountName = name
			if p := platforms[c.AccountID]; p != "" {
				c.Platform = p
			}
			kept = append(kept, c)
		}
		sort.SliceStable(kept, func(x, y int) bool {
			if kept[x].AccountName != kept[y].AccountName {
				return kept[x].AccountName < kept[y].AccountName
			}
			return kept[x].AccountID < kept[y].AccountID
		})
		out.Drops[i].Accounts = kept
	}
	writeJSON(w, http.StatusOK, out)
}

// catalogCampaign shows a campaign from the cached Discover catalog, for one
// no account scan has drops for. Drops carry no account progress. Live is true so the
// drawer treats it as a running campaign rather than a claim-log rebuild.
func (s *server) catalogCampaign(ctx context.Context, pf, id string) (campaignDetailJSON, bool) {
	if s.d.Discover == nil {
		return campaignDetailJSON{}, false
	}
	snap := s.d.Discover.Get(ctx, false)
	for _, c := range snap.Results[pf].Campaigns {
		if c.ID != id {
			continue
		}
		out := campaignDetailJSON{
			ID: id, Platform: pf, Game: c.Game, Name: c.Name, Live: true,
			BoxArtURL: campaignBoxArt(c, twitchArtBySlug(snap)),
			StartsAt:  rfc3339(c.StartsAt), EndsAt: rfc3339(c.EndsAt),
			LinkURL: collect.SafeLinkURL(c.AccountLinkURL), Drops: []campaignDropJSON{},
		}
		seen := map[string]bool{}
		for _, b := range c.Benefits {
			if seen[b.ID] {
				continue
			}
			seen[b.ID] = true
			d := campaignDropJSON{ID: b.ID, Name: b.Name, ImageURL: rewardImage(pf, b.ImageURL), RequiredMinutes: b.RequiredMinutes, Accounts: []campaignCellJSON{}}
			if b.Repeat != nil {
				d.Day, d.Days = b.Repeat.Day, b.Repeat.Days
			}
			out.Drops = append(out.Drops, d)
		}
		sort.SliceStable(out.Drops, func(i, j int) bool {
			a, b := out.Drops[i], out.Drops[j]
			if a.Day > 0 && b.Day > 0 {
				return a.Day < b.Day
			}
			return fewerMinutes(a.RequiredMinutes, b.RequiredMinutes)
		})
		return out, true
	}
	return campaignDetailJSON{}, false
}

// plannedDrops maps account ID to the benefit IDs in that account's runner
// plan: the drop it mines, Up next and Blocked. A nil pool plans nothing.
func plannedDrops(p RunnerPool) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	if p == nil {
		return out
	}
	for _, sn := range p.Snapshots() {
		m := out[sn.AccountID]
		if m == nil {
			m = map[string]bool{}
			out[sn.AccountID] = m
		}
		if sn.Current != nil {
			m[sn.Current.Benefit.ID] = true
		}
		for _, t := range sn.UpNext {
			m[t.Benefit.ID] = true
		}
		for _, b := range sn.Blocked {
			m[b.Target.Benefit.ID] = true
		}
	}
	return out
}
