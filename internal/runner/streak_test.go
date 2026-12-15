package runner

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/grubdrops/grubdrops/internal/platform"
	"github.com/grubdrops/grubdrops/internal/platform/platformtest"
)

// shrinkStreak sets the streak watch length for one test.
func shrinkStreak(t *testing.T, d time.Duration) {
	t.Helper()
	old := streakWatchFor
	streakWatchFor = d
	t.Cleanup(func() { streakWatchFor = old })
}

// streakCfg is forceCfg on a Twitch account with watch streaks read from on.
func streakCfg(f *platformtest.Fake, on *atomic.Bool, channels ...string) func(*Config) {
	force := forceCfg(f, channels...)
	return func(c *Config) {
		force(c)
		c.Platform = "twitch"
		if on != nil {
			c.WatchStreak = on.Load
		}
	}
}

func countCall(f *platformtest.Fake, call string) int {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	n := 0
	for _, c := range f.Calls {
		if c == call {
			n++
		}
	}
	return n
}

// A new broadcast on a lower-ranked channel is watched first for its
// streak, then the watch goes back to the list order.
func TestStreak_ServesNewBroadcastThenReturns(t *testing.T) {
	shrinkStreak(t, 30*time.Millisecond)
	f := platformtest.NewFake()
	setLive(f, "a", true)
	setLive(f, "b", false)
	r := newRunner(f, streakCfg(f, onAtomic(true), "a", "b"))
	steps(t, r, 1) // pick: a, its broadcast owed a streak
	forceOn(t, r, "a")

	time.Sleep(40 * time.Millisecond)
	steps(t, r, 1) // the streak watch is served: recheck, a stays
	forceOn(t, r, "a")

	setLive(f, "b", true)
	dueRecheck(r)
	steps(t, r, 1) // b's new broadcast goes first
	forceOn(t, r, "b")

	dueRecheck(r)
	steps(t, r, 1) // still serving b's streak: keeps b
	forceOn(t, r, "b")

	time.Sleep(40 * time.Millisecond)
	steps(t, r, 1) // b served: back to a, ranked first
	forceOn(t, r, "a")
	if n := countCall(f, "Start:a"); n != 2 {
		t.Fatalf("Start:a %d times, want 2; calls=%v", n, f.Calls)
	}

	dueRecheck(r)
	steps(t, r, 1) // both served: the order holds
	forceOn(t, r, "a")
}

// With the setting off or unset, the list order alone decides.
func TestStreak_OffKeepsOrder(t *testing.T) {
	for _, on := range []*atomic.Bool{nil, onAtomic(false)} {
		f := platformtest.NewFake()
		setLive(f, "a", true)
		setLive(f, "b", false)
		r := newRunner(f, streakCfg(f, on, "a", "b"))
		steps(t, r, 1)
		forceOn(t, r, "a")
		setLive(f, "b", true)
		dueRecheck(r)
		steps(t, r, 1)
		forceOn(t, r, "a")
		if hasCall(f, "Start:b") {
			t.Fatalf("switched to b with streaks off: %v", f.Calls)
		}
	}
}

// Kick has no watch streaks: the setting changes nothing there.
func TestStreak_KickIgnored(t *testing.T) {
	f := platformtest.NewFake()
	setLive(f, "a", true)
	setLive(f, "b", false)
	r := newRunner(f, func(c *Config) {
		streakCfg(f, onAtomic(true), "a", "b")(c)
		c.Platform = "kick"
	})
	steps(t, r, 1)
	forceOn(t, r, "a")
	setLive(f, "b", true)
	dueRecheck(r)
	steps(t, r, 1)
	forceOn(t, r, "a")
}

// A streak watch whose stream ends moves on at the next recheck, like any
// force watch.
func TestStreak_EndedStreamMovesOn(t *testing.T) {
	shrinkStreak(t, time.Hour)
	f := platformtest.NewFake()
	setLive(f, "a", false)
	setLive(f, "b", true)
	r := newRunner(f, streakCfg(f, onAtomic(true), "a", "b"))
	steps(t, r, 1)
	forceOn(t, r, "b")
	setLive(f, "b", false)
	setLive(f, "a", true)
	dueRecheck(r)
	steps(t, r, 1)
	forceOn(t, r, "a")
}

// streakRow is Twitch's streak row for login on its scripted broadcast
// (setLive), owed or earned this broadcast.
func streakRow(login string, owed bool) platform.WatchStreak {
	start := time.Now().Add(-time.Hour)
	achieved := start.Add(time.Minute)
	if owed {
		achieved = start.Add(-24 * time.Hour)
	}
	return platform.WatchStreak{ChannelID: "id-" + login, Login: login, Value: 3,
		AchievedAt: achieved, StreamID: "bc-" + login, StreamStart: start}
}

// streakRunner is a Twitch runner with watch streaks on, force list
// channels, and a backend that reads Twitch's streak list rows.
func streakRunner(f *platformtest.Fake, rows []platform.WatchStreak, mod func(*Config), channels ...string) (*Runner, *platformtest.StreakFake) {
	sf := &platformtest.StreakFake{Fake: f, Streaks: rows}
	r := newRunner(f, func(c *Config) {
		streakCfg(f, onAtomic(true), channels...)(c)
		c.Backend = sf
		if mod != nil {
			mod(c)
		}
	})
	return r, sf
}

// expireStreakList makes the next decision read Twitch's list again.
func expireStreakList(r *Runner) {
	r.mu.Lock()
	r.streakListAt = time.Time{}
	r.mu.Unlock()
}

func setRows(sf *platformtest.StreakFake, rows ...platform.WatchStreak) {
	sf.Mu.Lock()
	sf.Streaks = rows
	sf.Mu.Unlock()
}

// Twitch's list decides for listed channels: a not-owed channel is passed
// over though the timer would take it, and the owed one wins over the
// list order. The list is read once for the whole decision.
func TestStreak_TwitchOwedPickedOverOrder(t *testing.T) {
	shrinkStreak(t, time.Hour)
	f := platformtest.NewFake()
	setLive(f, "a", true)
	setLive(f, "b", true)
	r, _ := streakRunner(f, []platform.WatchStreak{streakRow("a", false), streakRow("b", true)}, nil, "a", "b")
	steps(t, r, 1)
	forceOn(t, r, "b")
	if n := countCall(f, "Streaks"); n != 1 {
		t.Fatalf("Streaks read %d times, want 1; calls=%v", n, f.Calls)
	}
	r.mu.Lock()
	key := r.streakKey
	r.mu.Unlock()
	if key != "b/bc-b" {
		t.Fatalf("streakKey=%q", key)
	}
}

// A listed channel Twitch says is not owed is no streak candidate: the
// first live channel in order keeps the watch, as without streaks.
func TestStreak_TwitchNotOwedSkipped(t *testing.T) {
	shrinkStreak(t, time.Hour)
	f := platformtest.NewFake()
	setLive(f, "a", true)
	setLive(f, "b", true)
	r, _ := streakRunner(f, []platform.WatchStreak{streakRow("b", false)}, nil, "a", "b")
	steps(t, r, 1) // a is unlisted: the timer owes it
	forceOn(t, r, "a")
	time.Sleep(time.Millisecond)
	shrinkStreak(t, 0)
	dueRecheck(r)
	steps(t, r, 1) // a served by the timer; b is listed and not owed
	forceOn(t, r, "a")
	if hasCall(f, "Start:b") {
		t.Fatalf("switched to not-owed b: %v", f.Calls)
	}
}

// A channel Twitch does not list, or a failed read, falls back to the
// timer; the failed read is not retried before recheckInterval.
func TestStreak_UnlistedOrReadErrorUsesTimer(t *testing.T) {
	shrinkStreak(t, 30*time.Millisecond)
	f := platformtest.NewFake()
	setLive(f, "a", true)
	setLive(f, "b", false)
	r, sf := streakRunner(f, nil, nil, "a", "b")
	sf.StreaksErr = errors.New("gql down")
	steps(t, r, 1)
	forceOn(t, r, "a")
	time.Sleep(40 * time.Millisecond)
	setLive(f, "b", true)
	dueRecheck(r)
	steps(t, r, 1) // a served; b's broadcast owed by the timer
	forceOn(t, r, "b")
	if n := countCall(f, "Streaks"); n != 1 {
		t.Fatalf("Streaks read %d times, want 1: %v", n, f.Calls)
	}

	time.Sleep(40 * time.Millisecond)
	sf.Mu.Lock()
	sf.StreaksErr = nil
	sf.Mu.Unlock()
	setRows(sf, streakRow("a", false)) // b unlisted
	expireStreakList(r)
	steps(t, r, 1) // b served by the timer: back to a
	forceOn(t, r, "a")
}

// While a streak watch runs, a Twitch read showing it no longer owed
// serves it before streakWatchFor.
func TestStreak_TwitchServedEndsStreakWatch(t *testing.T) {
	shrinkStreak(t, time.Hour)
	f := platformtest.NewFake()
	setLive(f, "a", true)
	setLive(f, "b", true)
	r, sf := streakRunner(f, []platform.WatchStreak{streakRow("a", false), streakRow("b", true)}, nil, "a", "b")
	steps(t, r, 1)
	forceOn(t, r, "b")
	dueRecheck(r)
	steps(t, r, 1) // the cached list still says owed: keeps b
	forceOn(t, r, "b")

	setRows(sf, streakRow("a", false), streakRow("b", false))
	expireStreakList(r)
	dueRecheck(r)
	steps(t, r, 1) // Twitch shows b earned: back to a
	forceOn(t, r, "a")
}

// Twitch's list showing the streak channel offline does not serve the
// streak watch: it keeps the channel while the live lookup says live.
func TestStreak_TwitchOfflineRowNotServed(t *testing.T) {
	shrinkStreak(t, time.Hour)
	f := platformtest.NewFake()
	setLive(f, "a", true)
	setLive(f, "b", true)
	r, sf := streakRunner(f, []platform.WatchStreak{streakRow("a", false), streakRow("b", true)}, nil, "a", "b")
	steps(t, r, 1)
	forceOn(t, r, "b")

	off := streakRow("b", true)
	off.StreamID, off.StreamStart = "", time.Time{}
	setRows(sf, streakRow("a", false), off)
	expireStreakList(r)
	dueRecheck(r)
	steps(t, r, 1)
	forceOn(t, r, "b")
	r.mu.Lock()
	key, done := r.streakKey, len(r.streakDone)
	r.mu.Unlock()
	if key != "b/bc-b" || done != 0 {
		t.Fatalf("streakKey=%q streakDone=%d, want the streak watch still running", key, done)
	}
}

// The PubSub WATCH_STREAK push for the streak channel ends the streak
// watch at once: the next step rechecks and goes back to the order.
func TestStreak_PubSubEndsStreakWatch(t *testing.T) {
	shrinkStreak(t, time.Hour)
	f := platformtest.NewFake()
	setLive(f, "a", true)
	setLive(f, "b", true)
	r, _ := streakRunner(f, []platform.WatchStreak{streakRow("a", false), streakRow("b", true)}, nil, "a", "b")
	steps(t, r, 1)
	forceOn(t, r, "b")
	r.onWatchStreak("id-other")
	if r.forceScan.Load() {
		t.Fatal("another channel's streak woke the runner")
	}
	r.onWatchStreak("id-b")
	if !r.forceScan.Load() {
		t.Fatal("streak push did not wake the runner")
	}
	steps(t, r, 1)
	forceOn(t, r, "a")
}

// dropAndStreak is a Twitch account watching drop d1 on x, with Points
// watch channel a live and owed its streak by Twitch's list, and Streaks
// over drops read from over.
func dropAndStreak(t *testing.T, over *atomic.Bool) (*Runner, *platformtest.StreakFake) {
	t.Helper()
	f := platformtest.NewFake()
	f.Campaigns = []platform.Campaign{camp("c1", "Rust", "d1")}
	f.Streams["c1"] = []platform.Stream{{Channel: "x", ChannelID: "id-x", ViewerCount: 3}}
	setLive(f, "a", true)
	r, sf := streakRunner(f, []platform.WatchStreak{streakRow("a", true)}, func(c *Config) {
		c.StreaksOverDrops = over.Load
	}, "a")
	steps(t, r, 2) // pick, start
	onDrop(t, r)
	return r, sf
}

func onDrop(t *testing.T, r *Runner) {
	t.Helper()
	s := r.Snapshot()
	if s.State != StateWatching || s.Channel != "x" || s.Current == nil || s.Current.Benefit.ID != "d1" {
		t.Fatalf("want watching d1 on x, got %+v", s)
	}
}

// With Streaks over drops on, a drop watch leaves for the owed channel and
// goes back to the drop once Twitch confirms the streak.
func TestStreakOverDrop_LeavesAndResumes(t *testing.T) {
	shrinkStreak(t, time.Hour)
	r, sf := dropAndStreak(t, onAtomic(true))
	steps(t, r, 1) // tick: a is owed
	forceOn(t, r, "a")
	if !hasCall(sf.Fake, "Stop:x") {
		t.Fatalf("drop watch not stopped: %v", sf.Calls)
	}
	r.mu.Lock()
	over, key := r.streakOverDrop, r.streakKey
	r.mu.Unlock()
	if !over || key != "a/bc-a" {
		t.Fatalf("streakOverDrop=%v streakKey=%q", over, key)
	}

	r.onWatchStreak("id-a")
	steps(t, r, 1) // recheck: served, back to picking
	if r.State() != StatePicking || !hasCall(sf.Fake, "Stop:a") {
		t.Fatalf("state=%s calls=%v", r.State(), sf.Calls)
	}
	steps(t, r, 2) // pick, start
	onDrop(t, r)
	r.mu.Lock()
	over = r.streakOverDrop
	r.overDropCheckAt = time.Time{}
	r.mu.Unlock()
	if over {
		t.Fatal("streakOverDrop still set")
	}
	steps(t, r, 1) // a's broadcast is served: the drop stays
	onDrop(t, r)
}

// A drop watch already on the owed channel earns its streak there: it
// stays on the drop.
func TestStreakOverDrop_DropOnOwedChannelStays(t *testing.T) {
	shrinkStreak(t, time.Hour)
	f := platformtest.NewFake()
	f.Campaigns = []platform.Campaign{camp("c1", "Rust", "d1")}
	f.Streams["c1"] = []platform.Stream{{Channel: "a", ChannelID: "id-a", ViewerCount: 3}}
	setLive(f, "a", true)
	r, sf := streakRunner(f, []platform.WatchStreak{streakRow("a", true)}, func(c *Config) {
		c.StreaksOverDrops = onAtomic(true).Load
	}, "a")
	steps(t, r, 3) // pick, start, tick
	s := r.Snapshot()
	if s.State != StateWatching || s.Channel != "a" || hasCall(sf.Fake, "Stop:a") {
		t.Fatalf("left the drop for its own channel: %+v calls=%v", s, sf.Calls)
	}
}

// With the toggle off, the drop watch stays and Twitch is never asked.
func TestStreakOverDrop_OffStaysOnDrop(t *testing.T) {
	r, sf := dropAndStreak(t, onAtomic(false))
	steps(t, r, 2)
	onDrop(t, r)
	if hasCall(sf.Fake, "Streaks") {
		t.Fatalf("streaks read with the toggle off: %v", sf.Calls)
	}
}

// The force recheck, and a Rescan, keep a drop-interrupting streak watch
// though the drop is watchable; streakWatchFor still ends it.
func TestStreakOverDrop_RecheckKeepsStreakWatch(t *testing.T) {
	shrinkStreak(t, time.Hour)
	r, sf := dropAndStreak(t, onAtomic(true))
	steps(t, r, 1)
	forceOn(t, r, "a")
	dueRecheck(r)
	steps(t, r, 1)
	forceOn(t, r, "a")
	r.Rescan()
	steps(t, r, 1)
	forceOn(t, r, "a")

	shrinkStreak(t, 0)
	dueRecheck(r)
	steps(t, r, 1) // the cap: back to the drop
	if r.State() != StatePicking {
		t.Fatalf("state=%s calls=%v", r.State(), sf.Calls)
	}
	steps(t, r, 2)
	onDrop(t, r)
}

// A broadcast interrupts a drop once: not again after the streak watch
// ended unserved, nor after its watch failed to start.
func TestStreakOverDrop_OncePerBroadcast(t *testing.T) {
	shrinkStreak(t, time.Hour)
	t.Run("ended unserved", func(t *testing.T) {
		r, _ := dropAndStreak(t, onAtomic(true))
		steps(t, r, 1)
		forceOn(t, r, "a")
		r.stopWatch(context.Background()) // e.g. a step error
		r.setState(context.Background(), StatePicking)
		steps(t, r, 2)
		onDrop(t, r)
		r.mu.Lock()
		r.overDropCheckAt = time.Time{}
		r.mu.Unlock()
		steps(t, r, 1)
		onDrop(t, r)
	})
	t.Run("failed to start", func(t *testing.T) {
		r, sf := dropAndStreak(t, onAtomic(true))
		sf.Mu.Lock()
		sf.StartErrs = map[string]error{"a": errors.New("no playlist")}
		sf.Mu.Unlock()
		steps(t, r, 1) // tick: a fails to start, back to the drop
		if r.State() != StateStarting {
			t.Fatalf("state=%s", r.State())
		}
		steps(t, r, 1) // start
		onDrop(t, r)
		sf.Mu.Lock()
		sf.StartErrs = nil
		sf.Mu.Unlock()
		r.mu.Lock()
		r.overDropCheckAt = time.Time{}
		r.mu.Unlock()
		steps(t, r, 1)
		onDrop(t, r)
	})
}
