package twitch

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/grubdrops/grubdrops/internal/platform"
)

const (
	followedTTL = 2 * time.Minute
	// followedRetry is the wait after a failed lookup, so a login Twitch
	// won't list follows for doesn't ask at every pick.
	followedRetry = 30 * time.Minute
	// maxFollowedProbe caps the followed channels asked for their drops per
	// listing.
	maxFollowedProbe = 3
)

const followedLiveQuery = `query FollowedLive { currentUser { followedLiveUsers(first: 100) { edges { node { id login stream { id viewersCount game { id displayName } } } } } } }`

// followedLive returns the account's followed channels that are live, by
// lowercase login. It is cached, and empty when the lookup fails.
func (ch *channels) followedLive(ctx context.Context, sess platform.Session) map[string]platform.Stream {
	ch.followMu.Lock()
	defer ch.followMu.Unlock()
	if time.Now().Before(ch.followedUntil) {
		return ch.followed
	}
	live, err := ch.fetchFollowedLive(ctx, sess)
	ttl := followedTTL
	if err != nil {
		if ctx.Err() != nil {
			return nil // the caller stopped, not Twitch
		}
		ttl = followedRetry
		slog.Warn("twitch followed channels failed; picking without them", "kind", "error",
			"account", sess.AccountID, "err", err)
	}
	ch.followed, ch.followedUntil = live, time.Now().Add(ttl)
	return live
}

func (ch *channels) fetchFollowedLive(ctx context.Context, sess platform.Session) (map[string]platform.Stream, error) {
	var resp struct {
		CurrentUser *struct {
			FollowedLiveUsers *struct {
				Edges []struct {
					Node *struct {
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
	if err := ch.c.gqlQuery(ctx, sess.AccessToken, "FollowedLive", followedLiveQuery, map[string]any{}, &resp); err != nil {
		return nil, err
	}
	if resp.CurrentUser == nil || resp.CurrentUser.FollowedLiveUsers == nil {
		return nil, errors.New("no followed channels in the answer")
	}
	out := map[string]platform.Stream{}
	for _, e := range resp.CurrentUser.FollowedLiveUsers.Edges {
		n := e.Node
		if n == nil || n.Login == "" || n.Stream == nil || n.Stream.Game == nil {
			continue
		}
		out[strings.ToLower(n.Login)] = platform.Stream{
			Channel:      n.Login,
			ViewerCount:  n.Stream.ViewersCount,
			DropsEnabled: true,
			ChannelID:    n.ID,
			BroadcastID:  n.Stream.ID,
			GameID:       n.Stream.Game.ID,
			Game:         n.Stream.Game.DisplayName,
			Followed:     true,
		}
	}
	return out, nil
}

// markFollowed sets Followed on the listed channels the account follows.
func (ch *channels) markFollowed(ctx context.Context, sess platform.Session, streams []platform.Stream) {
	if !sess.PreferFollowed || len(streams) == 0 {
		return
	}
	live := ch.followedLive(ctx, sess)
	for i := range streams {
		_, streams[i].Followed = live[strings.ToLower(streams[i].Channel)]
	}
}

// addFollowed is markFollowed for an open campaign, whose list holds only the
// busiest channels: it also adds followed channels live on the game, once
// Twitch says they serve one of the campaign's drops. A repeatable campaign
// has no advertised drop to check, so nothing is added to it.
func (ch *channels) addFollowed(ctx context.Context, sess platform.Session, c platform.Campaign, streams []platform.Stream) []platform.Stream {
	ch.markFollowed(ctx, sess, streams)
	if !sess.PreferFollowed || c.Kind == platform.KindRepeat {
		return streams
	}
	listed := make(map[string]bool, len(streams))
	for _, s := range streams {
		listed[strings.ToLower(s.Channel)] = true
	}
	var more []platform.Stream
	for login, s := range ch.followedLive(ctx, sess) {
		onGame := sameGame(s.Game, c.Game)
		if c.GameID != "" {
			onGame = s.GameID == c.GameID
		}
		if onGame && !listed[login] {
			more = append(more, s)
		}
	}
	sort.Slice(more, func(i, j int) bool {
		if more[i].ViewerCount != more[j].ViewerCount {
			return more[i].ViewerCount > more[j].ViewerCount
		}
		return more[i].Channel < more[j].Channel
	})
	adv := &advisory{c: ch.c}
	for _, s := range more[:min(len(more), maxFollowedProbe)] {
		drops, err := adv.availableDropIDs(ctx, sess, s.ChannelID)
		if err != nil {
			slog.Debug("twitch followed channel drops failed", "channel", s.Channel, "err", err)
			continue
		}
		if slices.ContainsFunc(c.Benefits, func(b platform.DropBenefit) bool { _, ok := drops[b.ID]; return ok }) {
			streams = append(streams, s)
		}
	}
	return streams
}
