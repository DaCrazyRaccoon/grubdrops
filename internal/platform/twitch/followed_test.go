package twitch

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grubdrops/grubdrops/internal/platform"
)

func followedOf(ss []platform.Stream) map[string]bool {
	out := map[string]bool{}
	for _, s := range ss {
		out[s.Channel] = s.Followed
	}
	return out
}

const followedAnswer = `{"data":{"currentUser":{"followedLiveUsers":{"edges":[
	{"node":{"id":"1","login":"big","stream":{"id":"b1","viewersCount":900,"game":{"id":"263490","displayName":"Rust"}}}},
	{"node":{"id":"2","login":"friend","stream":{"id":"b2","viewersCount":7,"game":{"id":"263490","displayName":"Rust"}}}},
	{"node":{"id":"3","login":"nodrops","stream":{"id":"b3","viewersCount":8,"game":{"id":"263490","displayName":"Rust"}}}},
	{"node":{"id":"4","login":"chess","stream":{"id":"b4","viewersCount":99,"game":{"id":"743","displayName":"Chess"}}}},
	{"node":{"id":"5","login":"ended","stream":null}}]}}}}`

func TestListEligible_FollowedChannels(t *testing.T) {
	follows, drops := 0, 0
	answer := followedAnswer
	srv := fakeGQL(t, map[string]func(map[string]any) string{
		"GameSlug":           func(map[string]any) string { return `{"data":{"game":{"slug":"rust"}}}` },
		"DirectoryPage_Game": func(map[string]any) string { return dirEdges(900, "big", "grand") },
		"FollowedLive":       func(map[string]any) string { follows++; return answer },
		"DropsHighlightService_AvailableDrops": func(v map[string]any) string {
			drops++
			if v["channelID"] == "2" {
				return `{"data":{"channel":{"viewerDropCampaigns":[{"id":"c","timeBasedDrops":[{"id":"d1"}]}]}}}`
			}
			return `{"data":{"channel":{"viewerDropCampaigns":[{"id":"x","timeBasedDrops":[{"id":"other"}]}]}}}`
		},
	})
	defer srv.Close()
	ctx := context.Background()
	camp := platform.Campaign{ID: "c", Platform: "twitch", Game: "Rust", GameID: "263490", Benefits: []platform.DropBenefit{{ID: "d1"}}}
	on := platform.Session{AccessToken: "tok", PreferFollowed: true}

	b := newForTest(srv.URL)
	out, err := b.ListEligibleChannels(ctx, on, camp)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"big": true, "grand": false, "friend": true}, followedOf(out),
		"only a followed channel serving the drop is added")
	assert.Equal(t, 1, follows)
	assert.Equal(t, 2, drops, "the other game and the listed channel are not asked")

	repeat := camp
	repeat.Kind = platform.KindRepeat
	out, err = b.ListEligibleChannels(ctx, on, repeat)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"big": true, "grand": false}, followedOf(out), "nothing joins a repeatable campaign")

	follows = 0
	out, err = b.ListEligibleChannels(ctx, platform.Session{AccessToken: "tok"}, camp)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"big": false, "grand": false}, followedOf(out), "off")
	assert.Zero(t, follows, "off asks nothing")

	answer = `{"data":{"currentUser":null}}`
	out, err = b.ListEligibleChannels(ctx, on, camp)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"big": false, "grand": false}, followedOf(out), "a failed lookup picks as before")
}

// A restricted campaign never gains a followed channel outside its list.
func TestListEligible_FollowedOnAllowList(t *testing.T) {
	srv := fakeGQL(t, map[string]func(map[string]any) string{
		"VideoPlayerStreamInfoOverlayChannel": func(v map[string]any) string {
			return `{"data":{"user":{"id":"1","login":"` + v["channel"].(string) + `","stream":{"id":"2","viewersCount":5,"game":{"id":"263490","displayName":"Rust"}}}}}`
		},
		"FollowedLive": func(map[string]any) string { return followedAnswer },
	})
	defer srv.Close()
	b := newForTest(srv.URL)
	b.setAllowedLogins("c", []string{"big", "stranger"})
	out, err := b.ListEligibleChannels(context.Background(), platform.Session{AccessToken: "tok", PreferFollowed: true},
		platform.Campaign{ID: "c", Game: "Rust", GameID: "263490", Benefits: []platform.DropBenefit{{ID: "d1"}}})
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"big": true, "stranger": false}, followedOf(out))
}
