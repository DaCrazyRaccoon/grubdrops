package runner

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/grubdrops/grubdrops/internal/plan"
	"github.com/grubdrops/grubdrops/internal/platform"
)

// Watch streaks: Twitch adds a watch-streak bonus the first few minutes an
// account watches a broadcast. With the watch streak setting on, a Twitch
// Points watch first goes to a live force channel whose current broadcast
// is still owed its streak, ahead of the list order, then goes back to the
// order.
//
// Owed: with a platform.StreakReader backend, Twitch's own streak list
// decides for the channels it lists (earned before this broadcast started).
// A channel it does not list, or a failed read, falls back to the timer: a
// broadcast not yet watched for streakWatchFor here. The list is read
// lazily, at most once per recheckInterval.
//
// Served: the streak watch ends at the first of a PubSub WATCH_STREAK push
// for its channel (onWatchStreak), a Twitch read showing it no longer owed,
// or streakWatchFor.
//
// A drop still comes first, unless the account has Streaks over drops on:
// then a drop watch leaves at most once per broadcast for a force channel
// Twitch reports owed (never the timer fallback), and goes back to Picking
// once the streak is served.

var (
	// streakWatchFor is the longest a broadcast is watched for its streak.
	// A var so tests can shrink it.
	streakWatchFor = 7 * time.Minute
	// streakSeenFor is how long a served broadcast stays remembered.
	streakSeenFor = 48 * time.Hour
)

// streakOn reads the watch streak setting now. Only Twitch has streaks.
func (r *Runner) streakOn() bool {
	return r.cfg.WatchStreak != nil && r.cfg.Platform == "twitch" && r.cfg.WatchStreak()
}

// streakKey names one broadcast of login; "" when the stream has no
// broadcast ID, which then never counts as a streak candidate.
func streakKey(login string, s platform.Stream) string {
	if s.BroadcastID == "" {
		return ""
	}
	return login + "/" + s.BroadcastID
}

// streakPendingLocked reports whether key is a broadcast not yet served
// here. r.mu held.
func (r *Runner) streakPendingLocked(key string) bool {
	if key == "" {
		return false
	}
	_, done := r.streakDone[key]
	return !done
}

// streakPending reports whether login, live on s, is still owed its streak
// watch: not served here, and owed by Twitch's list when it lists the
// channel.
func (r *Runner) streakPending(ctx context.Context, login string, s platform.Stream) bool {
	r.mu.Lock()
	pending := r.streakPendingLocked(streakKey(login, s))
	r.mu.Unlock()
	if !pending {
		return false
	}
	if w, listed := r.twitchStreak(ctx, login, s); listed {
		return streakOwed(w, s)
	}
	return true
}

// twitchStreaks returns Twitch's streak list for the account, read at most
// once per recheckInterval. ok is false when the backend cannot read it or
// the last read failed. The read time is claimed before the call, so a
// concurrent caller (the second watch) gets the previous list.
func (r *Runner) twitchStreaks(ctx context.Context) ([]platform.WatchStreak, bool) {
	sr, ok := r.cfg.Backend.(platform.StreakReader)
	if !ok {
		return nil, false
	}
	now := time.Now()
	r.mu.Lock()
	if !r.streakListAt.IsZero() && now.Sub(r.streakListAt) < recheckInterval {
		list, ok := r.streakList, r.streakListOK
		r.mu.Unlock()
		return list, ok
	}
	r.streakListAt = now
	r.mu.Unlock()
	list, err := sr.WatchStreaks(ctx, r.cfg.Session)
	r.mu.Lock()
	r.streakList, r.streakListOK = list, err == nil
	r.mu.Unlock()
	if err != nil {
		slog.Debug("runner watch streak read failed; using the timer", "kind", "discovery",
			"account", r.cfg.AccountID, "err", err)
		return nil, false
	}
	var owed []string
	for _, w := range list {
		if w.Owed() {
			owed = append(owed, w.Login)
		}
	}
	slog.Debug("runner watch streaks read", "kind", "discovery",
		"account", r.cfg.AccountID, "channels", len(list), "owed", owed)
	return list, true
}

// twitchStreak finds login's row, live on s, in Twitch's streak list, by
// channel ID or login. listed is false when the list is unknown or does not
// hold the channel.
func (r *Runner) twitchStreak(ctx context.Context, login string, s platform.Stream) (platform.WatchStreak, bool) {
	list, ok := r.twitchStreaks(ctx)
	if !ok {
		return platform.WatchStreak{}, false
	}
	return findStreak(list, login, s.ChannelID)
}

// findStreak returns the row for channelID, else for login.
func findStreak(list []platform.WatchStreak, login, channelID string) (platform.WatchStreak, bool) {
	for _, w := range list {
		if (channelID != "" && w.ChannelID == channelID) || (w.Login != "" && strings.EqualFold(w.Login, login)) {
			return w, true
		}
	}
	return platform.WatchStreak{}, false
}

// streakOwed reports whether Twitch's row w owes a streak on stream s: owed,
// and on the same broadcast when both name one.
func streakOwed(w platform.WatchStreak, s platform.Stream) bool {
	if !w.Owed() {
		return false
	}
	return w.StreamID == "" || s.BroadcastID == "" || w.StreamID == s.BroadcastID
}

// streakServedByTwitch reports whether the running streak watch on login
// is served by Twitch's list: listed, live there and no longer owed. A row
// with the channel offline says nothing about the streak: the live lookup
// or streakWatchFor ends that watch.
func (r *Runner) streakServedByTwitch(ctx context.Context, login string) bool {
	r.mu.Lock()
	key := r.streakKey
	var cur platform.Stream
	if r.stream != nil {
		cur = *r.stream
	}
	r.mu.Unlock()
	if key == "" {
		return false
	}
	w, listed := r.twitchStreak(ctx, login, cur)
	return listed && !w.StreamStart.IsZero() && !streakOwed(w, cur)
}

// streakServeLocked marks the running streak watch served once Twitch
// shows it served (byTwitch) or it has lasted streakWatchFor, and forgets
// old broadcasts. It reports whether a streak watch is still running.
// r.mu held.
func (r *Runner) streakServeLocked(now time.Time, byTwitch bool) bool {
	if r.streakKey == "" {
		return false
	}
	if !byTwitch && now.Sub(r.startedAt) < streakWatchFor {
		return true
	}
	r.markStreakLocked(r.streakKey, now)
	by := "timer"
	if byTwitch {
		by = "twitch"
	}
	msg := "runner watch streak served; back to the list order"
	if r.streakOverDrop {
		msg = "runner watch streak served; back to the drop"
	}
	slog.Info(msg, "kind", "state", "account", r.cfg.AccountID, "channel", r.channel, "by", by)
	r.streakKey = ""
	return false
}

// markStreakLocked records broadcast key as served at now and forgets old
// broadcasts. r.mu held.
func (r *Runner) markStreakLocked(key string, now time.Time) {
	r.streakDone = markSeen(r.streakDone, key, now)
}

// markSeen records key at now in m, creating it, and drops entries older
// than streakSeenFor. "" is not recorded.
func markSeen(m map[string]time.Time, key string, now time.Time) map[string]time.Time {
	if key == "" {
		return m
	}
	if m == nil {
		m = map[string]time.Time{}
	}
	for k, at := range m {
		if now.Sub(at) > streakSeenFor {
			delete(m, k)
		}
	}
	m[key] = now
	return m
}

// streakDueLocked reports whether the running streak watch has lasted long
// enough for the force recheck to move on. r.mu held.
func (r *Runner) streakDueLocked(now time.Time) bool {
	return r.streakKey != "" && now.Sub(r.startedAt) >= streakWatchFor
}

// overDropOn reports whether a drop watch may leave for a watch streak:
// Twitch, watch streaks on, Streaks over drops on and a backend that reads
// Twitch's streak list.
func (r *Runner) overDropOn() bool {
	if r.cfg.StreaksOverDrops == nil || !r.streakOn() || !r.cfg.StreaksOverDrops() {
		return false
	}
	_, ok := r.cfg.Backend.(platform.StreakReader)
	return ok
}

// maybeLeaveForStreak runs from a drop watch's tick. At most once per
// recheckInterval it walks the force list in order for the first live
// channel Twitch reports owed its streak, on a broadcast neither served
// nor left for before. It stops the drop watch (current stays) and starts
// a streak watch there that the force recheck keeps until served, then
// goes back to Picking. A Mine now pin holds the drop. It reports whether
// the drop watch was left.
func (r *Runner) maybeLeaveForStreak(ctx context.Context, target plan.Target) bool {
	if !r.overDropOn() {
		return false
	}
	now := time.Now()
	r.mu.Lock()
	if r.pinned != nil || now.Sub(r.overDropCheckAt) < recheckInterval {
		r.mu.Unlock()
		return false
	}
	r.overDropCheckAt = now
	r.mu.Unlock()
	login, s, ok := r.owedForce(ctx)
	if !ok {
		return false
	}
	key := streakKey(login, s)
	slog.Info("runner leaving drop for watch streak", "kind", "state", "account", r.cfg.AccountID,
		"channel", login, "drop", target.Benefit.ID, "campaign", target.Campaign.ID)
	r.mu.Lock()
	r.streakLeft = markSeen(r.streakLeft, key, now)
	r.mu.Unlock()
	r.stopWatch(ctx)
	if err := r.beginForce(ctx, login, s); err != nil {
		slog.Warn("runner watch streak watch failed to start; back to the drop", "kind", "error",
			"account", r.cfg.AccountID, "channel", login, "err", err)
		r.mu.Lock()
		r.markStreakLocked(key, time.Now())
		r.mu.Unlock()
		r.setState(ctx, StateStarting)
		return true
	}
	r.mu.Lock()
	r.streakOverDrop = true
	r.mu.Unlock()
	return true
}

// owedForce returns the first force channel, in list order, that is live
// and that Twitch's list reports owed on its current broadcast, not served
// here and not left for before. An unlisted channel never counts: it has no
// streak to lose. The drop watch's own channel never counts either: the
// drop watch already earns its streak.
func (r *Runner) owedForce(ctx context.Context) (string, platform.Stream, bool) {
	list, ok := r.twitchStreaks(ctx)
	if !ok {
		return "", platform.Stream{}, false
	}
	owed := false
	for _, w := range list {
		if w.Owed() {
			owed = true
			break
		}
	}
	if !owed {
		return "", platform.Stream{}, false
	}
	now := time.Now()
	r.mu.Lock()
	cur := r.channel
	r.mu.Unlock()
	for _, login := range r.forceChannels() {
		if login == "" || strings.EqualFold(login, cur) {
			continue
		}
		r.mu.Lock()
		failed := now.Before(r.forceFailed[login])
		r.mu.Unlock()
		if failed {
			continue
		}
		s, live, err := r.cfg.ForceLookup(ctx, login)
		if err != nil || !live {
			continue
		}
		w, listed := findStreak(list, login, s.ChannelID)
		if !listed || !streakOwed(w, s) {
			continue
		}
		key := streakKey(login, s)
		r.mu.Lock()
		_, left := r.streakLeft[key]
		pending := r.streakPendingLocked(key)
		r.mu.Unlock()
		if pending && !left {
			return login, s, true
		}
	}
	return "", platform.Stream{}, false
}

// overDropRecheck is the force recheck of a streak watch that left a drop.
// No drop ends it: it keeps its channel while the streak runs and the
// channel is live. Served, or offline, the broadcast counts as served and
// the runner goes back to Picking, where the drop resumes.
func (r *Runner) overDropRecheck(ctx context.Context, login string, streaking bool) error {
	if streaking {
		if cur, live, err := r.cfg.ForceLookup(ctx, login); err == nil && live {
			r.mu.Lock()
			r.viewers = cur.ViewerCount
			r.mu.Unlock()
			r.changed()
			return nil
		}
		r.mu.Lock()
		r.markStreakLocked(r.streakKey, time.Now())
		r.streakKey = ""
		r.mu.Unlock()
		slog.Info("runner watch streak channel offline; back to the drop", "kind", "state",
			"account", r.cfg.AccountID, "channel", login)
	}
	r.mu.Lock()
	r.streakOverDrop = false
	r.mu.Unlock()
	r.stopWatch(ctx)
	r.setState(ctx, StatePicking)
	return nil
}
