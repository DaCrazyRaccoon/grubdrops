package runner

import (
	"context"
	"testing"

	"github.com/grubdrops/grubdrops/internal/platform"
	"github.com/grubdrops/grubdrops/internal/platform/platformtest"
)

// watchingTwo is watching with channels a and b live; a has more viewers.
func watchingTwo(t *testing.T, mod func(*Config)) (*platformtest.Fake, *Runner) {
	t.Helper()
	f := platformtest.NewFake()
	f.Campaigns = []platform.Campaign{camp("c1", "Rust", "d1")}
	f.Streams["c1"] = []platform.Stream{
		{Channel: "a", ChannelID: "ida", ViewerCount: 10},
		{Channel: "b", ChannelID: "idb", ViewerCount: 5},
	}
	r := newRunner(f, mod)
	steps(t, r, 2)
	if r.State() != StateWatching {
		t.Fatalf("state=%s", r.State())
	}
	return f, r
}

// Switch channel cools the watched channel down and the next pick takes
// another one of the same campaign.
func TestSwitchChannel_StallsCurrentAndRepicks(t *testing.T) {
	_, r := watchingTwo(t, nil)
	if got := r.Snapshot().Channel; got != "a" {
		t.Fatalf("channel=%q", got)
	}
	if err := r.SwitchChannel(); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.stalled["a"]; !ok {
		t.Fatal("channel a not stalled")
	}
	if !r.takeSwitch() {
		t.Fatal("no switch requested")
	}
	r.stopWatch(context.Background())
	r.setState(context.Background(), StatePicking)
	steps(t, r, 2)
	if got := r.Snapshot().Channel; got != "b" || r.State() != StateWatching {
		t.Fatalf("channel=%q state=%s", got, r.State())
	}
}

func TestSwitchChannel_NotWatchingIsRefused(t *testing.T) {
	r := newRunner(platformtest.NewFake(), nil)
	if err := r.SwitchChannel(); err != ErrNotRunning {
		t.Fatalf("err=%v", err)
	}
	if r.switchNow.Load() {
		t.Fatal("switch requested")
	}
}

func TestBlockedChannels_StartSkipsThem(t *testing.T) {
	_, r := watchingTwo(t, func(c *Config) {
		c.BlockedChannels = func() []string { return []string{"a"} }
	})
	if got := r.Snapshot().Channel; got != "b" {
		t.Fatalf("channel=%q, blocked a was picked", got)
	}
}

// Blocking the watched channel switches away at once; blocking another
// leaves the watch alone.
func TestBlockedChannels_BlockingWatchedChannelSwitches(t *testing.T) {
	var blocked []string
	_, r := watchingTwo(t, func(c *Config) {
		c.BlockedChannels = func() []string { return blocked }
	})
	blocked = []string{"b"}
	r.applyLive(context.Background())
	if r.switchNow.Load() {
		t.Fatal("switched off an unblocked channel")
	}
	blocked = []string{"a"}
	if !r.applyLive(context.Background()) || !r.takeSwitch() {
		t.Fatal("no switch off the blocked channel")
	}
}
