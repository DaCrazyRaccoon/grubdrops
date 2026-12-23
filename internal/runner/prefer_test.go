package runner

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/grubdrops/grubdrops/internal/platform"
	"github.com/grubdrops/grubdrops/internal/platform/platformtest"
)

func channelsOf(ss []platform.Stream) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = s.Channel
	}
	return out
}

// Force list channels move to the front in list order, case-insensitively;
// the rest keep their order.
func TestPreferForce_Order(t *testing.T) {
	in := []platform.Stream{{Channel: "big"}, {Channel: "Fav2"}, {Channel: "mid"}, {Channel: "fav1"}}
	got := channelsOf(preferForce(in, []string{"FAV1", "fav2", "offline"}))
	if want := []string{"fav1", "Fav2", "big", "mid"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := channelsOf(preferForce(in, nil)); !slices.Equal(got, channelsOf(in)) {
		t.Fatalf("no force list reordered: %v", got)
	}
	if in[0].Channel != "big" {
		t.Fatal("input slice modified")
	}
}

// A drop watch picks a Points watch channel the campaign counts on over a
// bigger channel.
func TestDropWatch_PrefersForceChannel(t *testing.T) {
	f := platformtest.NewFake()
	f.Campaigns = []platform.Campaign{camp("c1", "Rust", "d1")}
	f.Campaigns[0].Benefits[0].RequiredMinutes = 100000
	f.Progress["d1"] = &platform.Progress{BenefitID: "d1"}
	f.Streams["c1"] = []platform.Stream{{Channel: "big", ViewerCount: 5000}, {Channel: "fav", ViewerCount: 12}}
	r := newRunner(f, forceCfg(f, "fav"))
	steps(t, r, 2) // pick, start
	if s := r.Snapshot(); s.State != StateWatching || s.Channel != "fav" {
		t.Fatalf("want a drop watch on fav, got %+v", s)
	}
}

// Without the channel on the list, the biggest channel wins as before.
func TestDropWatch_BiggestWithoutForceChannel(t *testing.T) {
	f := platformtest.NewFake()
	f.Campaigns = []platform.Campaign{camp("c1", "Rust", "d1")}
	f.Campaigns[0].Benefits[0].RequiredMinutes = 100000
	f.Progress["d1"] = &platform.Progress{BenefitID: "d1"}
	f.Streams["c1"] = []platform.Stream{{Channel: "fav", ViewerCount: 12}, {Channel: "big", ViewerCount: 5000}}
	r := newRunner(f, forceCfg(f, "other"))
	steps(t, r, 2)
	if s := r.Snapshot(); s.State != StateWatching || s.Channel != "big" {
		t.Fatalf("want a drop watch on big, got %+v", s)
	}
}

// favLive scripts a live lookup for login streaming game.
func favLive(f *platformtest.Fake, login, game string) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Lookups[login] = platformtest.Lookup{
		Stream: platform.Stream{Channel: login, ChannelID: "id-" + login, ViewerCount: 3, Game: game, DropsEnabled: true},
		Live:   true,
	}
}

func openCampaign(f *platformtest.Fake) {
	f.Campaigns = []platform.Campaign{camp("c1", "Rust", "d1")}
	f.Campaigns[0].Benefits[0].RequiredMinutes = 100000
	f.Progress["d1"] = &platform.Progress{BenefitID: "d1"}
	f.Streams["c1"] = []platform.Stream{{Channel: "big", ViewerCount: 5000}}
}

// A small Points watch channel live on an open campaign's game, missing from
// the backend's busiest-first list, is added and watched first.
func TestDropWatch_AddsForceChannelOnOpenCampaign(t *testing.T) {
	f := platformtest.NewFake()
	openCampaign(f)
	favLive(f, "fav", "rust")
	r := newRunner(f, forceCfg(f, "fav"))
	steps(t, r, 2)
	if s := r.Snapshot(); s.State != StateWatching || s.Channel != "fav" {
		t.Fatalf("want a drop watch on fav, got %+v", s)
	}
}

// The live check keeps that Points watch channel: missing from the
// backend's list, it is still live on the game.
func TestDropWatch_LiveCheckKeepsForceChannelOnOpenCampaign(t *testing.T) {
	f := platformtest.NewFake()
	openCampaign(f)
	favLive(f, "fav", "rust")
	r := newRunner(f, func(c *Config) {
		forceCfg(f, "fav")(c)
		c.TickInterval = time.Hour // every tick runs the live check
	})
	steps(t, r, 3) // pick, start, tick
	if s := r.Snapshot(); s.State != StateWatching || s.Channel != "fav" || hasCall(f, "Stop:fav") {
		t.Fatalf("want the drop watch kept on fav, got %+v calls=%v", s, f.Calls)
	}
}

// A Points watch channel on another game is not added.
func TestDropWatch_SkipsForceChannelOnOtherGame(t *testing.T) {
	f := platformtest.NewFake()
	openCampaign(f)
	favLive(f, "fav", "Minecraft")
	r := newRunner(f, forceCfg(f, "fav"))
	steps(t, r, 2)
	if s := r.Snapshot(); s.State != StateWatching || s.Channel != "big" {
		t.Fatalf("want a drop watch on big, got %+v", s)
	}
}

// A restricted campaign keeps its own channels only.
func TestDropWatch_RestrictedCampaignKeepsItsChannels(t *testing.T) {
	f := platformtest.NewFake()
	openCampaign(f)
	f.Campaigns[0].AllowedChannels = []string{"big"}
	f.Campaigns[0].AllowedChannelCount = 1
	favLive(f, "fav", "Rust")
	r := newRunner(f, forceCfg(f, "fav"))
	steps(t, r, 2)
	if s := r.Snapshot(); s.State != StateWatching || s.Channel != "big" {
		t.Fatalf("want a drop watch on big, got %+v", s)
	}
}

// With no eligible stream listed, a live Points watch channel on the game
// still lets the drop be mined.
func TestDropWatch_ForceChannelFillsEmptyList(t *testing.T) {
	f := platformtest.NewFake()
	openCampaign(f)
	f.Streams["c1"] = nil
	favLive(f, "fav", "Rust")
	r := newRunner(f, forceCfg(f, "fav"))
	steps(t, r, 2)
	if s := r.Snapshot(); s.State != StateWatching || s.Channel != "fav" || s.Current == nil {
		t.Fatalf("want a drop watch on fav, got %+v", s)
	}
}

func frenchFirst(f *platformtest.Fake, more ...func(*Config)) func(*Config) {
	return func(c *Config) {
		forceCfg(f)(c)
		c.StreamLanguages = func() []string { return []string{"fr"} }
		for _, m := range more {
			m(c)
		}
	}
}

// Language order beats viewers, viewers break ties, and a channel in no
// preferred language stays as the fallback.
func TestSortByPreference(t *testing.T) {
	in := []platform.Stream{
		{Channel: "big", ViewerCount: 9000},
		{Channel: "de-1", ViewerCount: 500, Language: "de"},
		{Channel: "fr-small", ViewerCount: 5, Language: "fr"},
		{Channel: "en", ViewerCount: 7000, Language: "en"},
		{Channel: "fr-big", ViewerCount: 50, Language: "fr"},
	}
	sortByPreference(in, []string{"fr", "de"})
	if got, want := channelsOf(in), []string{"fr-big", "fr-small", "de-1", "big", "en"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	sortByPreference(in, nil)
	if got, want := channelsOf(in), []string{"big", "en", "de-1", "fr-big", "fr-small"}; !slices.Equal(got, want) {
		t.Fatalf("no preference: got %v, want %v", got, want)
	}
}

func TestDropWatch_PrefersLanguage(t *testing.T) {
	f := platformtest.NewFake()
	openCampaign(f)
	f.Streams["c1"] = append(f.Streams["c1"], platform.Stream{Channel: "petit", ViewerCount: 12, Language: "fr"})
	r := newRunner(f, frenchFirst(f))
	steps(t, r, 2)
	if s := r.Snapshot(); s.State != StateWatching || s.Channel != "petit" {
		t.Fatalf("want a drop watch on petit, got %+v", s)
	}
}

// languageFake lists petit only while the session asks for French, as a
// directory filtered by language does, and friend only while it asks for
// followed channels.
type languageFake struct{ *platformtest.Fake }

func (f languageFake) ListEligibleChannels(ctx context.Context, s platform.Session, c platform.Campaign) ([]platform.Stream, error) {
	out, err := f.Fake.ListEligibleChannels(ctx, s, c)
	if slices.Contains(s.StreamLanguages, "fr") {
		out = append(out, platform.Stream{Channel: "petit", ViewerCount: 12, Language: "fr"})
	}
	if s.PreferFollowed {
		out = append(out, platform.Stream{Channel: "friend", ViewerCount: 3, Followed: true})
	}
	return out, err
}

// The live check lists with the pick's languages: a small channel found only
// through its language stays watched, and goes once the language is off.
func TestDropWatch_LiveCheckUsesLanguages(t *testing.T) {
	for _, tc := range []struct {
		name string
		off  bool
	}{{"on", false}, {"turned off", true}} {
		t.Run(tc.name, func(t *testing.T) {
			f := platformtest.NewFake()
			openCampaign(f)
			langs := []string{"fr"}
			r := newRunner(f, frenchFirst(f, func(c *Config) {
				c.Backend = languageFake{f}
				c.TickInterval = liveCheckEvery
				c.StreamLanguages = func() []string { return langs }
			}))
			steps(t, r, 2)
			if s := r.Snapshot(); s.Channel != "petit" {
				t.Fatalf("want a drop watch on petit, got %+v", s)
			}
			if tc.off {
				langs = nil
			}
			if err := r.tick(t.Context()); err != nil {
				t.Fatal(err)
			}
			if s := r.Snapshot(); (s.State == StateWatching) == tc.off {
				t.Fatalf("off=%v, got %+v", tc.off, s)
			}
		})
	}
}

// A followed channel goes before a preferred language, and the live check
// lists with the same preference, so the watch stays on it.
func TestDropWatch_PrefersFollowed(t *testing.T) {
	f := platformtest.NewFake()
	openCampaign(f)
	r := newRunner(f, frenchFirst(f, func(c *Config) {
		c.Backend = languageFake{f}
		c.PreferFollowed = func() bool { return true }
		c.TickInterval = time.Hour // every tick runs the live check
	}))
	steps(t, r, 3) // pick, start, tick
	if s := r.Snapshot(); s.State != StateWatching || s.Channel != "friend" || hasCall(f, "Stop:friend") {
		t.Fatalf("want the drop watch kept on friend, got %+v calls=%v", s, f.Calls)
	}
}

// followFlagFake records whether each listing asked for followed channels.
type followFlagFake struct {
	*platformtest.Fake
	asked *[]bool
}

func (f followFlagFake) ListEligibleChannels(ctx context.Context, s platform.Session, c platform.Campaign) ([]platform.Stream, error) {
	*f.asked = append(*f.asked, s.PreferFollowed)
	return f.Fake.ListEligibleChannels(ctx, s, c)
}

// The live check asks for followed channels only while the watch is on one:
// for any other channel the answer could not change anything.
func TestDropWatch_LiveCheckSkipsFollowedOffFollowedWatch(t *testing.T) {
	f := platformtest.NewFake()
	openCampaign(f)
	var asked []bool
	r := newRunner(f, func(c *Config) {
		forceCfg(f)(c)
		c.Backend = followFlagFake{Fake: f, asked: &asked}
		c.PreferFollowed = func() bool { return true }
		c.TickInterval = time.Hour // every tick runs the live check
	})
	steps(t, r, 3) // pick, start, tick
	if s := r.Snapshot(); s.State != StateWatching {
		t.Fatalf("want a drop watch, got %+v", s)
	}
	if !slices.Equal(asked, []bool{true, false}) {
		t.Fatalf("followed asked per listing = %v, want [true false]", asked)
	}
}
