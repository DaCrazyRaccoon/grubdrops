package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/grubdrops/grubdrops/internal/netutil"
	"github.com/grubdrops/grubdrops/internal/notify"
	"github.com/grubdrops/grubdrops/internal/platform"
	"github.com/grubdrops/grubdrops/internal/store"
	"github.com/grubdrops/grubdrops/internal/timeutil"
)

var webhookPrefixes = []string{
	"https://discord.com/api/webhooks/",
	"https://discordapp.com/api/webhooks/",
}

var (
	telegramTokenRe = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]+$`)
	telegramChatRe  = regexp.MustCompile(`^(-?[0-9]+|@[A-Za-z0-9_]{5,})$`)
	ntfyTokenRe     = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,200}$`)
)

func (s *server) routesSettings(r chi.Router) {
	r.Get("/settings", s.getSettings)
	r.Put("/settings", s.putSettings)
	r.Post("/settings/notify-test", s.notifyTest)
	r.Post("/settings/proxy-test", s.proxyTest)
}

type settingsDiscord struct {
	Configured  bool   `json:"configured"`
	WebhookHint string `json:"webhook_hint"`
}

type settingsTelegram struct {
	Configured bool   `json:"configured"`
	TokenHint  string `json:"token_hint"`
	ChatID     string `json:"chat_id"`
}

// settingsWebhook is the generic webhook. URLHint keeps the host only: the
// path or query often holds the secret.
type settingsWebhook struct {
	Configured bool   `json:"configured"`
	URLHint    string `json:"url_hint"`
}

// settingsNtfy is the ntfy topic. The topic name is hidden too, since anyone
// who knows a public one can read it.
type settingsNtfy struct {
	Configured bool   `json:"configured"`
	URLHint    string `json:"url_hint"`
	TokenSet   bool   `json:"token_set"`
}

type settingsNotify struct {
	Claim        bool `json:"claim"`
	Auth         bool `json:"auth"`
	Errors       bool `json:"errors"`
	DailySummary bool `json:"daily_summary"`
	Progress     bool `json:"progress"`
	Canary       bool `json:"canary"`
	RewardCodes  bool `json:"reward_codes"`
}

// settingsProxy is the outbound proxy. URL hides any password.
type settingsProxy struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
}

type settingsCanary struct {
	TwitchChannel string `json:"twitch_channel"`
	KickChannel   string `json:"kick_channel"`
	IntervalSec   int    `json:"interval_sec"` // 0 = off
}

// settingsSleep is the daily sleep window. Start and End are "HH:MM" in the
// display timezone; an End at or before Start crosses midnight.
type settingsSleep struct {
	Enabled bool   `json:"enabled"`
	Start   string `json:"start"`
	End     string `json:"end"`
	// JitterMin is how far, in minutes, each account's start and end shift
	// each day, 0 to 120. 0 keeps the set times.
	JitterMin int `json:"jitter_min"`
}

// settingsSSO reports the OIDC SSO config, which comes from the env. It
// carries no secrets: the client ID, secret and allowlist entries stay on the
// server, only their counts and the issuer's host name go out.
type settingsSSO struct {
	Enabled       bool   `json:"enabled"`
	Name          string `json:"name"`
	IssuerHost    string `json:"issuer_host"`
	AllowedEmails int    `json:"allowed_emails"`
	AllowedGroups int    `json:"allowed_groups"`
}

type settingsBody struct {
	Language   string `json:"language"`
	TimeFormat string `json:"time_format"`
	Theme      string `json:"theme"`
	Timezone   string `json:"timezone"`
	// ZoneEffective is the zone the server resolves; Local is reported as UTC.
	ZoneEffective string           `json:"zone_effective"`
	Discord       settingsDiscord  `json:"discord"`
	Telegram      settingsTelegram `json:"telegram"`
	Webhook       settingsWebhook  `json:"webhook"`
	Ntfy          settingsNtfy     `json:"ntfy"`
	Notify        settingsNotify   `json:"notify"`
	UpdateAuto    bool             `json:"update_auto"`
	PriorityMode  string           `json:"priority_mode"`
	// ScanIntervalMin is how often accounts check for new campaigns.
	ScanIntervalMin int  `json:"scan_interval_min"`
	Preempt         bool `json:"preempt"`
	// PreferFollowed picks followed Twitch channels first. Read at each
	// channel pick.
	PreferFollowed bool `json:"prefer_followed"`
	// StreamLanguages are the preferred stream languages, first choice
	// first. Read at each channel pick.
	StreamLanguages []string `json:"stream_languages"`
	// FollowRaids joins raids from the watched Twitch channel. Read live.
	FollowRaids bool `json:"follow_raids"`
	// WatchStreak serves each new Points watch broadcast its Twitch watch
	// streak first. Read at each force pick and recheck.
	WatchStreak bool `json:"watch_streak"`
	// StreaksOverDrops lets a Twitch drop watch leave for a Points watch
	// channel owed its watch streak, for accounts left at default. Read at
	// each check.
	StreaksOverDrops bool `json:"streaks_over_drops"`
	// SecondStream makes a Twitch Points watch watch a second channel too.
	// Read live.
	SecondStream bool `json:"second_stream"`
	// KickDailyReward claims the Kick daily reward once it is ready. Read at
	// each check.
	KickDailyReward bool `json:"kick_daily_reward"`
	// ExpShareCatalog lets TV-login Twitch accounts mine the campaigns an
	// Android login sees. Experimental; read at each scan.
	ExpShareCatalog bool `json:"exp_share_catalog"`
	// ShareCatalogAvailable reports an enabled Android Twitch login to share
	// from and an enabled TV one to share with. Read-only.
	ShareCatalogAvailable bool `json:"share_catalog_available"`
	// Proxy, KickWatchMode and the canary interval apply after a restart.
	Proxy           settingsProxy `json:"proxy"`
	KickWatchMode   string        `json:"kick_watch_mode"`
	NotifyAvatarURL string        `json:"notify_avatar_url"`
	// The mention IDs are numeric user IDs pinged on error notifications.
	DiscordMentionID  string         `json:"discord_mention_id"`
	TelegramMentionID string         `json:"telegram_mention_id"`
	Canary            settingsCanary `json:"canary"`
	Sleep             settingsSleep  `json:"sleep"`
	SSO               settingsSSO    `json:"sso"`
	// PasswordLoginDisabled is the stored setting. It takes effect only
	// while SSO is enabled.
	PasswordLoginDisabled bool `json:"password_login_disabled"`
}

var (
	proxySchemes = []string{"http", "https", "socks5"}
	channelRe    = regexp.MustCompile(`^[A-Za-z0-9_]{0,25}$`)
)

// validProxy accepts an empty value, which clears the proxy.
func validProxy(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" {
		return true
	}
	u, err := url.Parse(v)
	return err == nil && oneOf(u.Scheme, proxySchemes...) && u.Host != ""
}

func validAvatar(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" {
		return true
	}
	u, err := url.Parse(v)
	return err == nil && u.Scheme == "https" && u.Host != ""
}

// webhookHint keeps the URL up to /webhooks/ and hides the id and token.
func webhookHint(url string) string {
	const marker = "/webhooks/"
	if i := strings.Index(url, marker); i >= 0 {
		return url[:i+len(marker)] + "••••"
	}
	return "••••"
}

// hostHint keeps a URL's scheme and host and hides the rest.
func hostHint(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "••••"
	}
	return u.Scheme + "://" + u.Host + "/••••"
}

// validHTTPURL accepts any http or https URL, or empty to clear the setting.
// The local network is allowed: that is where Home Assistant usually runs.
func validHTTPURL(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" {
		return true
	}
	u, err := url.Parse(v)
	return err == nil && oneOf(u.Scheme, "http", "https") && u.Hostname() != ""
}

// validNtfyURL accepts a topic address, or empty to clear the setting.
func validNtfyURL(v string) bool {
	if strings.TrimSpace(v) == "" {
		return true
	}
	_, _, ok := notify.ParseNtfyURL(v)
	return ok
}

// tokenHint keeps the bot id before the colon and hides the secret.
func tokenHint(token string) string {
	if i := strings.IndexByte(token, ':'); i > 0 {
		return token[:i+1] + "••••"
	}
	return "••••"
}

// telegramEffective is the stored Telegram token and chat ID, each falling
// back to its env default.
func (s *server) telegramEffective(ctx context.Context) (token, chat string, storedToken bool, err error) {
	st := s.d.Settings
	if token, err = st.TelegramBotToken(ctx); err != nil {
		return "", "", false, err
	}
	storedToken = token != ""
	if token == "" {
		token = s.d.TelegramTokenFallback
	}
	if chat, err = st.TelegramChatID(ctx); err != nil {
		return "", "", false, err
	}
	if chat == "" {
		chat = s.d.TelegramChatFallback
	}
	return token, chat, storedToken, nil
}

func (s *server) loadSettings(ctx context.Context) (settingsBody, error) {
	st := s.d.Settings
	var b settingsBody
	var err error
	if b.Language, err = st.UILanguage(ctx); err != nil {
		return b, err
	}
	if b.TimeFormat, err = st.UITimeFormat(ctx); err != nil {
		return b, err
	}
	if b.Theme, err = st.UITheme(ctx); err != nil {
		return b, err
	}
	if b.Timezone, err = st.Timezone(ctx); err != nil {
		return b, err
	}
	if b.PriorityMode, err = st.PriorityMode(ctx); err != nil {
		return b, err
	}
	if b.ScanIntervalMin, err = st.ScanIntervalMin(ctx); err != nil {
		return b, err
	}
	if b.Preempt, err = st.Preempt(ctx); err != nil {
		return b, err
	}
	if b.PreferFollowed, err = st.PreferFollowed(ctx); err != nil {
		return b, err
	}
	if b.StreamLanguages, err = st.StreamLanguages(ctx); err != nil {
		return b, err
	}
	if b.StreamLanguages == nil {
		b.StreamLanguages = []string{}
	}
	if b.FollowRaids, err = st.FollowRaids(ctx); err != nil {
		return b, err
	}
	if b.WatchStreak, err = st.WatchStreak(ctx); err != nil {
		return b, err
	}
	if b.StreaksOverDrops, err = st.StreaksOverDrops(ctx); err != nil {
		return b, err
	}
	if b.SecondStream, err = st.SecondStream(ctx); err != nil {
		return b, err
	}
	if b.KickDailyReward, err = st.KickDailyReward(ctx); err != nil {
		return b, err
	}
	if b.ExpShareCatalog, err = st.ExpShareCatalog(ctx); err != nil {
		return b, err
	}
	b.ShareCatalogAvailable = s.d.ShareCatalogReady != nil && s.d.ShareCatalogReady(ctx)
	if b.Proxy.Enabled, err = st.ProxyEnabled(ctx); err != nil {
		return b, err
	}
	proxy, err := st.ProxyURL(ctx)
	if err != nil {
		return b, err
	}
	b.Proxy.URL = netutil.MaskProxyURL(proxy)
	if b.KickWatchMode, err = st.KickWatchMode(ctx); err != nil {
		return b, err
	}
	if b.NotifyAvatarURL, err = st.NotifyAvatarURL(ctx); err != nil {
		return b, err
	}
	if b.DiscordMentionID, err = st.DiscordMentionID(ctx); err != nil {
		return b, err
	}
	if b.TelegramMentionID, err = st.TelegramMentionID(ctx); err != nil {
		return b, err
	}
	if b.Canary.TwitchChannel, err = st.CanaryTwitchChannel(ctx); err != nil {
		return b, err
	}
	if b.Canary.KickChannel, err = st.CanaryKickChannel(ctx); err != nil {
		return b, err
	}
	if b.Canary.IntervalSec, err = st.CanaryIntervalSec(ctx); err != nil {
		return b, err
	}
	sleep, err := st.SleepWindow(ctx)
	if err != nil {
		return b, err
	}
	b.Sleep = settingsSleep{Enabled: sleep.Enabled, Start: sleep.Start, End: sleep.End, JitterMin: sleep.JitterMin}
	b.SSO.Enabled = s.ssoOn()
	if s.d.OIDC != nil {
		b.SSO.Name = s.d.OIDC.Name()
		if u, err := url.Parse(s.d.OIDC.Issuer()); err == nil {
			b.SSO.IssuerHost = u.Hostname()
		}
		b.SSO.AllowedEmails = len(s.d.OIDC.AllowedEmails())
		b.SSO.AllowedGroups = len(s.d.OIDC.AllowedGroups())
	}
	if b.PasswordLoginDisabled, err = st.PasswordLoginDisabled(ctx); err != nil {
		return b, err
	}
	b.ZoneEffective = s.overviewZone().String()
	if b.ZoneEffective == "Local" {
		b.ZoneEffective = "UTC"
	}
	hook, err := st.GlobalDiscordWebhook(ctx)
	if err != nil {
		return b, err
	}
	b.Discord.Configured = hook != "" || s.d.WebhookFallback != ""
	if hook != "" {
		b.Discord.WebhookHint = webhookHint(hook)
	}
	token, chat, storedToken, err := s.telegramEffective(ctx)
	if err != nil {
		return b, err
	}
	b.Telegram.Configured = token != "" && chat != ""
	if storedToken {
		b.Telegram.TokenHint = tokenHint(token)
	}
	b.Telegram.ChatID = chat
	webhook, err := st.WebhookURL(ctx)
	if err != nil {
		return b, err
	}
	if webhook != "" {
		b.Webhook = settingsWebhook{Configured: true, URLHint: hostHint(webhook)}
	}
	ntfy, err := st.NtfyURL(ctx)
	if err != nil {
		return b, err
	}
	if ntfy != "" {
		ntfyToken, err := st.NtfyToken(ctx)
		if err != nil {
			return b, err
		}
		b.Ntfy = settingsNtfy{Configured: true, URLHint: hostHint(ntfy), TokenSet: ntfyToken != ""}
	}
	b.Notify.Claim, b.Notify.Progress, b.Notify.Auth, b.Notify.Errors, b.Notify.Canary = st.NotifyKinds(ctx)
	if b.Notify.DailySummary, err = st.NotifyDailySummary(ctx); err != nil {
		return b, err
	}
	if b.Notify.RewardCodes, err = st.NotifyRewardCodes(ctx); err != nil {
		return b, err
	}
	b.UpdateAuto, err = st.UpdateAuto(ctx)
	return b, err
}

func (s *server) getSettings(w http.ResponseWriter, r *http.Request) {
	b, err := s.loadSettings(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusOK, b)
}

type settingsPut struct {
	Language   *string `json:"language"`
	TimeFormat *string `json:"time_format"`
	Theme      *string `json:"theme"`
	Timezone   *string `json:"timezone"`
	// PriorityMode is ordered or ending_soonest.
	PriorityMode *string `json:"priority_mode"`
	// ZoneEffective is accepted so a client can send the GET body back. Ignored.
	ZoneEffective json.RawMessage `json:"zone_effective"`
	// Discord is accepted so a client can send the GET body back. Ignored.
	Discord        json.RawMessage `json:"discord"`
	DiscordWebhook *string         `json:"discord_webhook"`
	// Telegram is accepted so a client can send the GET body back. Ignored.
	Telegram         json.RawMessage `json:"telegram"`
	TelegramBotToken *string         `json:"telegram_bot_token"`
	TelegramChatID   *string         `json:"telegram_chat_id"`
	// Webhook and Ntfy are accepted so a client can send the GET body back.
	// Ignored.
	Webhook    json.RawMessage `json:"webhook"`
	WebhookURL *string         `json:"webhook_url"`
	Ntfy       json.RawMessage `json:"ntfy"`
	NtfyURL    *string         `json:"ntfy_url"`
	NtfyToken  *string         `json:"ntfy_token"`
	Notify     *struct {
		Claim        *bool `json:"claim"`
		Auth         *bool `json:"auth"`
		Errors       *bool `json:"errors"`
		DailySummary *bool `json:"daily_summary"`
		Progress     *bool `json:"progress"`
		Canary       *bool `json:"canary"`
		RewardCodes  *bool `json:"reward_codes"`
	} `json:"notify"`
	UpdateAuto      *bool `json:"update_auto"`
	ScanIntervalMin *int  `json:"scan_interval_min"`
	Preempt         *bool `json:"preempt"`
	PreferFollowed  *bool `json:"prefer_followed"`
	// StreamLanguages replaces the list; [] clears it.
	StreamLanguages  *[]string `json:"stream_languages"`
	FollowRaids      *bool     `json:"follow_raids"`
	WatchStreak      *bool     `json:"watch_streak"`
	StreaksOverDrops *bool     `json:"streaks_over_drops"`
	SecondStream     *bool     `json:"second_stream"`
	KickDailyReward  *bool     `json:"kick_daily_reward"`
	ExpShareCatalog  *bool     `json:"exp_share_catalog"`
	// ShareCatalogAvailable is accepted so a client can send the GET body
	// back. Ignored.
	ShareCatalogAvailable json.RawMessage `json:"share_catalog_available"`
	// Proxy is accepted so a client can send the GET body back. Ignored.
	Proxy             json.RawMessage `json:"proxy"`
	ProxyEnabled      *bool           `json:"proxy_enabled"`
	ProxyURL          *string         `json:"proxy_url"` // the GET hint itself = unchanged
	KickWatchMode     *string         `json:"kick_watch_mode"`
	NotifyAvatarURL   *string         `json:"notify_avatar_url"`
	DiscordMentionID  *string         `json:"discord_mention_id"`
	TelegramMentionID *string         `json:"telegram_mention_id"`
	Canary            *struct {
		TwitchChannel *string `json:"twitch_channel"`
		KickChannel   *string `json:"kick_channel"`
		IntervalSec   *int    `json:"interval_sec"`
	} `json:"canary"`
	Sleep *struct {
		Enabled   *bool   `json:"enabled"`
		Start     *string `json:"start"`
		End       *string `json:"end"`
		JitterMin *int    `json:"jitter_min"`
	} `json:"sleep"`
	// SSO is accepted so a client can send the GET body back. Ignored.
	SSO json.RawMessage `json:"sso"`
	// PasswordLoginDisabled can be turned on only while SSO is enabled.
	PasswordLoginDisabled *bool `json:"password_login_disabled"`
}

// mergeSleep applies the request's sleep fields over cur.
func mergeSleep(cur store.SleepWindow, req settingsPut) store.SleepWindow {
	if p := req.Sleep; p != nil {
		if p.Enabled != nil {
			cur.Enabled = *p.Enabled
		}
		if p.Start != nil {
			cur.Start = *p.Start
		}
		if p.End != nil {
			cur.End = *p.End
		}
		if p.JitterMin != nil {
			cur.JitterMin = *p.JitterMin
		}
	}
	return cur
}

// validCanary accepts channel names and an interval of 0 (off) or 5 minutes
// to 7 days.
func validCanary(c *struct {
	TwitchChannel *string `json:"twitch_channel"`
	KickChannel   *string `json:"kick_channel"`
	IntervalSec   *int    `json:"interval_sec"`
}) bool {
	if c == nil {
		return true
	}
	return (c.TwitchChannel == nil || channelRe.MatchString(strings.TrimSpace(*c.TwitchChannel))) &&
		(c.KickChannel == nil || channelRe.MatchString(strings.TrimSpace(*c.KickChannel))) &&
		(c.IntervalSec == nil || *c.IntervalSec == 0 || (*c.IntervalSec >= 300 && *c.IntervalSec <= 7*24*3600))
}

func oneOf(v string, ok ...string) bool {
	for _, o := range ok {
		if v == o {
			return true
		}
	}
	return false
}

func validWebhook(v string) bool {
	if v == "" {
		return true
	}
	for _, p := range webhookPrefixes {
		if strings.HasPrefix(v, p) {
			return true
		}
	}
	return false
}

// validMentionID accepts digits only, or empty to turn the mention off.
func validMentionID(v string) bool {
	v = strings.TrimSpace(v)
	return v == "" || notify.ValidUserID(v)
}

// validOptional accepts an empty value, which clears the setting.
func validOptional(re *regexp.Regexp, v string) bool {
	v = strings.TrimSpace(v)
	return v == "" || re.MatchString(v)
}

func (s *server) putSettings(w http.ResponseWriter, r *http.Request) {
	var req settingsPut
	if !readJSON(w, r, &req) {
		return
	}
	valid := (req.Language == nil || oneOf(*req.Language, "en", "es", "zh-CN", "tr")) &&
		(req.TimeFormat == nil || oneOf(*req.TimeFormat, "24h", "12h")) &&
		(req.Theme == nil || oneOf(*req.Theme, "dark", "light")) &&
		(req.Timezone == nil || *req.Timezone == "" || validZone(*req.Timezone)) &&
		(req.PriorityMode == nil || oneOf(*req.PriorityMode, "ordered", "ending_soonest")) &&
		(req.DiscordWebhook == nil || validWebhook(*req.DiscordWebhook)) &&
		(req.TelegramBotToken == nil || validOptional(telegramTokenRe, *req.TelegramBotToken)) &&
		(req.TelegramChatID == nil || validOptional(telegramChatRe, *req.TelegramChatID)) &&
		(req.StreamLanguages == nil || platform.ValidStreamLanguages(*req.StreamLanguages)) &&
		(req.WebhookURL == nil || validHTTPURL(*req.WebhookURL)) &&
		(req.NtfyURL == nil || validNtfyURL(*req.NtfyURL)) &&
		(req.NtfyToken == nil || validOptional(ntfyTokenRe, *req.NtfyToken)) &&
		(req.ScanIntervalMin == nil || slices.Contains(store.ScanIntervals, *req.ScanIntervalMin)) &&
		(req.ProxyURL == nil || validProxy(*req.ProxyURL)) &&
		(req.KickWatchMode == nil || oneOf(*req.KickWatchMode, store.KickWatchModeBrowser, store.KickWatchModeWS, store.KickWatchModeAuto)) &&
		(req.NotifyAvatarURL == nil || validAvatar(*req.NotifyAvatarURL)) &&
		(req.DiscordMentionID == nil || validMentionID(*req.DiscordMentionID)) &&
		(req.TelegramMentionID == nil || validMentionID(*req.TelegramMentionID)) &&
		validCanary(req.Canary)
	if !valid {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}

	// Turning password sign-in off needs SSO, or nobody could sign in.
	// Turning it back on is always accepted.
	if req.PasswordLoginDisabled != nil && *req.PasswordLoginDisabled && !s.ssoOn() {
		writeErr(w, http.StatusConflict, "sso_not_configured")
		return
	}

	ctx := r.Context()
	st := s.d.Settings
	oldSleep, err := st.SleepWindow(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	// Checked merged with the saved window, so start == end is caught
	// however the two arrive.
	newSleep := mergeSleep(oldSleep, req)
	if req.Sleep != nil && (!store.ValidSleepWindow(newSleep.Start, newSleep.End) || !store.ValidSleepJitter(newSleep.JitterMin)) {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	oldZone, err := st.Timezone(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	oldPriority, err := st.PriorityMode(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	oldScan, err := st.ScanIntervalMin(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	oldRaids, err := st.FollowRaids(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	oldSecond, err := st.SecondStream(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	oldShare, err := st.ExpShareCatalog(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	if err := s.applySettings(ctx, req, newSleep); err != nil {
		slog.Warn("settings save", "kind", "error", "err", err)
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	if s.d.OnSettingsUpdate != nil {
		s.d.OnSettingsUpdate()
	}
	if req.Timezone != nil && *req.Timezone != oldZone && s.d.SetZone != nil {
		s.d.SetZone(*req.Timezone)
	}
	// Runners read the mode at each plan: rescan so the queue reorders now. A
	// new scan pace re-arms the idle waits the same way. A drop watch keeps
	// its channel unless preempt switches; a Force watch ends only for a
	// watchable drop.
	// Sharing the Android catalog changes what a TV account's scan lists.
	replan := (req.PriorityMode != nil && *req.PriorityMode != oldPriority) ||
		(req.ScanIntervalMin != nil && *req.ScanIntervalMin != oldScan) ||
		(req.ExpShareCatalog != nil && *req.ExpShareCatalog != oldShare)
	if replan && s.d.Pool != nil {
		s.d.Pool.RescanAll()
	}
	// The sleep window and the zone it is read in are read live: each runner
	// checks its sleep gate now, and a watch outside the window stays.
	sleepMoved := (req.Sleep != nil && newSleep != oldSleep) ||
		(req.Timezone != nil && *req.Timezone != oldZone)
	// Follow raids is read live too: each watch subscribes to or drops its
	// channel's raids now and keeps its channel.
	raidsMoved := req.FollowRaids != nil && *req.FollowRaids != oldRaids
	// So is the second channel.
	secondMoved := req.SecondStream != nil && *req.SecondStream != oldSecond
	if (sleepMoved || raidsMoved || secondMoved) && s.d.Pool != nil {
		s.d.Pool.SettingsChangedAll()
	}
	s.getSettings(w, r)
}

func validZone(name string) bool {
	_, err := time.LoadLocation(name)
	return err == nil && timeutil.Valid(name)
}

func (s *server) applySettings(ctx context.Context, req settingsPut, sleep store.SleepWindow) error {
	st := s.d.Settings
	if req.Language != nil {
		if err := st.SetUILanguage(ctx, *req.Language); err != nil {
			return err
		}
	}
	if req.TimeFormat != nil {
		if err := st.SetUITimeFormat(ctx, *req.TimeFormat); err != nil {
			return err
		}
	}
	if req.Theme != nil {
		if err := st.SetUITheme(ctx, *req.Theme); err != nil {
			return err
		}
	}
	if req.Timezone != nil {
		if err := st.SetTimezone(ctx, *req.Timezone); err != nil {
			return err
		}
	}
	if req.PriorityMode != nil {
		if err := st.SetPriorityMode(ctx, *req.PriorityMode); err != nil {
			return err
		}
	}
	if req.DiscordWebhook != nil {
		if err := st.SetGlobalDiscordWebhook(ctx, *req.DiscordWebhook); err != nil {
			return err
		}
	}
	if req.TelegramBotToken != nil {
		if err := st.SetTelegramBotToken(ctx, *req.TelegramBotToken); err != nil {
			return err
		}
	}
	if req.TelegramChatID != nil {
		if err := st.SetTelegramChatID(ctx, *req.TelegramChatID); err != nil {
			return err
		}
	}
	if req.WebhookURL != nil {
		if err := st.SetWebhookURL(ctx, *req.WebhookURL); err != nil {
			return err
		}
	}
	if err := applyNtfy(ctx, st, req); err != nil {
		return err
	}
	if n := req.Notify; n != nil && (n.Claim != nil || n.Auth != nil || n.Errors != nil || n.Progress != nil || n.Canary != nil) {
		claim, progress, auth, errs, canary := st.NotifyKinds(ctx)
		if n.Claim != nil {
			claim = *n.Claim
		}
		if n.Progress != nil {
			progress = *n.Progress
		}
		if n.Canary != nil {
			canary = *n.Canary
		}
		if n.Auth != nil {
			auth = *n.Auth
		}
		if n.Errors != nil {
			errs = *n.Errors
		}
		if err := st.SetNotifyKinds(ctx, claim, progress, auth, errs, canary); err != nil {
			return err
		}
	}
	if n := req.Notify; n != nil && n.DailySummary != nil {
		if err := st.SetNotifyDailySummary(ctx, *n.DailySummary); err != nil {
			return err
		}
	}
	if n := req.Notify; n != nil && n.RewardCodes != nil {
		if err := st.SetNotifyRewardCodes(ctx, *n.RewardCodes); err != nil {
			return err
		}
	}
	if req.UpdateAuto != nil {
		if err := st.SetUpdateAuto(ctx, *req.UpdateAuto); err != nil {
			return err
		}
	}
	if req.Sleep != nil {
		if err := st.SetSleepWindow(ctx, sleep); err != nil {
			return err
		}
	}
	if req.PasswordLoginDisabled != nil {
		if err := st.SetPasswordLoginDisabled(ctx, *req.PasswordLoginDisabled); err != nil {
			return err
		}
	}
	return s.applyEngineSettings(ctx, req)
}

// applyNtfy saves the ntfy topic and token. A topic on another server, or
// none, drops the saved token unless the request brings one, so a token never
// goes to a server it was not entered for.
func applyNtfy(ctx context.Context, st *store.Settings, req settingsPut) error {
	token := req.NtfyToken
	if req.NtfyURL != nil {
		old, err := st.NtfyURL(ctx)
		if err != nil {
			return err
		}
		oldServer, _, _ := notify.ParseNtfyURL(old)
		newServer, _, _ := notify.ParseNtfyURL(*req.NtfyURL)
		if token == nil && !strings.EqualFold(oldServer, newServer) {
			none := ""
			token = &none
		}
	}
	// The token goes first: were the second save to fail, the old topic
	// would lose its token rather than the new server get it.
	if token != nil {
		if err := st.SetNtfyToken(ctx, *token); err != nil {
			return err
		}
	}
	if req.NtfyURL != nil {
		return st.SetNtfyURL(ctx, *req.NtfyURL)
	}
	return nil
}

// applyEngineSettings saves the scan, proxy, Kick and canary settings.
func (s *server) applyEngineSettings(ctx context.Context, req settingsPut) error {
	st := s.d.Settings
	if req.ScanIntervalMin != nil {
		if err := st.SetScanIntervalMin(ctx, *req.ScanIntervalMin); err != nil {
			return err
		}
	}
	if req.Preempt != nil {
		if err := st.SetPreempt(ctx, *req.Preempt); err != nil {
			return err
		}
	}
	if req.PreferFollowed != nil {
		if err := st.SetPreferFollowed(ctx, *req.PreferFollowed); err != nil {
			return err
		}
	}
	if req.StreamLanguages != nil {
		if err := st.SetStreamLanguages(ctx, *req.StreamLanguages); err != nil {
			return err
		}
	}
	if req.FollowRaids != nil {
		if err := st.SetFollowRaids(ctx, *req.FollowRaids); err != nil {
			return err
		}
	}
	if req.WatchStreak != nil {
		if err := st.SetWatchStreak(ctx, *req.WatchStreak); err != nil {
			return err
		}
	}
	if req.StreaksOverDrops != nil {
		if err := st.SetStreaksOverDrops(ctx, *req.StreaksOverDrops); err != nil {
			return err
		}
	}
	if req.SecondStream != nil {
		if err := st.SetSecondStream(ctx, *req.SecondStream); err != nil {
			return err
		}
	}
	if req.KickDailyReward != nil {
		if err := st.SetKickDailyReward(ctx, *req.KickDailyReward); err != nil {
			return err
		}
	}
	if req.ExpShareCatalog != nil {
		if err := st.SetExpShareCatalog(ctx, *req.ExpShareCatalog); err != nil {
			return err
		}
	}
	if req.ProxyEnabled != nil {
		if err := st.SetProxyEnabled(ctx, *req.ProxyEnabled); err != nil {
			return err
		}
	}
	if req.ProxyURL != nil {
		cur, err := st.ProxyURL(ctx)
		if err != nil {
			return err
		}
		// A URL still showing the masked password keeps the saved one.
		if v := netutil.RestoreProxyPassword(*req.ProxyURL, cur); v != cur {
			if err := st.SetProxyURL(ctx, v); err != nil {
				return err
			}
		}
	}
	if req.KickWatchMode != nil {
		if err := st.SetKickWatchMode(ctx, *req.KickWatchMode); err != nil {
			return err
		}
	}
	if req.NotifyAvatarURL != nil {
		if err := st.SetNotifyAvatarURL(ctx, strings.TrimSpace(*req.NotifyAvatarURL)); err != nil {
			return err
		}
	}
	if req.DiscordMentionID != nil {
		if err := st.SetDiscordMentionID(ctx, *req.DiscordMentionID); err != nil {
			return err
		}
	}
	if req.TelegramMentionID != nil {
		if err := st.SetTelegramMentionID(ctx, *req.TelegramMentionID); err != nil {
			return err
		}
	}
	if c := req.Canary; c != nil {
		if c.TwitchChannel != nil {
			if err := st.SetCanaryTwitchChannel(ctx, *c.TwitchChannel); err != nil {
				return err
			}
		}
		if c.KickChannel != nil {
			if err := st.SetCanaryKickChannel(ctx, *c.KickChannel); err != nil {
				return err
			}
		}
		if c.IntervalSec != nil {
			if err := st.SetCanaryIntervalSec(ctx, *c.IntervalSec); err != nil {
				return err
			}
		}
	}
	return nil
}

// notifyTest sends one sample claim through the live notifier. The optional
// target query parameter, a notify.Target name, limits it to one service.
func (s *server) notifyTest(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	target := r.URL.Query().Get("target")
	if target != "" && !oneOf(target, notify.TargetDiscord, notify.TargetTelegram, notify.TargetWebhook, notify.TargetNtfy) {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	hook, err := s.d.Settings.GlobalDiscordWebhook(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	token, chat, _, err := s.telegramEffective(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	webhook, err := s.d.Settings.WebhookURL(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	ntfy, err := s.d.Settings.NtfyURL(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	on := map[string]bool{
		notify.TargetDiscord:  hook != "" || s.d.WebhookFallback != "",
		notify.TargetTelegram: token != "" && chat != "",
		notify.TargetWebhook:  webhook != "",
		notify.TargetNtfy:     ntfy != "",
	}
	configured := on[target]
	if target == "" {
		for _, v := range on {
			configured = configured || v
		}
	}
	if !configured {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	if target != "" {
		ctx = notify.WithTarget(ctx, target)
	}
	if s.d.Notifier == nil {
		writeErr(w, http.StatusBadGateway, "upstream")
		return
	}
	sample := map[string]any{
		"platform": "twitch",
		"game":     "GrubDrops Test",
		"campaign": "Test Campaign",
		"drop":     "Sample Reward",
		"channel":  "grubdrops",
		"cur_min":  60,
		"req_min":  60,
	}
	if err := s.d.Notifier.Notify(ctx, notify.EventTest, sample); err != nil {
		slog.Warn("notify test failed", "kind", "error", "err", err)
		writeErr(w, http.StatusBadGateway, "upstream")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// proxyTestURL is the page proxyTest fetches through the proxy.
var proxyTestURL = "https://www.twitch.tv/"

// proxyTest fetches proxyTestURL through a proxy. The body's url is tried
// when set and not the saved URL's hint, else the saved URL. It does not save.
func (s *server) proxyTest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	ctx := r.Context()
	saved, err := s.d.Settings.ProxyURL(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	target := netutil.RestoreProxyPassword(strings.TrimSpace(req.URL), saved)
	if target == "" {
		target = saved
	}
	if target == "" || !validProxy(target) {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	dial, err := netutil.ProxyDialer(target)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	// The dialer tunnels the connection through the proxy, as the backends do.
	tr := &http.Transport{DialContext: dial}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: 15 * time.Second}
	tctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	hreq, err := http.NewRequestWithContext(tctx, http.MethodGet, proxyTestURL, nil)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	start := time.Now()
	resp, err := client.Do(hreq)
	if err != nil {
		slog.Info("proxy test failed", "kind", "error", "err", err)
		writeErr(w, http.StatusBadGateway, "proxy_failed")
		return
	}
	_ = resp.Body.Close()
	writeJSON(w, http.StatusOK, map[string]any{"status": resp.StatusCode, "ms": time.Since(start).Milliseconds()})
}
