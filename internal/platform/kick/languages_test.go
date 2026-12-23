package kick

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grubdrops/grubdrops/internal/platform"
)

const rustDir = "https://web.kick.com/api/v1/livestreams?limit=24&sort=viewer_count_desc&category_id=13"

func rustEntries(slugs ...string) fakeResp {
	rows := make([]string, len(slugs))
	for i, s := range slugs {
		rows[i] = fmt.Sprintf(`{"viewer_count":%d,"channel":{"slug":"%s"},"category":{"name":"Rust","slug":"rust"}}`, 100-i, s)
	}
	return fakeResp{200, `{"data":{"livestreams":[` + strings.Join(rows, ",") + `]}}`}
}

func rustLive(f *fakeDoer, slugs ...string) {
	for i, s := range slugs {
		f.resp["https://kick.com/api/v2/channels/"+s+"/livestream"] = fakeResp{200, fmt.Sprintf(`{"data":{"id":%d,"viewer_count":10,"categories":[{"name":"Rust"}]}}`, i+1)}
	}
}

// Preferred languages reorder the participating channels ahead of the probe
// cap. A channel outside the pool is not known to count, so it stays out.
func TestKickLanguages_ReorderThePool(t *testing.T) {
	var chans, slugs []string
	for i := range 15 {
		s := fmt.Sprintf("chan%d", i)
		slugs = append(slugs, s)
		chans = append(chans, fmt.Sprintf(`{"slug":"%s","id":"%d"}`, s, i+100))
	}
	f := &fakeDoer{resp: map[string]fakeResp{
		"https://web.kick.com/api/v1/drops/campaigns": {200, `{"data":[{"id":"c1","category":{"id":13,"name":"Rust","slug":"rust"},"status":"active",
			"channels":[` + strings.Join(chans, ",") + `],"rewards":[{"id":"b1","required_units":60}]}]}`},
		rustDir + "&language=fr": rustEntries("Chan14", "outsider"),
		rustDir + "&language=ja": {500, `{}`},
	}}
	rustLive(f, slugs...)
	b := withFake(f)
	_, err := b.ListActiveCampaigns(context.Background(), sess("acc1"))
	require.NoError(t, err)

	s := sess("acc1")
	s.StreamLanguages = []string{"ja", "fr"}
	out, err := b.ListEligibleChannels(context.Background(), s, platform.Campaign{ID: "c1", Game: "Rust"})
	require.NoError(t, err)
	require.Len(t, out, 12)
	assert.Equal(t, "chan14", out[0].Channel)
	assert.Equal(t, "fr", out[0].Language)
	assert.Equal(t, "chan0", out[1].Channel)
	assert.Empty(t, out[1].Language)
	for _, st := range out {
		assert.NotEqual(t, "outsider", st.Channel)
	}
}

// With no known participants, the directory fallback tries the preferred
// languages first. Only the unfiltered directory joins the category pool, so
// a channel found through its language is gone once the setting is off.
func TestKickLanguages_DirectoryFallback(t *testing.T) {
	f := &fakeDoer{resp: map[string]fakeResp{
		"https://web.kick.com/api/v1/drops/campaigns": {200, `{"data":[
			{"id":"c1","category":{"id":13,"name":"Rust","slug":"rust"},"status":"active","rewards":[{"id":"b1","required_units":60}]}]}`},
		rustDir:                  rustEntries("big", "petit"),
		rustDir + "&language=fr": rustEntries("solo", "petit"),
	}}
	rustLive(f, "big", "petit", "solo")
	b := withFake(f)
	_, err := b.ListActiveCampaigns(context.Background(), sess("acc1"))
	require.NoError(t, err)

	s := sess("acc1")
	s.StreamLanguages = []string{"fr"}
	out, err := b.ListEligibleChannels(context.Background(), s, platform.Campaign{ID: "c1", Game: "Rust"})
	require.NoError(t, err)
	require.Len(t, out, 3)
	assert.Equal(t, "solo", out[0].Channel)
	assert.Equal(t, "fr", out[0].Language)
	assert.Equal(t, "petit", out[1].Channel)
	assert.Equal(t, "big", out[2].Channel)

	out, err = b.ListEligibleChannels(context.Background(), sess("acc1"), platform.Campaign{ID: "c1", Game: "Rust"})
	require.NoError(t, err)
	for _, st := range out {
		assert.NotEqual(t, "solo", st.Channel)
		assert.Empty(t, st.Language)
	}
}
