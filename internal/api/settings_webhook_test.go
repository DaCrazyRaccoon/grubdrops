package api

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSettings_WebhookAndNtfySaveAndMask(t *testing.T) {
	ctx := context.Background()
	e := newSettingsEnv(t)
	code, b := e.do("PUT", "/settings", map[string]any{
		"webhook_url": "http://homeassistant.local:8123/api/webhook/s3cret?k=s3cret",
		"ntfy_url":    "https://ntfy.sh/s3cret-topic", "ntfy_token": "tk_s3cret",
	})
	require.Equal(t, 200, code)
	assert.NotContains(t, string(b), "s3cret")
	var got map[string]any
	require.NoError(t, json.Unmarshal(b, &got))
	assert.Equal(t, map[string]any{"configured": true, "url_hint": "http://homeassistant.local:8123/••••"}, got["webhook"])
	assert.Equal(t, map[string]any{"configured": true, "url_hint": "https://ntfy.sh/••••", "token_set": true}, got["ntfy"])

	// Sending the GET body back changes nothing.
	code, _ = e.do("PUT", "/settings", got)
	require.Equal(t, 200, code)
	hook, _ := e.st.WebhookURL(ctx)
	assert.Equal(t, "http://homeassistant.local:8123/api/webhook/s3cret?k=s3cret", hook)

	// Another topic on the same server keeps the token, another server drops it.
	code, _ = e.do("PUT", "/settings", map[string]any{"ntfy_url": "https://NTFY.sh/other"})
	require.Equal(t, 200, code)
	tok, _ := e.st.NtfyToken(ctx)
	assert.Equal(t, "tk_s3cret", tok)
	code, _ = e.do("PUT", "/settings", map[string]any{"ntfy_url": "https://ntfy.example/other"})
	require.Equal(t, 200, code)
	tok, _ = e.st.NtfyToken(ctx)
	assert.Empty(t, tok)

	// Empty disconnects.
	code, b = e.do("PUT", "/settings", map[string]any{"webhook_url": "", "ntfy_url": ""})
	require.Equal(t, 200, code)
	require.NoError(t, json.Unmarshal(b, &got))
	assert.Equal(t, false, got["webhook"].(map[string]any)["configured"])
	assert.Equal(t, false, got["ntfy"].(map[string]any)["configured"])
}

func TestSettings_WebhookAndNtfyInvalid(t *testing.T) {
	e := newSettingsEnv(t)
	for _, body := range []map[string]any{
		{"webhook_url": "homeassistant.local/x"},
		{"webhook_url": "file:///etc/passwd"},
		{"ntfy_url": "https://ntfy.sh"},
		{"ntfy_url": "https://ntfy.sh/a/b"},
		{"ntfy_token": "a b"},
	} {
		code, _ := e.do("PUT", "/settings", body)
		assert.Equal(t, 400, code, body)
	}
	assert.Equal(t, 0, e.updates)
}

func TestSettings_NotifyTestNewTargets(t *testing.T) {
	e := newSettingsEnv(t)
	for _, target := range []string{"webhook", "ntfy"} {
		code, _ := e.do("POST", "/settings/notify-test?target="+target, nil)
		assert.Equal(t, 400, code, "not connected")
	}
	require.NoError(t, e.st.SetNtfyURL(context.Background(), "https://ntfy.sh/x"))
	code, _ := e.do("POST", "/settings/notify-test?target=ntfy", nil)
	assert.Equal(t, 204, code)
	code, _ = e.do("POST", "/settings/notify-test?target=webhook", nil)
	assert.Equal(t, 400, code)
	code, _ = e.do("POST", "/settings/notify-test", nil)
	assert.Equal(t, 204, code, "no target needs any one service")
}
