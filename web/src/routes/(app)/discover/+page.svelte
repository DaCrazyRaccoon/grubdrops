<script lang="ts">
	import { untrack } from 'svelte';
	import { replaceState } from '$app/navigation';
	import { api } from '$lib/app';
	import type { DiscoverCampaign, DiscoverResp, HiddenGame, Platform, RewardType } from '$lib/api/types';
	import { addToLists } from '$lib/add-to-lists';
	import AddToLists from '$lib/components/AddToLists.svelte';
	import BoxArt from '$lib/components/BoxArt.svelte';
	import CampaignDrawer, { type CampaignTarget } from '$lib/components/CampaignDrawer.svelte';
	import Icon from '$lib/components/Icon.svelte';
	import NewPill from '$lib/components/NewPill.svelte';
	import PageHead from '$lib/components/PageHead.svelte';
	import PlatformMark from '$lib/components/PlatformMark.svelte';
	import { refreshLabel } from '$lib/cooldown';
	import { filterGroups, groupByGame, groupUpcoming, longestDrop, minutesLeft, sortGroups, splitByStart, type DiscoverSort } from '$lib/discover';
	import { clock, etaShort, formatInt, relTime, shortDate, startBucket } from '$lib/format';
	import { linkHref } from '$lib/games';
	import { t, tn } from '$lib/i18n/index.svelte';
	import { getLive } from '$lib/live-context';
	import { prefs } from '$lib/prefs.svelte';
	import { createRefresh } from '$lib/refresh.svelte';

	const live = getLive();

	let now = $state(Date.now());
	$effect(() => {
		const id = setInterval(() => (now = Date.now()), 5000);
		return () => clearInterval(id);
	});

	let data = $state<DiscoverResp | null>(null);
	let busy = $state(false);
	let failed = $state(false);
	let q = $state('');
	let platform = $state<'all' | Platform>('all');
	let reward = $state<'all' | RewardType>('all');
	let hideAdded = $state(true);
	let sort = $state<DiscoverSort>('name');
	let adding = $state<string | null>(null);
	let addFailed = $state<string | null>(null);
	// The last add's outcome, shown on the game's card.
	let addedMsg = $state<{ name: string; text: string } | null>(null);
	let listFailed = $state<{ name: string; text: string } | null>(null);
	let showHidden = $state(false);
	let hideFailed = $state<string | null>(null);
	let drawer = $state<CampaignTarget | null>(null);

	// The tab rides the URL hash, so a reload or a shared link keeps it.
	type Tab = 'live' | 'upcoming';
	let tab = $state<Tab>(typeof location !== 'undefined' && location.hash === '#upcoming' ? 'upcoming' : 'live');
	function pick(next: Tab): void {
		tab = next;
		replaceState(next === 'upcoming' ? '#upcoming' : location.pathname + location.search, {});
	}

	const chosen = $derived(live.games?.games ?? []);
	const split = $derived(splitByStart(data?.campaigns ?? [], data?.upcoming ?? [], now));
	const liveGroups = $derived(groupByGame(split.live, chosen, live.lists));
	const upGroups = $derived(groupUpcoming(split.upcoming, chosen, live.lists));
	const groups = $derived(tab === 'upcoming' ? upGroups : liveGroups);
	const hidden = $derived(data?.hidden ?? []);
	const hiddenKeys = $derived(new Set(hidden.map((h) => h.key)));
	const filtered = $derived(filterGroups(groups, { q, platform, reward, hideAdded, hidden: hiddenKeys, showHidden }));
	const shown = $derived(tab === 'upcoming' ? filtered : sortGroups(filtered, sort));
	const head = $derived(
		data ? (tab === 'upcoming' ? tn('discover.head_upcoming', upGroups.length) : tn('discover.head', liveGroups.length)) : undefined
	);
	const stamp = $derived(data?.fetched_at ? t('discover.fetched', { rel: relTime(data.fetched_at, now) }) : undefined);
	const twitchState = $derived(data?.platforms.twitch);
	const kickState = $derived(data?.platforms.kick);

	async function load(): Promise<void> {
		busy = true;
		failed = false;
		try {
			data = await api.discover();
		} catch {
			failed = true;
		} finally {
			busy = false;
		}
	}

	$effect(() => {
		untrack(() => void load());
	});

	// The server answers a refresh with the catalog: refetched, or the cached
	// one while it is under a minute old. Either way it is fresh, so any
	// answer lands the refresh.
	const refresh = createRefresh({
		post: async () => {
			failed = false;
			try {
				data = await api.discover(true);
			} catch (e) {
				failed = true;
				throw e;
			}
		},
		signal: () => data
	});
	const refreshText = $derived(t(refreshLabel(refresh.busy, refresh.done, 'discover.refresh')));

	/** Adds a game to Shared and each named list in ids; true when something took it. */
	async function add(name: string, ids: string[]): Promise<boolean> {
		adding = name;
		addFailed = null;
		addedMsg = null;
		listFailed = null;
		let ok = false;
		try {
			const r = await addToLists(api, live.lists, { id: '', name }, ids);
			const done = [...(r.shared ? [t('games.shared_short')] : []), ...r.done];
			ok = done.length > 0;
			if (ok) addedMsg = { name, text: t('games.added_to', { game: r.game.name, lists: done.join(', ') }) };
			if (r.missed.length > 0) listFailed = { name, text: t('games.add_to_failed', { lists: r.missed.join(', ') }) };
			if (r.dupe !== null) addedMsg = { name, text: t('games.already', { n: r.dupe }) };
			if (r.failed || r.linkErr !== null) addFailed = name;
			if (r.done.length + r.missed.length > 0) live.lists = await api.lists();
		} catch {
			/* the lists event refetches */
		} finally {
			adding = null;
		}
		try {
			live.games = await api.games();
		} catch {
			/* the games event refetches */
		}
		return ok;
	}

	/** Hides or shows a game. The list updates at once and rolls back on failure. */
	async function setHidden(g: HiddenGame, hide: boolean): Promise<void> {
		if (!data) return;
		const before = data.hidden ?? [];
		hideFailed = null;
		data.hidden = hide
			? [...before.filter((h) => h.key !== g.key), g].sort((a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: 'base' }))
			: before.filter((h) => h.key !== g.key);
		if (!hide && data.hidden.length === 0) showHidden = false;
		try {
			await api.setDiscoverHidden(g, hide);
		} catch {
			if (data) data.hidden = before;
			hideFailed = g.key;
		}
	}

	function left(iso: string | null): string {
		const m = minutesLeft(iso, now);
		if (m === null) return t('discover.no_end');
		if (m >= 2 * 1440) return t('discover.left_d', { n: Math.floor(m / 1440) });
		if (m >= 60) return t('discover.left_h', { n: Math.floor(m / 60) });
		return t('discover.left_m', { n: m });
	}

	/** Time until the start: "in 5h". */
	function until(iso: string): string {
		const m = minutesLeft(iso, now) ?? 0;
		if (m >= 2 * 1440) return t('discover.in_d', { n: Math.floor(m / 1440) });
		if (m >= 60) return t('discover.in_h', { n: Math.floor(m / 60) });
		return t('discover.in_m', { n: Math.max(1, m) });
	}

	/** The start in the settings zone: "starts today 21:00", "starts Nov 16". */
	function starts(iso: string): string {
		const time = clock(iso, prefs.zone, prefs.fmt);
		switch (startBucket(iso, now, prefs.zone)) {
			case 'today':
				return t('discover.starts_today', { time });
			case 'tomorrow':
				return t('discover.starts_tomorrow', { time });
			default:
				return t('discover.starts', { date: shortDate(iso, prefs.zone) });
		}
	}

	const ends = (c: DiscoverCampaign) => (c.ends_at ? t('discover.ends', { date: shortDate(c.ends_at, prefs.zone) }) : undefined);

	const name = (p: Platform) => (p === 'twitch' ? 'Twitch' : 'Kick');
</script>

<PageHead title={t('nav.discover')} status={head} {stamp}>
	{#snippet action()}
		<button
			type="button"
			class="btn rf"
			class:spin={refresh.busy}
			class:done={refresh.done}
			disabled={refresh.busy}
			onclick={() => refresh.run()}><Icon name="refresh" />{refreshText}</button
		>
	{/snippet}

	{#if refresh.busy && data}{@render loader()}{/if}
	{#if data}
		{#if twitchState?.error === 'needs_android'}
			<p class="note" role="status">
				<PlatformMark platform="twitch" size="sm" />{t('discover.needs_android')}
				<a href="/settings#accounts">{t('discover.needs_android_link')}</a>
			</p>
		{/if}
		{#each [['twitch', twitchState], ['kick', kickState]] as const as [p, st] (p)}
			{#if st && !st.ok && st.error !== 'needs_android'}
				<p class="note bad" role="alert">
					<Icon name="alert" size={14} />{st.error === 'timeout'
						? t('discover.platform_timeout', { platform: name(p) })
						: t('discover.platform_failed', { platform: name(p) })}
				</p>
			{/if}
		{/each}

		<div class="filters">
			<div class="tabs">
				<div class="seg" role="group" aria-label={t('discover.tabs')}>
					<button type="button" aria-pressed={tab === 'live'} onclick={() => pick('live')}
						>{t('discover.tab_live')}<span class="n">{split.live.length}</span></button
					>
					<button type="button" aria-pressed={tab === 'upcoming'} onclick={() => pick('upcoming')}
						>{t('discover.tab_upcoming')}<span class="n">{split.upcoming.length}</span></button
					>
				</div>
			</div>
			<input
				class="search"
				type="search"
				placeholder={t('discover.search_ph')}
				aria-label={t('discover.search_ph')}
				bind:value={q}
			/>
			<div class="fgroup" role="group" aria-label={t('discover.filter_platform')}>
				<span>{t('discover.filter_platform')}</span>
				<button type="button" class="chip" class:on={platform === 'all'} aria-pressed={platform === 'all'} onclick={() => (platform = 'all')}
					>{t('discover.all')}</button
				>
				{#each ['twitch', 'kick'] as const as p (p)}
					<button type="button" class="chip" class:on={platform === p} aria-pressed={platform === p} onclick={() => (platform = p)}
						><PlatformMark platform={p} size="sm" />{name(p)}</button
					>
				{/each}
			</div>
			<div class="fgroup" role="group" aria-label={t('discover.filter_reward')}>
				<span>{t('discover.filter_reward')}<NewPill since="2.5" /></span>
				{#each [['all', 'discover.all'], ['item', 'discover.reward_item'], ['badge', 'discover.reward_badge'], ['emote', 'discover.reward_emote']] as const as [r, key] (r)}
					<button type="button" class="chip" class:on={reward === r} aria-pressed={reward === r} onclick={() => (reward = r)}>{t(key)}</button>
				{/each}
			</div>
			{#if tab === 'live'}
				<div class="fgroup" role="group" aria-label={t('discover.sort')}>
					<span>{t('discover.sort')}</span>
					{#each [['name', 'discover.sort_name'], ['newest', 'discover.sort_newest'], ['ending', 'discover.sort_ending']] as const as [s, key] (s)}
						<button type="button" class="chip" class:on={sort === s} aria-pressed={sort === s} onclick={() => (sort = s)}>{t(key)}</button>
					{/each}
				</div>
			{/if}
			<label class="toggle">
				<input type="checkbox" bind:checked={hideAdded} />
				<span>{t('discover.hide_added')}</span>
			</label>
			{#if hidden.length > 0}
				<label class="toggle">
					<input type="checkbox" bind:checked={showHidden} />
					<span>{t('discover.show_hidden', { n: hidden.length })}</span>
				</label>
			{/if}
		</div>

		{#if shown.length === 0}
			<p class="empty">
				{groups.length > 0 ? t('discover.no_match') : tab === 'upcoming' ? t('discover.no_upcoming') : t('discover.empty')}
			</p>
		{/if}
		<div class="list">
			{#each shown as g (g.key)}
				{@const isHidden = hiddenKeys.has(g.key)}
				<article class="game" class:hidden={isHidden}>
					<div class="artw"><BoxArt src={g.box_art_url || null} name={g.name} size="lg" /></div>
					<div class="body">
						<div class="status">
							<h3 class="gname">{g.name}</h3>
							<span class="pfs">{#each g.platforms as p (`${g.key}:${p}`)}<PlatformMark platform={p} size="sm" />{/each}</span>
							<span class="add-slot">
								<AddToLists
									game={{ id: '', name: g.name }}
									onShared={g.onShared}
									label={g.onShared ? t('discover.added') : t('discover.add')}
									disabled={adding !== null}
									onadd={(ids) => add(g.name, ids)}
								/>
							</span>
							{#if isHidden}
								<button type="button" class="hide-btn" onclick={() => setHidden(g, false)}
									><Icon name="eye" size={14} />{t('discover.unhide')}</button
								>
							{:else}
								<button
									type="button"
									class="hide-btn"
									title={t('discover.hide_title', { game: g.name })}
									aria-label={t('discover.hide_title', { game: g.name })}
									onclick={() => setHidden(g, true)}><Icon name="eye-off" size={14} />{t('discover.hide')}</button
								>
							{/if}
						</div>
						{#if g.lists.length > 0}<p class="on">{t('games.on_where', { where: g.lists.join(', ') })}</p>{/if}
						{#if addedMsg?.name === g.name}<p class="ok" role="status">{addedMsg.text}</p>{/if}
						{#if listFailed?.name === g.name}<p class="err" role="alert">{listFailed.text}</p>{/if}
						{#if addFailed === g.name}<p class="err" role="alert">{t('discover.add_failed', { game: g.name })}</p>{/if}
						{#if hideFailed === g.key}<p class="err" role="alert">{t('discover.hidden_failed', { game: g.name })}</p>{/if}
						<ul class="camps">
							{#each g.campaigns as c (`${c.platform}/${c.id}`)}
								{@const href = linkHref(c.link_url)}
								{@const watch = longestDrop(c)}
								<li>
									<button
										type="button"
										class="ch"
										data-campaign
										aria-haspopup="dialog"
										title={t('campaign.open')}
										onclick={() => (drawer = { platform: c.platform, id: c.id })}
									>
										<PlatformMark platform={c.platform} />
										<span class="cn">{c.name}</span>
										{#if watch > 0}<small>{etaShort(watch)}</small>{/if}
										{#if tab === 'upcoming' && c.starts_at}
											<small class="when" title={ends(c)}>{until(c.starts_at)}{' · '}<b>{starts(c.starts_at)}</b></small>
										{:else}
											<small title={ends(c)}
												>{#if sort === 'newest' && c.starts_at}{t('discover.started', { date: shortDate(c.starts_at, prefs.zone) })}{' · '}{/if}{left(
													c.ends_at
												)}{#if c.ends_at}{' · '}{ends(c)}{/if}</small
											>
										{/if}
									</button>
									{#if c.needs_link}
										<p class="link">
											<Icon name="alert" size={14} /><span>{t('discover.needs_link')}</span>
											{#if href}<a {href} target="_blank" rel="noopener noreferrer">{t('discover.link')}</a>{/if}
										</p>
									{/if}
									{#if c.rewards.length > 0}
										<ul class="rewards">
											{#each c.rewards as r, i (`${i}:${r.name}`)}
												<li>
													<span class="img"><BoxArt src={r.image_url || null} name={r.name} size="sm" /></span>
													<span class="rn">{r.name}</span>
													{#if r.minutes > 0}<small>{t('discover.minutes', { n: formatInt(r.minutes) })}</small>{/if}
												</li>
											{/each}
										</ul>
									{:else}
										<p class="muted">{tab === 'upcoming' ? t('discover.no_drops_yet') : t('discover.no_rewards')}</p>
									{/if}
								</li>
							{/each}
						</ul>
					</div>
				</article>
			{/each}
		</div>
	{:else if failed}
		<div class="empty err" role="status">
			{t('discover.failed')}
			<button type="button" class="btn" disabled={busy} onclick={() => load()}>{t('discover.retry')}</button>
		</div>
	{:else}
		<div class="empty">{@render loader()}</div>
	{/if}
	{#if data && failed}<p class="note bad" role="alert"><Icon name="alert" size={14} />{t('discover.failed')}</p>{/if}
</PageHead>

<CampaignDrawer target={drawer} onclose={() => (drawer = null)} />

{#snippet loader()}
	<div class="loading" role="status">
		<div class="lbar" aria-hidden="true"><i></i></div>
		<span>{t('discover.loading')}</span>
	</div>
{/snippet}

<style>
	.btn {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		font-size: 12px;
		font-weight: 500;
		background: var(--surface-2);
		border: 1px solid var(--border);
		border-radius: 6px;
		padding: 3px 9px;
		color: var(--text);
		white-space: nowrap;
		cursor: pointer;
	}
	.btn:hover:not([disabled]) {
		border-color: var(--t3);
		background: var(--surface-3);
	}
	.btn[disabled] {
		opacity: 0.45;
		cursor: default;
	}
	.btn:focus-visible,
	.seg button:focus-visible,
	.chip:focus-visible,
	.search:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}
	.note {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 6px 8px;
		margin: 0 0 10px;
		font-size: 13px;
		color: var(--t2);
	}
	.note.bad {
		color: var(--red);
	}
	.note a,
	.link a {
		color: var(--accent);
		font-weight: 500;
	}
	.filters {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 6px 16px;
		margin-bottom: 14px;
	}
	.tabs {
		flex: 0 0 100%;
		display: flex;
		align-items: center;
	}
	.seg {
		display: flex;
	}
	.seg button {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		font: inherit;
		font-size: 13px;
		font-weight: 500;
		padding: 5px 14px;
		border: 1px solid var(--border);
		background: var(--surface);
		color: var(--t2);
		cursor: pointer;
	}
	.seg button:first-child {
		border-radius: 8px 0 0 8px;
	}
	.seg button + button {
		border-left: 0;
		border-radius: 0 8px 8px 0;
	}
	.seg button:hover {
		color: var(--text);
	}
	.seg button[aria-pressed='true'] {
		background: var(--accent-soft);
		color: var(--text);
	}
	.seg .n {
		font: 12px var(--mono);
		color: var(--t3);
	}
	.search {
		flex: 1 1 100%;
		min-width: 0;
		max-width: 320px;
		font-size: 13px;
		color: var(--text);
		background: var(--surface-2);
		border: 1px solid var(--border);
		border-radius: 6px;
		padding: 4px 10px;
	}
	.fgroup {
		display: flex;
		align-items: center;
		gap: 4px;
		flex-wrap: wrap;
	}
	.fgroup > span {
		font-size: 12px;
		color: var(--t3);
		text-transform: uppercase;
		letter-spacing: 0.06em;
		font-weight: 600;
		margin-right: 4px;
	}
	.chip {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		font-size: 12px;
		color: var(--t2);
		background: transparent;
		border: 1px solid var(--border);
		border-radius: 999px;
		padding: 2px 10px;
		cursor: pointer;
	}
	.chip:hover {
		color: var(--text);
		border-color: var(--t3);
	}
	.chip.on {
		color: var(--text);
		background: var(--accent-soft);
		border-color: color-mix(in srgb, var(--accent) 50%, transparent);
	}
	.toggle {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		font-size: 12px;
		color: var(--t2);
		cursor: pointer;
	}
	.toggle input {
		accent-color: var(--accent);
		margin: 0;
	}
	.game {
		display: grid;
		grid-template-columns: 116px minmax(0, 1fr);
		border: 1px solid var(--border-soft);
		border-radius: 10px;
		background: var(--surface);
	}
	.game + .game {
		margin-top: 10px;
	}
	.artw {
		position: relative;
		overflow: hidden;
		border-radius: 9px 0 0 9px;
		display: grid;
		min-height: 112px;
	}
	.artw :global(.art) {
		min-height: 112px;
	}
	.body {
		padding: 14px 18px;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 10px;
	}
	.status {
		display: flex;
		align-items: center;
		gap: 6px 8px;
		flex-wrap: wrap;
	}
	.gname {
		margin: 0 4px 0 0;
		font-size: 15px;
		font-weight: 600;
		letter-spacing: -0.01em;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
		min-width: 0;
	}
	.pfs {
		display: inline-flex;
		gap: 4px;
	}
	.add-slot {
		margin-left: auto;
		display: inline-flex;
		align-items: center;
	}
	.ok {
		margin: 0;
		font-size: 12px;
		color: var(--green);
	}
	.on {
		margin: 0;
		font-size: 12px;
		color: var(--t3);
	}
	.hide-btn {
		display: inline-flex;
		align-items: center;
		gap: 5px;
		font-size: 12.5px;
		font-weight: 500;
		padding: 4px 8px;
		border-radius: 6px;
		border: 1px solid transparent;
		background: none;
		color: var(--t3);
		cursor: pointer;
		white-space: nowrap;
	}
	.hide-btn:hover {
		color: var(--text);
		border-color: var(--border);
	}
	.hide-btn:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}
	.game.hidden .artw,
	.game.hidden .gname,
	.game.hidden .camps {
		opacity: 0.5;
	}
	.camps,
	.rewards {
		margin: 0;
		padding: 0;
		list-style: none;
		display: grid;
	}
	.camps {
		gap: 12px;
	}
	.camps > li {
		display: grid;
		gap: 6px;
		min-width: 0;
	}
	.ch {
		display: grid;
		grid-template-columns: 14px minmax(0, 1fr) repeat(2, auto);
		gap: 10px;
		align-items: center;
		width: 100%;
		margin: -4px -6px;
		padding: 4px 6px;
		box-sizing: content-box;
		border: 0;
		border-radius: 6px;
		background: none;
		color: inherit;
		font: inherit;
		font-size: 13px;
		text-align: left;
		cursor: pointer;
	}
	.ch:hover {
		background: var(--surface-2);
	}
	.ch:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 0;
	}
	.cn {
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
		font-weight: 500;
	}
	.ch small {
		color: var(--t3);
		font: 12px var(--mono);
		white-space: nowrap;
	}
	.ch small.when b {
		font-weight: 500;
		color: var(--accent);
		white-space: nowrap;
	}
	.link {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 4px 8px;
		margin: 0 0 0 24px;
		color: var(--amber);
		font-size: 12px;
	}
	.rewards {
		margin-left: 24px;
		grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
		gap: 6px 12px;
	}
	.rewards li {
		display: grid;
		grid-template-columns: 28px minmax(0, 1fr) auto;
		gap: 8px;
		align-items: center;
		font-size: 12px;
		min-width: 0;
	}
	.img {
		width: 28px;
		height: 28px;
		border-radius: 4px;
		overflow: hidden;
		display: block;
	}
	.img :global(.art) {
		min-height: 0;
	}
	.rn {
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
		color: var(--t2);
	}
	.rewards small {
		font: 12px var(--mono);
		color: var(--t3);
		white-space: nowrap;
	}
	.muted {
		margin: 0 0 0 24px;
		color: var(--t3);
		font-size: 12px;
	}
	.err {
		margin: 0;
		color: var(--red);
		font-size: 12px;
	}
	.loading {
		display: grid;
		gap: 8px;
		justify-items: center;
		margin: 0 0 10px;
		font-size: 13px;
		color: var(--t2);
	}
	.empty .loading {
		margin: 0;
	}
	.lbar {
		width: min(320px, 100%);
		height: 4px;
		border-radius: 2px;
		background: var(--surface-3);
		overflow: hidden;
	}
	.lbar i {
		display: block;
		width: 35%;
		height: 100%;
		border-radius: 2px;
		background: var(--accent);
		animation: slide 1.2s ease-in-out infinite;
	}
	@keyframes slide {
		from {
			transform: translateX(-100%);
		}
		to {
			transform: translateX(290%);
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.lbar i {
			width: 100%;
			animation: none;
			opacity: 0.5;
		}
	}
	.empty {
		padding: 28px 16px;
		text-align: center;
		color: var(--t3);
		font-size: 13px;
		border: 1px dashed var(--border);
		border-radius: 10px;
		margin: 0;
	}
	.empty.err {
		display: flex;
		align-items: center;
		justify-content: center;
		gap: 10px;
		color: var(--red);
	}
	@media (max-width: 720px) {
		.search {
			font-size: 16px;
		}
		.game {
			grid-template-columns: 64px minmax(0, 1fr);
		}
		.artw,
		.artw :global(.art) {
			min-height: 0;
		}
		.body {
			padding: 12px 14px;
		}
		.ch {
			grid-template-columns: 14px minmax(0, 1fr);
		}
		.ch small {
			grid-column: 2;
			margin-top: -4px;
			white-space: normal;
		}
		.rewards,
		.link,
		.muted {
			margin-left: 0;
		}
	}
</style>
