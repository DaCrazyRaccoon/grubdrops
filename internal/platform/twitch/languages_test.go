package twitch

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grubdrops/grubdrops/internal/platform"
)

func dirEdges(viewers int, logins ...string) string {
	edges := make([]string, len(logins))
	for i, l := range logins {
		edges[i] = fmt.Sprintf(`{"node":{"id":"b-%s","viewersCount":%d,"game":{"id":"263490","displayName":"Rust"},"broadcaster":{"id":"id-%s","login":"%s"}}}`, l, viewers-i, l, l)
	}
	return `{"data":{"game":{"streams":{"edges":[` + strings.Join(edges, ",") + `]}}}}`
}

func languagesOf(ss []platform.Stream) map[string]string {
	out := map[string]string{}
	for _, s := range ss {
		out[s.Channel] = s.Language
	}
	return out
}

// An open campaign asks for each preferred language on its own, since a small
// language is missing from the busiest channels. One failing leaves the rest.
func TestListEligible_OpenCampaignAddsLanguages(t *testing.T) {
	var mu sync.Mutex // language requests run side by side
	var asked []string
	srv := fakeGQL(t, map[string]func(map[string]any) string{
		"GameSlug": func(map[string]any) string { return `{"data":{"game":{"slug":"rust"}}}` },
		"DirectoryPage_Game": func(v map[string]any) string {
			langs := v["options"].(map[string]any)["broadcasterLanguages"].([]any)
			key := strings.Trim(fmt.Sprint(langs), "[]")
			mu.Lock()
			asked = append(asked, key)
			mu.Unlock()
			switch key {
			case "":
				return dirEdges(9000, "big", "grand")
			case "FR":
				return dirEdges(8000, "grand", "petit")
			}
			return `{"errors":[{"message":"boom"}]}`
		},
	})
	defer srv.Close()

	b := newForTest(srv.URL)
	camp := platform.Campaign{ID: "c", Platform: "twitch", Game: "Rust", GameID: "263490"}
	out, err := b.ListEligibleChannels(context.Background(), platform.Session{AccessToken: "tok", StreamLanguages: []string{"fr", "zh"}}, camp)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"", "FR", "ZH ZH_HK"}, asked)
	assert.Equal(t, map[string]string{"big": "", "grand": "fr", "petit": "fr"}, languagesOf(out))

	asked = nil
	_, err = b.ListEligibleChannels(context.Background(), platform.Session{AccessToken: "tok"}, camp)
	require.NoError(t, err)
	assert.Equal(t, []string{""}, asked, "no preference costs no request")
}

// A restricted campaign only labels its own live channels.
func TestListEligible_AllowListTagsLanguages(t *testing.T) {
	srv := fakeGQL(t, map[string]func(map[string]any) string{
		"VideoPlayerStreamInfoOverlayChannel": func(v map[string]any) string {
			return fmt.Sprintf(`{"data":{"user":{"id":"1","login":"%s","stream":{"id":"2","viewersCount":5,"game":{"id":"263490","displayName":"Rust"}}}}}`, v["channel"])
		},
		"ChannelLanguages": func(v map[string]any) string {
			assert.Equal(t, []any{"one", "two", "gone"}, v["logins"])
			return `{"data":{"users":[{"login":"one","broadcastSettings":{"language":"EN"}},{"login":"two","broadcastSettings":{"language":"ZH_HK"}},null]}}`
		},
	})
	defer srv.Close()

	b := newForTest(srv.URL)
	b.setAllowedLogins("c", []string{"one", "two", "gone"})
	out, err := b.ListEligibleChannels(context.Background(), platform.Session{AccessToken: "tok", StreamLanguages: []string{"zh"}}, platform.Campaign{ID: "c", Game: "Rust"})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"one": "en", "two": "zh", "gone": ""}, languagesOf(out))
}
