package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type postCall struct {
	path string
	auth string
	body map[string]any
}

// postServer records each POST and answers with status.
func postServer(t *testing.T, status int) (*httptest.Server, *[]postCall) {
	t.Helper()
	calls := &[]postCall{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := postCall{path: r.URL.RequestURI(), auth: r.Header.Get("Authorization")}
		assert.Equal(t, http.MethodPost, r.Method)
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&c.body))
		*calls = append(*calls, c)
		if status == http.StatusFound {
			w.Header().Set("Location", "/login")
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv, calls
}

func claimFields() map[string]any {
	return map[string]any{
		"platform": "twitch", "game": "Rust", "campaign": "Holiday", "drop": "Tempered AK",
		"account_label": "main", "channel": "oilrats", "cur_min": 119, "req_min": 120,
		"image": "https://cdn.example/ak.png",
	}
}

func testReport() *SummaryReport {
	return &SummaryReport{
		Day: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC), Minutes: 125,
		Accounts: []SummaryAccount{{Label: "main", Platform: "twitch", Minutes: 125}},
		Drops: []SummaryDrop{
			{Game: "Rust", Drop: "Tempered AK", Platform: "twitch", Account: "main"},
			{Game: "Rust", Drop: "Hoodie", Platform: "twitch", Account: "alt"},
		},
	}
}

func TestWebhook_PostsEvent(t *testing.T) {
	srv, calls := postServer(t, http.StatusNoContent)
	w := NewWebhook(srv.URL+"/hook?key=1", nil, nil)
	require.NoError(t, w.Notify(context.Background(), EventClaim, claimFields()))
	require.Len(t, *calls, 1)
	c := (*calls)[0]
	assert.Equal(t, "/hook?key=1", c.path)
	assert.Equal(t, "claim", c.body["event"])
	assert.Equal(t, false, c.body["alert"])
	assert.Equal(t, "Tempered AK", c.body["title"])
	assert.Equal(t, "Rust · Twitch\nAccount: main\nChannel: oilrats\nCampaign: Holiday\nClaimed 120/120 min", c.body["message"])
	_, err := time.Parse(time.RFC3339, c.body["time"].(string))
	assert.NoError(t, err)
	data := c.body["data"].(map[string]any)
	assert.Equal(t, "Rust", data["game"])
	assert.Equal(t, 119.0, data["cur_min"], "data keeps the raw fields")
}

func TestWebhook_SummaryAndErrorData(t *testing.T) {
	srv, calls := postServer(t, http.StatusOK)
	w := NewWebhook(srv.URL, nil, nil)
	require.NoError(t, w.Notify(context.Background(), EventSummary, map[string]any{"title": "Daily summary", "msg": "x", FieldReport: testReport()}))
	require.NoError(t, w.Notify(context.Background(), EventError, map[string]any{"account": "a1", "err": context.DeadlineExceeded}))
	report := (*calls)[0].body["data"].(map[string]any)["report"].(map[string]any)
	assert.Equal(t, "2026-12-21", report["day"])
	assert.Equal(t, map[string]any{"account": "main", "platform": "twitch", "minutes": 125.0}, report["accounts"].([]any)[0])
	assert.Len(t, report["drops"], 2)
	e := (*calls)[1].body
	assert.Equal(t, true, e["alert"])
	assert.Equal(t, "account: a1\nerr: context deadline exceeded", e["message"])
	assert.Equal(t, "context deadline exceeded", e["data"].(map[string]any)["err"])
}

func TestWebhook_FilterAndFailures(t *testing.T) {
	ctx := context.Background()
	srv, calls := postServer(t, http.StatusFound)
	f := &VerbosityFilter{Allow: map[string]bool{EventClaim: true}}
	w := NewWebhook(srv.URL+"/s3cret", f, nil)
	require.NoError(t, w.Notify(ctx, EventProgress, claimFields()))
	assert.Empty(t, *calls)
	assert.False(t, w.Enabled(ctx, EventProgress))
	assert.True(t, w.Enabled(ctx, EventClaim))

	// A redirect is a failure: following it would drop the body.
	assert.ErrorContains(t, w.Notify(ctx, EventClaim, claimFields()), "302")
	assert.Len(t, *calls, 1)

	srv.Close()
	err := w.Notify(ctx, EventClaim, claimFields())
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "s3cret")
}

func TestNtfy_Publishes(t *testing.T) {
	srv, calls := postServer(t, http.StatusOK)
	n := NewNtfy(srv.URL+"/my-topic", "tk_abc", nil, nil)
	require.NoError(t, n.Notify(context.Background(), EventClaim, claimFields()))
	require.NoError(t, n.Notify(context.Background(), EventAuth, map[string]any{"account": "a1"}))
	require.NoError(t, n.Notify(context.Background(), EventRewardCode, map[string]any{"title": "Código", "code": "ABC", "redeem_url": "https://redeem.example/x"}))
	c := (*calls)[0]
	assert.Equal(t, "/", c.path, "JSON goes to the server root")
	assert.Equal(t, "Bearer tk_abc", c.auth)
	assert.Equal(t, "my-topic", c.body["topic"])
	assert.Equal(t, "Tempered AK", c.body["title"])
	assert.Equal(t, "https://twitch.tv/oilrats", c.body["click"])
	assert.Equal(t, "https://cdn.example/ak.png", c.body["icon"])
	assert.NotContains(t, c.body, "priority")
	assert.Equal(t, 4.0, (*calls)[1].body["priority"], "alerts stand out")
	assert.Equal(t, "https://redeem.example/x", (*calls)[2].body["click"])
	assert.Contains(t, (*calls)[2].body["message"], "Code: ABC")
}

func TestNtfy_RefusedAndLong(t *testing.T) {
	srv, calls := postServer(t, http.StatusForbidden)
	n := NewNtfy(srv.URL+"/my-topic", "tk_abc", nil, nil)
	err := n.Notify(context.Background(), EventSummary, map[string]any{"msg": strings.Repeat("é", 5000)})
	require.ErrorContains(t, err, "403")
	assert.NotContains(t, err.Error(), "tk_abc")
	assert.Empty(t, (*calls)[0].body["priority"])
	msg := (*calls)[0].body["message"].(string)
	assert.LessOrEqual(t, len(msg), ntfyMessageLimit)
	assert.True(t, utf8.ValidString(msg))
	assert.True(t, strings.HasSuffix(msg, "…"))
}

func TestParseNtfyURL(t *testing.T) {
	s, topic, ok := ParseNtfyURL(" https://ntfy.sh/my-topic/ ")
	assert.True(t, ok)
	assert.Equal(t, "https://ntfy.sh/", s)
	assert.Equal(t, "my-topic", topic)
	for _, bad := range []string{"", "ntfy.sh/x", "https://ntfy.sh", "https://ntfy.sh/a/b", "https://ntfy.sh/a%20b", "https://ntfy.sh/a?x=1", "https://u:p@ntfy.sh/a", "ftp://ntfy.sh/a"} {
		_, _, ok := ParseNtfyURL(bad)
		assert.False(t, ok, bad)
	}
}

func TestPlainSummary(t *testing.T) {
	title, body := plainText(EventSummary, map[string]any{FieldReport: testReport()})
	assert.Equal(t, "Daily summary", title)
	assert.Equal(t, "2026-12-21\nWatch time: 2h 05m\n- Twitch · main: 2h 05m\nDrops claimed: 2\n\nRust (2)\n- Tempered AK · main\n- Hoodie · alt", body)
}

func TestLocalServersSkipTheProxy(t *testing.T) {
	proxy := &http.Transport{}
	for url, local := range map[string]bool{
		"http://192.168.1.10:8123/x": true, "http://127.0.0.1/x": true, "http://[fd00::1]/x": true,
		"http://ntfy/x": true, "http://homeassistant.local:8123/x": true, "https://hub.home.arpa/x": true,
		"https://ntfy.sh/x": false, "https://8.8.8.8/x": false, "https://[2606:4700::1]/x": false, "https://local.example.com/x": false,
	} {
		assert.Equal(t, local, isLocalURL(url), url)
		assert.Equal(t, !local, NewWebhook(url, nil, proxy).HTTP.Transport != nil, url)
	}
}
