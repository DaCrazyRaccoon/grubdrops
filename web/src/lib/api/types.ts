/** Wire types. Field names match the JSON from internal/api exactly. Times are RFC 3339 UTC or null. */

export type Platform = 'twitch' | 'kick';

export interface Session {
	authed: boolean;
	setup_needed: boolean;
	oidc: { enabled: boolean; name: string };
	/** False only while SSO is configured and password sign-in is turned off. */
	password_login: boolean;
	csrf_token: string;
	version: string;
}

export type OverviewState = 'no_accounts' | 'no_games' | 'mining' | 'sleep_window' | 'nothing_live' | 'idle';

export interface Problem {
	kind: 'needs_login';
	account_id: string;
	account_name: string;
}

export interface Overview {
	status: {
		state: OverviewState;
		accounts_total: number;
		accounts_mining: number;
		accounts_paused: number;
		last_scan_at: string | null;
		next_scan_at: string | null;
		/** Earliest wake in state sleep_window, else null. Older fixtures leave it out. */
		sleep_until?: string | null;
	};
	problems: Problem[];
	kpis: {
		minutes_total: number;
		minutes_today: number;
		claimed_today: number;
		claimed_all_time: number;
		accounts_healthy: number;
	};
	version: { current: string; latest: string; update_available: boolean };
	/** null when no force watch channel is set. Older fixtures leave it out. */
	force_watch?: OverviewForceWatch;
}

/** One force watch channel. live null = not checked yet. accounts and watching hold account IDs. */
export interface ForceChannel {
	platform: Platform;
	channel: string;
	live: boolean | null;
	accounts: string[];
	watching: string[];
}

/** PUT /api/force-watch body item. The server rejects any other field. */
export interface ForceChannelPut {
	platform: Platform;
	channel: string;
	accounts: string[];
}

/**
 * Read state of summed channel points on the Home tile. failed: the newest read
 * failed for every balance read; pending: none read yet; none: no balance applies.
 */
export type PointsRead = 'ok' | 'pending' | 'failed' | 'none';

/**
 * Home tile: live channels, watched first, at most two. watchers holds account names.
 * balance sums the cached points on that channel; points sums every channel.
 */
export type OverviewForceWatch = {
	live: { platform: Platform; channel: string; watchers: string[]; balance: number | null; read: PointsRead }[];
	more: number;
	total: number;
	points: number | null;
	points_read: PointsRead;
	/** Newest successful read, null when no balance is known. */
	points_at: string | null;
} | null;

export type RunnerState =
	| 'idle'
	| 'picking'
	| 'starting'
	| 'watching'
	| 'claiming'
	| 'sleeping'
	| 'awaiting_connect'
	| 'needs_login'
	| 'no_games'
	| 'force_watching'
	| 'sleep_window'
	/** Points only with no Force watch channel: nothing to watch. */
	| 'no_channels';

export interface Target {
	game: string;
	platform: Platform;
	campaign_id: string;
	campaign_name: string;
	benefit_id: string;
	benefit_name: string;
	image_url: string;
	required_minutes: number;
	minutes: number;
	ends_at: string | null;
	/** Up to three of the channels the campaign is limited to; empty means any channel. */
	channels: string[];
	channel_count: number;
}

export interface Blocked {
	target: Target;
	reason: 'not_linked' | 'precondition' | 'skipped' | 'cooldown' | 'no_time';
}

export interface Runner {
	account_id: string;
	account_name: string;
	platform: Platform;
	avatar_url: string;
	state: RunnerState;
	current: Target | null;
	channel: string;
	/** Twitch Points watch: the second channel watched too, '' when none. */
	extra_channel?: string;
	viewer_count: number;
	minutes: number;
	started_at: string | null;
	last_scan_at: string | null;
	up_next: Target[];
	blocked: Blocked[];
	order_custom: boolean;
	/** When the sleep window ends, only in state sleep_window. Older fixtures leave it out. */
	sleep_until?: string | null;
}

/** paused: only paused accounts have drops of the game left; nothing mines it until one resumes.
 * next_day: every drop left is a repeat day waiting on the platform's daily window. */
export type GameState = 'mining' | 'waiting' | 'next_day' | 'paused' | 'done' | 'no_campaign';

export interface Campaign {
	id: string;
	platform: Platform;
	name: string;
	drops: number;
	ends_at: string | null;
}

/** An account that must link an external account before the game's drops can be claimed. */
export interface NeedsLink {
	account_id: string;
	account_name: string;
	platform: Platform;
	/** http(s) link page, '' when unknown. */
	url: string;
}

/** A paused account with a drop of the game left to mine. */
export interface PausedHolder {
	account_id: string;
	account_name: string;
	platform: Platform;
}

export interface Game {
	id: string;
	name: string;
	slug: string;
	/** Twitch's name for the game, '' until known. Twitch campaigns of a renamed game use it. */
	twitch_name: string;
	priority: number;
	box_art_url: string;
	state: GameState;
	/** When the next repeat day opens, in state next_day; null when unknown. */
	opens_at?: string | null;
	campaigns: Campaign[];
	needs_link: NeedsLink[];
	/** Paused accounts with a drop of the game left, in account order. */
	paused_holders: PausedHolder[];
}

/** POST /api/accounts/{id}/recheck-links result. */
export interface LinkRecheck {
	claimed: number;
	still_needs_link: number;
}

export interface GamesResp {
	games: Game[];
	/** Games off the Shared list that a named list some account mines holds, by name; priority 0. */
	listed?: Game[];
	last_scan_at: string | null;
	next_scan_at: string | null;
}

/** What a reward is; absent when the platform does not say. */
export type RewardType = 'item' | 'badge' | 'emote';

export interface DiscoverReward {
	name: string;
	image_url: string;
	minutes: number;
	type?: RewardType;
}

export interface DiscoverCampaign {
	id: string;
	platform: Platform;
	game: string;
	box_art_url: string;
	name: string;
	starts_at: string | null;
	ends_at: string | null;
	link_url: string;
	needs_link: boolean;
	/** True when the campaign had not started at fetch time. */
	upcoming?: boolean;
	rewards: DiscoverReward[];
}

/** error: '' on success, else needs_android, timeout or failed. count is live campaigns, upcoming the ones not started. */
export interface DiscoverPlatform {
	ok: boolean;
	error: '' | 'needs_android' | 'timeout' | 'failed';
	count: number;
	upcoming?: number;
}

export interface DiscoverResp {
	fetched_at: string | null;
	next_refresh_at: string | null;
	platforms: Partial<Record<Platform, DiscoverPlatform>>;
	campaigns: DiscoverCampaign[];
	/** Campaigns not started yet, soonest first. */
	upcoming?: DiscoverCampaign[];
	/** Games hidden from Discover, by group key (the game slug), A to Z. */
	hidden?: HiddenGame[];
}

export interface HiddenGame {
	key: string;
	name: string;
}

export interface SearchHit {
	id: string;
	name: string;
	box_art_url: string;
	chosen: boolean;
	priority: number | null;
}

export interface ClaimsQuery {
	game?: string;
	account?: string;
	q?: string;
	limit?: number;
	offset?: number;
}

export interface Claim {
	account_id: string;
	account_name: string;
	platform: Platform;
	game: string;
	campaign_name: string;
	/** '' when the claim log has no campaign for it. */
	campaign_id?: string;
	benefit_id: string;
	benefit_name: string;
	image_url: string;
	code: string;
	source: string;
	claimed_at: string;
}

export type DropCellState = 'claimed' | 'claimable' | 'accruing' | 'eligible' | 'blocked';

/** One account's state on one drop of a campaign. */
export interface DropCell {
	account_id: string;
	account_name: string;
	platform: Platform;
	state: DropCellState;
	reason: string;
	minutes: number;
	claimed_at: string | null;
	/** When a cooldown day opens; null when not cooling down or unknown. */
	opens_at?: string | null;
	/** The drop is in the account's runner plan, so it can be marked collected. */
	queued?: boolean;
}

export interface CampaignDrop {
	id: string;
	name: string;
	image_url: string;
	required_minutes: number;
	/** Day n of m of a daily reward group; absent on a normal drop. */
	day?: number;
	days?: number;
	accounts: DropCell[];
}

/** live false: rebuilt from the claim log because no account scans it now. */
export interface CampaignDetail {
	id: string;
	platform: Platform;
	game: string;
	name: string;
	box_art_url: string;
	starts_at: string | null;
	ends_at: string | null;
	live: boolean;
	link_url: string;
	drops: CampaignDrop[];
}

export interface ClaimsResp {
	total: number;
	items: Claim[];
	games: string[];
	accounts: { id: string; name: string }[];
}

/** Last login check for an account. */
export interface AccountAuth {
	ok: boolean;
	detail: string;
	checked_at: string | null;
}

export interface Account {
	id: string;
	platform: Platform;
	/** Custom name, else the platform name. */
	name: string;
	/** The platform login. */
	platform_name: string;
	avatar_url: string;
	state: string;
	needs_login: boolean;
	/** false: paused, the runner idles. */
	enabled: boolean;
	/** Named list it mines; null: the Shared list. */
	list_id: string | null;
	/** Games it mines: its list minus its skips plus its extras. */
	game_count: number;
	/** Skips that are on its current list. */
	skip_count: number;
	/** Extra games that are not on its current list. */
	extra_count: number;
	/** true: keeps mining through the sleep window. */
	skip_sleep: boolean;
	/** off: no Force watch, no points. drops_points: Force watch when no drop is live, bonus claimed while watching. points_only: no drops, Force watch channels only. */
	points_mode: PointsMode;
	/** default follows the global setting; on: a Twitch drop watch may leave for a Points watch channel owed its watch streak, then come back. */
	streaks_over_drops: StreaksMode;
	auth: AccountAuth | null;
}

/** How an account treats channel points. */
export type PointsMode = 'off' | 'drops_points' | 'points_only';

/** Per-account Streaks over drops: default follows Settings → Engine. */
export type StreaksMode = 'default' | 'on' | 'off';

/** ok: last read worked. pending: not read yet. error: last read failed, balance is the last good one. unavailable: no channel points there (Kick, or a Twitch channel without them). off: not read while the account is paused or its points mode is off, balance is the last one read. */
export type PointsStatus = 'ok' | 'pending' | 'error' | 'unavailable' | 'off';

/** One account's cached balance on one channel. */
export interface PointsBalance {
	account_id: string;
	status: PointsStatus;
	balance: number | null;
	fetched_at: string | null;
	checked_at: string | null;
	/** The balance is older than two refresh intervals. */
	stale: boolean;
}

/** A Force watch channel with a balance for each assigned account. live null = not checked yet. */
export interface PointsChannel {
	platform: Platform;
	channel: string;
	live: boolean | null;
	balances: PointsBalance[];
}

export interface PointsAccount {
	id: string;
	name: string;
	platform: Platform;
	enabled: boolean;
	points_mode: PointsMode;
	/** false on platforms without balances: Kick. */
	balances_available: boolean;
	/** Sum of the account's known balances on its channels; null = none known. */
	total: number | null;
}

/** GET /api/points: Force watch channels in rank order with cached balances. */
export interface PointsResp {
	refresh_every_sec: number;
	accounts: PointsAccount[];
	channels: PointsChannel[];
}

/** One Twitch reward code still to redeem. Times are RFC 3339 UTC. */
export interface RewardCode {
	id: number;
	account_id: string;
	account_name: string;
	name: string;
	game: string;
	code: string;
	redeem_url: string;
	expires_at: string | null;
	received_at: string | null;
	first_seen: string | null;
}

export type RewardCodeState = 'redeemed' | 'dismissed';

/** A drop watched in full that the platform will not hand over until the
 * account links a game account. expired: the campaign ended and the
 * platform's inventory no longer lists it. */
export interface NeedsLinkDrop {
	account_id: string;
	account_name: string;
	platform: Platform;
	benefit_id: string;
	benefit_name: string;
	image_url: string;
	campaign_id: string;
	campaign_name: string;
	game: string;
	link_url: string;
	ends_at: string | null;
	expired: boolean;
}

/** The account and campaign a Needs link dismiss or restore targets. */
export interface NeedsLinkGroupRef {
	account_id: string;
	campaign_id: string;
}

/** One game on a list. id is empty for a game added by name that the server has not stored yet. */
export interface ListGame {
	id: string;
	name: string;
}

/** GET/POST/PUT /api/lists: a named game list, games in rank order. */
export interface GameList {
	id: string;
	name: string;
	games: ListGame[];
}

/** GET/PUT /api/accounts/{id}/games. list_id null: the Shared list. skip: game ids it does not mine. extra: games it mines after its list. */
export interface AccountGames {
	list_id: string | null;
	skip: string[];
	extra: ListGame[];
}

export interface Settings {
	language: 'en' | 'es' | 'zh-CN' | 'tr';
	time_format: '24h' | '12h';
	theme: 'dark' | 'light';
	/** Empty means the server zone. */
	timezone: string;
	/** The zone the server resolves; added by the settings task. */
	zone_effective?: string;
	discord: { configured: boolean; webhook_hint: string };
	/** token_hint is empty when the token comes from the env default. */
	telegram: { configured: boolean; token_hint: string; chat_id: string };
	/** Every event as JSON. url_hint shows the host only. */
	webhook: { configured: boolean; url_hint: string };
	/** url_hint hides the topic, which works like a password. */
	ntfy: { configured: boolean; url_hint: string; token_set: boolean };
	notify: { claim: boolean; auth: boolean; errors: boolean; daily_summary: boolean; progress: boolean; canary: boolean; reward_codes: boolean };
	update_auto: boolean;
	/** ordered mines games in list order; ending_soonest mines the campaign that ends first. */
	priority_mode: 'ordered' | 'ending_soonest';
	/** Minutes between campaign scans; one of SCAN_INTERVALS. */
	scan_interval_min: number;
	/** Leave a drop when a higher-ranked campaign goes live. */
	preempt: boolean;
	/** Twitch: drops pick a followed channel first. Off by default. */
	prefer_followed: boolean;
	/** Preferred stream languages, first choice first; codes from STREAM_LANGUAGES. */
	stream_languages: string[];
	/** Twitch: join a raid from the watched channel. Off by default. */
	follow_raids: boolean;
	/** Twitch: watch each new Points watch broadcast for its watch streak first. Off by default. */
	watch_streak: boolean;
	/** Twitch: a drop watch may leave for an owed watch streak, for accounts left at default. Off by default. */
	streaks_over_drops: boolean;
	/** Twitch: a Points watch also watches the next live Points watch channel. Off by default. */
	second_stream: boolean;
	/** Experimental: Kick accounts claim their daily reward. Off by default. */
	kick_daily_reward: boolean;
	/** Experimental: TV-login Twitch accounts also mine the Android catalog. Off by default. */
	exp_share_catalog: boolean;
	/** Read-only: an enabled Android-login Twitch account exists, the source exp_share_catalog needs. */
	share_catalog_available: boolean;
	/** url hides the password as ***. Applies after a restart. */
	proxy: { enabled: boolean; url: string };
	/** Applies after a restart. */
	kick_watch_mode: 'auto' | 'browser' | 'ws';
	notify_avatar_url: string;
	/** Numeric user IDs pinged on error notifications; empty means no mention. */
	discord_mention_id: string;
	telegram_mention_id: string;
	/** interval_sec 0 means off; the interval applies after a restart. */
	canary: { twitch_channel: string; kick_channel: string; interval_sec: number };
	/** Daily pause, HH:MM in the display zone; end at or before start crosses midnight. */
	sleep: SleepWindow;
	/** SSO comes from the env and is read-only here. */
	sso: SettingsSSO;
	/** Takes effect only while sso.enabled. */
	password_login_disabled: boolean;
}

/** Non-secret summary of the env OIDC config: host and allowlist counts only. */
export interface SettingsSSO {
	enabled: boolean;
	name: string;
	issuer_host: string;
	allowed_emails: number;
	allowed_groups: number;
}

export interface SleepWindow {
	enabled: boolean;
	start: string;
	end: string;
	/** How far each account's start and end shift each night, in minutes; 0 keeps the set times. Older fixtures leave it out. */
	jitter_min?: number;
}

export interface SettingsPatch {
	language?: Settings['language'];
	time_format?: Settings['time_format'];
	theme?: Settings['theme'];
	timezone?: string;
	notify?: Partial<Settings['notify']>;
	update_auto?: boolean;
	priority_mode?: Settings['priority_mode'];
	scan_interval_min?: number;
	preempt?: boolean;
	prefer_followed?: boolean;
	stream_languages?: string[];
	follow_raids?: boolean;
	watch_streak?: boolean;
	streaks_over_drops?: boolean;
	second_stream?: boolean;
	kick_daily_reward?: boolean;
	exp_share_catalog?: boolean;
	proxy_enabled?: boolean;
	/** The GET hint means unchanged. */
	proxy_url?: string;
	kick_watch_mode?: Settings['kick_watch_mode'];
	notify_avatar_url?: string;
	discord_mention_id?: string;
	telegram_mention_id?: string;
	canary?: Settings['canary'];
	sleep?: Partial<SleepWindow>;
	/** The server refuses true while SSO is off. */
	password_login_disabled?: boolean;
	discord_webhook?: string;
	telegram_bot_token?: string;
	telegram_chat_id?: string;
	/** Empty disconnects. */
	webhook_url?: string;
	/** Empty disconnects. Another server drops the saved token. */
	ntfy_url?: string;
	ntfy_token?: string;
}

export type HealthEventKind = 'claim' | 'progress' | 'state' | 'discovery' | 'error' | 'auth' | 'info';

export interface HealthEvent {
	at: string | null;
	level: string;
	kind: HealthEventKind | string;
	account_id: string;
	account_name: string;
	msg: string;
	fields?: Record<string, string>;
}

export interface Canary {
	platform: Platform;
	ok: boolean;
	skipped: boolean;
	detail: string;
	checked_at: string | null;
}

export interface Health {
	miner: { started_at: string | null; version: string; commit: string };
	kick_sidecars: { running: string[] };
	last_scan_at: string | null;
	canary: Canary[];
	events: HealthEvent[];
	counts: { all: number; problems: number; claims: number };
}

export interface UpdateInfo {
	current: string;
	latest: string;
	update_available: boolean;
	checked_at: string | null;
	notes: string[];
	notes_url: string;
	command: string;
	auto: boolean;
}

export interface DeviceStart {
	verification_url: string;
	user_code: string;
	expires_at: string;
}

export interface AndroidLogin {
	id: string;
	login: string;
	created: boolean;
}

export interface DeviceStatus {
	status: 'pending' | 'done' | 'expired' | 'error';
}

export interface ApiErrorBody {
	error: string;
	message?: string;
	priority?: number;
	/** 429: seconds until the call is allowed again. */
	retry_after_sec?: number;
}

/** What a bell feed row is about; picks its icon, line and click target. */
export type NotificationKind =
	| 'claim'
	| 'needs_link'
	| 'error'
	| 'auth'
	| 'auth_ok'
	| 'canary'
	| 'reward_code'
	| 'reward_reminder'
	| 'daily_reward';

/** One row of the bell feed. */
export interface AppNotification {
	id: number;
	created_at: string | null;
	event: string;
	kind: NotificationKind;
	account_id: string;
	account_name: string;
	platform: string;
	/** The drop, reward or nothing. */
	title: string;
	/** Detail text: an error, a login reason, a code's expiry. */
	body: string;
	game: string;
	campaign: string;
	image_url: string;
	/** An outside page to open, such as a publisher's link page. */
	link: string;
	read: boolean;
}

export interface NotificationsResp {
	items: AppNotification[];
	unread: number;
}

/** The notifications SSE event: a new row, or read when every row was marked read. */
export interface NotificationsEvent {
	item?: AppNotification;
	read?: boolean;
}
