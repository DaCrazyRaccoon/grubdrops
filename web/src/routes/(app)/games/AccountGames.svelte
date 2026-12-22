<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { api } from '$lib/app';
	import type { Account, ListGame, SearchHit } from '$lib/api/types';
	import { addGame, flip, gamesOn, hasGame, isLink, mineCount, sameList, sharedGames } from '$lib/account-games';
	import { linkErrorKey, matchParts, suggestions } from '$lib/games';
	import NewPill from '$lib/components/NewPill.svelte';
	import { t } from '$lib/i18n/index.svelte';
	import { getLive } from '$lib/live-context';

	/**
	 * One account's games, shown in a dialog: the list it mines, the games of
	 * that list it skips, and the extra games it mines after them. draft is the count it would mine while unsaved, else null.
	 */
	let {
		account,
		onsaved,
		oncancel,
		draft = $bindable(null)
	}: { account: Account; onsaved: () => void; oncancel: () => void; draft?: number | null } = $props();

	const live = getLive();
	let loaded = $state(false);
	let loadFailed = $state(false);
	let fetched = $state<ListGame[]>([]);
	// The select value; '' is the Shared list.
	let listId = $state('');
	let skip = $state<string[]>([]);
	let extra = $state<ListGame[]>([]);
	let q = $state('');
	let hits = $state<SearchHit[]>([]);
	let linkErr = $state<string | null>(null);
	let resolving = $state(false);
	let seq = 0;
	let timer: ReturnType<typeof setTimeout> | undefined;
	onDestroy(() => clearTimeout(timer));
	// What the server holds, for the unsaved check.
	let saved: { listId: string; skip: string[]; extra: ListGame[] } = { listId: '', skip: [], extra: [] };
	let saving = $state(false);
	let saveFailed = $state(false);

	const shared = $derived(live.games ? sharedGames(live.games.games) : fetched);
	const games = $derived(gamesOn(listId || null, shared, live.lists));
	const sugg = $derived(suggestions(hits, q));
	const count = $derived(mineCount(games, skip, extra));
	const listName = $derived(listId ? (live.lists.find((l) => l.id === listId)?.name ?? '') : t('games.shared'));
	const dirty = $derived(
		loaded &&
			(listId !== saved.listId ||
				skip.length !== saved.skip.length ||
				skip.some((x) => !saved.skip.includes(x)) ||
				!sameList(extra, saved.extra))
	);
	$effect(() => {
		draft = dirty ? count : null;
	});

	onMount(async () => {
		try {
			const [mine, global] = await Promise.all([api.accountGames(account.id), live.games ? null : api.games()]);
			if (global) fetched = sharedGames(global.games);
			saved = { listId: mine.list_id ?? '', skip: mine.skip, extra: mine.extra };
			listId = saved.listId;
			skip = [...mine.skip];
			extra = [...mine.extra];
			loaded = true;
		} catch {
			loadFailed = true;
		}
	});

	function onInput(): void {
		clearTimeout(timer);
		linkErr = null;
		const text = q.trim();
		const mine = ++seq;
		if (!text || isLink(text)) {
			hits = [];
			return;
		}
		timer = setTimeout(async () => {
			try {
				const r = await api.searchGames(text);
				if (mine === seq) hits = r;
			} catch {
				if (mine === seq) hits = [];
			}
		}, 200);
	}

	function add(g: ListGame): void {
		extra = addGame(extra, g);
		q = '';
		hits = [];
		seq++;
	}

	/** Adds the game behind a pasted category link, under the platform's name. */
	async function addLink(link: string): Promise<void> {
		resolving = true;
		linkErr = null;
		try {
			add(await api.resolveLink(link.trim()));
		} catch (e) {
			linkErr = linkErrorKey(e) ?? 'games.link_failed';
		} finally {
			resolving = false;
		}
	}

	function submit(): void {
		const text = q.trim();
		if (!text || resolving) return;
		if (isLink(text)) void addLink(text);
		else add({ id: '', name: q });
	}

	async function save(): Promise<void> {
		saving = true;
		saveFailed = false;
		try {
			await api.setAccountGames(
				account.id,
				listId || null,
				skip.filter((id) => games.some((g) => g.id === id)),
				extra
			);
			onsaved();
		} catch {
			saveFailed = true;
		} finally {
			saving = false;
		}
	}
</script>

{#if loadFailed}
	<p class="bad" role="alert">{t('accounts.games_load_failed')}</p>
{:else if loaded}
	<label class="row"
		>{t('games.list_label')}
		<select class="sel" bind:value={listId} onchange={() => (skip = [])}>
			<option value="">{t('games.shared')}</option>
			{#each live.lists as l (l.id)}<option value={l.id}>{l.name}</option>{/each}
		</select>
	</label>
	<p class="sub">{t('games.mines_of', { n: count, list: listName })}</p>
	{#if games.length === 0}
		<p class="empty">{t('games.list_empty')}</p>
	{:else}
		<ul class="gl">
			{#each games as g, i (g.id)}
				{@const off = skip.includes(g.id)}
				<li class:off>
					<label class="chk">
						<input type="checkbox" checked={!off} onchange={() => (skip = flip(skip, g.id))} />
						<span class="n">{i + 1}</span>
						<span class="nm">{g.name}</span>
					</label>
					{#if off}<span class="tag">{t('games.skipped')}</span>{/if}
				</li>
			{/each}
		</ul>
	{/if}

	<h3 class="xh">{t('games.extra_h')}<NewPill since="2.5" /></h3>
	<p class="sub">{t('games.extra_sub')}</p>
	{#if extra.length > 0}
		<ul class="gl">
			{#each extra as g (g.id || `n:${g.name}`)}
				<li>
					<span class="nm">{g.name}</span>
					{#if g.id && games.some((x) => x.id === g.id)}<span class="tag">{t('games.already_on')}</span>{/if}
					<button
						type="button"
						class="mini"
						aria-label={t('accounts.games_remove', { game: g.name })}
						title={t('accounts.games_remove', { game: g.name })}
						onclick={() => (extra = extra.filter((x) => x !== g))}
					>
						<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M18 6 6 18M6 6l12 12" /></svg>
					</button>
				</li>
			{/each}
		</ul>
	{/if}
	<input
		class="inp"
		type="search"
		bind:value={q}
		oninput={onInput}
		onkeydown={(e) => {
			if (e.key === 'Enter') {
				e.preventDefault();
				submit();
			}
		}}
		disabled={resolving}
		placeholder={t('games.add_ph')}
		aria-label={t('games.add_label')}
		autocomplete="off"
	/>
	{#if sugg.length > 0}
		<ul class="gl sugg">
			{#each sugg as s (s.kind === 'hit' ? `h:${s.hit.id || `n:${s.hit.name}`}` : 'add')}
				{@const g = s.kind === 'hit' ? { id: s.hit.id, name: s.hit.name } : { id: '', name: s.name }}
				{@const has = hasGame([...games, ...extra], g)}
				<li>
					{#if s.kind === 'hit'}
						{@const m = matchParts(s.hit.name, q)}
						<span class="nm">{m.pre}{#if m.hit}<mark>{m.hit}</mark>{/if}{m.post}</span>
					{:else}
						<span class="nm">{t('games.add_named', { name: s.name })}</span>
					{/if}
					<button type="button" class="btn sm" disabled={has} onclick={() => add(g)}>{has ? t('games.added') : t('games.add')}</button>
				</li>
			{/each}
		</ul>
	{:else if isLink(q)}
		<ul class="gl sugg">
			<li>
				<span class="nm">{q.trim()}</span>
				<button type="button" class="btn sm" disabled={resolving} onclick={submit}>{t('games.add')}</button>
			</li>
		</ul>
	{/if}
	{#if linkErr}<p class="bad" role="alert">{t(linkErr)}</p>{/if}

	{#if saveFailed}<p class="bad" role="alert">{t('accounts.games_failed')}</p>{/if}
	<div class="foot">
		<button type="button" class="btn" onclick={oncancel}>{t('accounts.cancel')}</button>
		<button type="button" class="btn primary" disabled={!dirty || saving} onclick={save}>{t('games.save_n', { n: count })}</button>
	</div>
{/if}

<style>
	.row {
		display: flex;
		align-items: center;
		gap: 10px;
		margin-bottom: 10px;
		color: var(--t2);
		font-size: 13px;
	}
	.sel {
		flex: 1;
		min-width: 0;
		height: 32px;
		padding: 0 28px 0 8px;
		border: 1px solid var(--border);
		border-radius: 6px;
		background: var(--surface-2)
			url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24' fill='none' stroke='%23a3acb7' stroke-width='2' stroke-linecap='round'%3E%3Cpath d='m6 9 6 6 6-6'/%3E%3C/svg%3E")
			no-repeat right 8px center / 14px;
		appearance: none;
		text-overflow: ellipsis;
		color: var(--text);
		font: 13px var(--font);
	}
	.sub {
		margin: 0 0 12px;
		color: var(--t2);
		font-size: 13px;
	}
	.empty {
		margin: 14px 0 0;
		font-size: 13px;
		color: var(--t2);
	}
	.xh {
		margin: 18px 0 4px;
		font-size: 13px;
		font-weight: 600;
	}
	.inp {
		width: 100%;
		height: 34px;
		margin-top: 10px;
		padding: 0 10px;
		box-sizing: border-box;
		border: 1px solid var(--border);
		border-radius: 7px;
		background: var(--surface);
		color: var(--text);
		font: 13px var(--font);
	}
	.inp:focus {
		outline: 0;
		border-color: var(--accent);
		box-shadow: 0 0 0 3px var(--accent-soft);
	}
	.sugg {
		margin-top: 6px;
	}
	.nm mark {
		background: none;
		color: var(--accent);
	}
	.mini {
		width: 24px;
		height: 24px;
		display: grid;
		place-items: center;
		padding: 0;
		border: 1px solid transparent;
		border-radius: 5px;
		background: none;
		color: var(--t2);
		cursor: pointer;
		flex: none;
	}
	.mini svg {
		width: 14px;
		height: 14px;
		fill: none;
		stroke: currentColor;
		stroke-width: 2;
		stroke-linecap: round;
		stroke-linejoin: round;
	}
	.mini:hover {
		border-color: var(--border);
		color: var(--text);
		background: var(--surface-2);
	}
	.bad {
		margin: 12px 0 0;
		color: var(--red);
		font-size: 12.5px;
	}
	.gl {
		list-style: none;
		margin: 0;
		padding: 0;
		border: 1px solid var(--border-soft);
		border-radius: 8px;
		max-height: 300px;
		overflow: auto;
	}
	.gl li {
		display: flex;
		align-items: center;
		gap: 6px;
		padding: 6px 8px 6px 10px;
		font-size: 13px;
	}
	.gl li + li {
		border-top: 1px solid var(--border-soft);
	}
	.gl li.off .nm {
		color: var(--t3);
		text-decoration: line-through;
	}
	.chk {
		flex: 1;
		min-width: 0;
		display: flex;
		align-items: center;
		gap: 6px;
		cursor: pointer;
	}
	.n {
		width: 18px;
		font: 12px var(--mono);
		color: var(--t3);
		text-align: right;
		flex: none;
	}
	.nm {
		flex: 1;
		min-width: 0;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.tag {
		color: var(--t3);
		font-size: 12px;
		flex: none;
	}
	.btn {
		display: inline-flex;
		align-items: center;
		font: inherit;
		font-size: 13px;
		font-weight: 500;
		padding: 5px 12px;
		border-radius: 7px;
		border: 1px solid var(--border);
		background: var(--surface-2);
		color: var(--text);
		white-space: nowrap;
		cursor: pointer;
	}
	.btn:hover:not(:disabled) {
		border-color: var(--t2);
	}
	.btn:disabled {
		opacity: 0.6;
		cursor: default;
	}
	.btn.sm {
		padding: 4px 10px;
		font-size: 12.5px;
	}
	.btn:focus-visible,
	.mini:focus-visible,
	.sel:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}
	.btn.primary {
		background: var(--accent-strong);
		border-color: var(--accent-strong);
		color: #fff;
	}
	.btn.primary:hover:not(:disabled) {
		background: color-mix(in srgb, var(--accent-strong) 85%, #fff);
	}
	.foot {
		display: flex;
		justify-content: flex-end;
		gap: 8px;
		margin-top: 18px;
	}
</style>
