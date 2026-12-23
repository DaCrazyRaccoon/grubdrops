package notify

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/grubdrops/grubdrops/internal/i18n"
)

// plainText renders an event as a title and a plain-text body, for services
// without markup. It carries the same content as buildTelegramText.
func plainText(event Event, fields map[string]any) (title, body string) {
	str := func(k string) string {
		s, _ := fields[k].(string)
		return s
	}
	var lines []string
	add := func(label, v string) {
		if v == "" {
			return
		}
		if label != "" {
			v = label + ": " + v
		}
		lines = append(lines, v)
	}
	or := func(v, def string) string {
		if v == "" {
			return def
		}
		return v
	}
	done := func(title string) (string, string) { return title, strings.Join(lines, "\n") }

	switch {
	case event == EventRewardCode:
		add("", str("reward"))
		add("Account", str("account_label"))
		add("Game", str("reward_game"))
		add("Code", str("code"))
		add("Redeem", str("redeem_url"))
		add("Expires", str("expires"))
		return done(or(str("title"), titleFor(event)))

	case str("game") != "" || str("drop") != "":
		game := str("game")
		if plat := platformLabel(str("platform")); game != "" && plat != "" {
			game += " · " + plat
		}
		add("", game)
		add("Account", or(str("account_label"), str("account")))
		add("Channel", str("channel"))
		add("Campaign", str("campaign"))
		if req, _ := fields["req_min"].(int); req > 0 {
			cur, _ := fields["cur_min"].(int)
			label := "Mining"
			switch event {
			case EventClaim:
				label, cur = "Claimed", max(cur, req)
			case EventTest:
				label, cur = "Test", req
			}
			add("", fmt.Sprintf("%s %d/%d min", label, cur, req))
		}
		add("Detail", str("msg"))
		// The drop leads, as on Discord and Telegram; an alert says what it is.
		title := or(str("drop"), titleFor(event))
		if IsAlert(event) && str("drop") != "" {
			title = titleFor(event) + ": " + title
		}
		return done(title)

	case event == EventSummary:
		if r, ok := fields[FieldReport].(*SummaryReport); ok && r != nil {
			return or(str("title"), titleFor(event)), plainSummary(r)
		}
		add("", str("msg"))
		return done(or(str("title"), titleFor(event)))
	}

	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		add(k, fmt.Sprint(fields[k]))
	}
	return done(titleFor(event))
}

// plainSummary renders a daily summary report: watch time per account, then
// the drops claimed grouped by game.
func plainSummary(r *SummaryReport) string {
	tr := func(k string) string { return i18n.T(r.Lang, k) }
	lines := []string{
		r.Day.Format("2006-01-02"),
		tr("summary.watch_time") + ": " + formatMinutes(r.Minutes),
	}
	for _, a := range r.Accounts {
		name := a.Label
		if p := platformLabel(a.Platform); p != "" {
			name = p + " · " + name
		}
		lines = append(lines, "- "+name+": "+formatMinutes(a.Minutes))
	}
	if len(r.Drops) == 0 {
		return strings.Join(append(lines, tr("summary.drops_claimed")+": "+tr("summary.none")), "\n")
	}
	lines = append(lines, fmt.Sprintf("%s: %d", tr("summary.drops_claimed"), len(r.Drops)))
	manyAccounts := len(distinct(r.Drops, func(d SummaryDrop) string { return d.Account })) > 1
	for _, g := range groupDrops(r.Drops) {
		name := g.game
		if name == "" {
			name = tr("summary.other_game")
		}
		lines = append(lines, "", fmt.Sprintf("%s (%d)", name, len(g.drops)))
		for i, d := range g.drops {
			if i == maxSummaryDropsPerGame {
				lines = append(lines, fmt.Sprintf(tr("summary.more_drops"), len(g.drops)-i))
				break
			}
			item := d.Drop
			if item == "" {
				item = tr("summary.drop")
			}
			if manyAccounts && d.Account != "" {
				item += " · " + d.Account
			}
			lines = append(lines, "- "+item)
		}
	}
	return strings.Join(lines, "\n")
}

// eventLink is the page an event opens: a reward code's redeem page, else the
// watched channel. Empty when there is none.
func eventLink(fields map[string]any) string {
	if u, _ := fields["redeem_url"].(string); validLinkURL(u) {
		return u
	}
	ch, _ := fields["channel"].(string)
	if ch == "" {
		return ""
	}
	switch fields["platform"] {
	case "twitch":
		return "https://twitch.tv/" + url.PathEscape(ch)
	case "kick":
		return "https://kick.com/" + url.PathEscape(ch)
	}
	return ""
}
