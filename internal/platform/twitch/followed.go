package twitch

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"

	"github.com/grubdrops/grubdrops/internal/platform"
)

// maxFollowedProbe caps the unlisted followed channels asked for their drops
// per listing.
const maxFollowedProbe = 3

const followedLiveQuery = `query FollowedLive { currentUser { followedLiveUsers(first: 100) { edges { node { id login stream { id viewersCount game { id displayName } } } } } } }`

// followedLive returns the account's followed channels that are live.
func (ch *channels) followedLive(ctx context.Context, sess platform.Session) ([]platform.Stream, error) {
	var resp struct {
		CurrentUser *struct {
			FollowedLiveUsers struct {
				Edges []struct {
					Node struct {
						ID     string `json:"id"`
						Login  string `json:"login"`
						Stream *struct {
							ID           string `json:"id"`
							ViewersCount int    `json:"viewersCount"`
							Game         *struct {
								ID          string `json:"id"`
								DisplayName string `json:"displayName"`
							} `json:"game"`
						} `json:"stream"`
					} `json:"node"`
				} `json:"edges"`
			} `json:"followedLiveUsers"`
		} `json:"currentUser"`
	}
	if err := ch.c.gqlQuery(ctx, sess.AccessToken, "FollowedLive", followedLiveQuery, nil, &resp); err != nil {
		return nil, err
	}
	if resp.CurrentUser == nil {
		return nil, errors.New("not logged in")
	}
	var out []platform.Stream
	for _, e := range resp.CurrentUser.FollowedLiveUsers.Edges {
		n := e.Node
		if n.Login == "" || n.Stream == nil || n.Stream.Game == nil {
			continue
		}
		out = append(out, platform.Stream{
			Channel:      n.Login,
			ViewerCount:  n.Stream.ViewersCount,
			DropsEnabled: true,
			ChannelID:    n.ID,
			BroadcastID:  n.Stream.ID,
			GameID:       n.Stream.Game.ID,
			Game:         n.Stream.Game.DisplayName,
			Followed:     true,
		})
	}
	return out, nil
}

// markFollowed sets Followed on the listed channels the account follows and
// returns the followed channels that are live but not listed. A failed request
// marks none.
func (ch *channels) markFollowed(ctx context.Context, sess platform.Session, streams []platform.Stream) (unlisted []platform.Stream) {
	if !sess.PreferFollowed || len(streams) == 0 {
		return nil
	}
	live, err := ch.followedLive(ctx, sess)
	if err != nil {
		// Warn once: a refused query would otherwise leave the switch doing
		// nothing without a trace.
		if ch.followedWarned.CompareAndSwap(false, true) {
			slog.Warn("twitch followed channels failed; followed channels first does nothing until it works", "account", sess.AccountID, "err", err)
		} else {
			slog.Debug("twitch followed channels failed", "account", sess.AccountID, "err", err)
		}
		return nil
	}
	at := make(map[string]int, len(streams))
	for i, s := range streams {
		at[strings.ToLower(s.Channel)] = i
	}
	for _, s := range live {
		if i, ok := at[strings.ToLower(s.Channel)]; ok {
			streams[i].Followed = true
		} else {
			unlisted = append(unlisted, s)
		}
	}
	return unlisted
}

// addFollowed is markFollowed for an open campaign, whose list holds only the
// busiest channels: a followed channel live on the game joins it once Twitch
// says it serves one of the campaign's drops. A repeatable campaign has no
// advertised drop to check, so nothing joins it.
func (ch *channels) addFollowed(ctx context.Context, sess platform.Session, c platform.Campaign, streams []platform.Stream) []platform.Stream {
	unlisted := ch.markFollowed(ctx, sess, streams)
	if c.Kind == platform.KindRepeat {
		return streams
	}
	unlisted = slices.DeleteFunc(unlisted, func(s platform.Stream) bool {
		return s.GameID != c.GameID && !sameGame(s.Game, c.Game)
	})
	adv := &advisory{c: ch.c}
	for _, s := range unlisted[:min(len(unlisted), maxFollowedProbe)] {
		drops, err := adv.availableDropIDs(ctx, sess, s.ChannelID)
		if err != nil {
			slog.Debug("twitch followed channel drops failed", "channel", s.Channel, "err", err)
			continue
		}
		if slices.ContainsFunc(c.Benefits, func(b platform.DropBenefit) bool {
			_, ok := drops[b.ID]
			return ok
		}) {
			streams = append(streams, s)
		}
	}
	return streams
}
