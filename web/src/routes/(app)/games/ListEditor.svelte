<script lang="ts">
	import { onDestroy, untrack } from 'svelte';
	import { api } from '$lib/app';
	import { ApiError } from '$lib/api/client';
	import type { GameList, ListGame, SearchHit } from '$lib/api/types';
	import { addGame, freeName, hasGame, isLink, nameProblem, onList, sameList, sharedGames } from '$lib/account-games';
	import { reorder } from '$lib/drag';
	import { linkErrorKey, matchParts, moveTarget, suggestions } from '$lib/games';
	import { moveItem } from '$lib/upnext';
	import Hint, { type HintExample } from '$lib/components/Hint.svelte';
	import { t, tn } from '$lib/i18n/index.svelte';
	import { getLive } from '$lib/live-context';

	/**
	 * Editor for one named list, or a new one when list is null, shown in a
	 * dialog. draft is the game count while unsaved, else null.
	 */
	let {
		list,
		onsaved,
		oncancel,
		draft = $bindable(null)
	}: { list: GameList | null; onsaved: () => void; oncancel: () => void; draft?: number | null } = $props();

	const live = getLive();
	// Read once: the draft stays put while lists change underneath.
	const start = untrack(() => list);
	const shared = $derived(sharedGames(live.games?.games ?? []));
	// A new list starts as a copy of the Shared list.
	let name = $state(start?.name ?? untrack(() => freeName((n) => t('games.list_default', { n }), live.lists)));
	let games = $state<ListGame[]>(start ? start.games.map((g) => ({ ...g })) : untrack(() => shared));
	let origin = $state<string | null>(start ? null : t('games.origin_prefill'));
	let copyFrom = $state('');
	let nameErr = $state<string | null>(null);
	let failed = $state<string | null>(null);
	let saving = $state(false);
	let drag = $state<{ from: number; to: number } | null>(null);
	const rows = $derived(drag ? moveItem(games, drag.from, drag.to) : games);
	const dragOpts = {
		enabled: () => !saving,
		onStart: (from: number) => (drag = { from, to: from }),
		onMove: (to: number) => {
			if (drag) drag.to = to;
		},
		onEnd: (from: number, to: number) => {
			drag = null;
			games = moveItem(games, from, to);
		},
		onCancel: () => (drag = null)
	};
	let confirming = $state(false);
	let q = $state('');
	let hits = $state<SearchHit[]>([]);
	let linkErr = $state<string | null>(null);
	let resolving = $state(false);
	const examples: HintExample[] = [
		{ platform: 'twitch', label: 'twitch.tv/directory/category/rust', value: 'https://www.twitch.tv/directory/category/rust' },
		{ platform: 'kick', label: 'kick.com/category/rust', value: 'https://kick.com/category/rust' }
	];
	let seq = 0;
	let timer: ReturnType<typeof setTimeout> | undefined;
	onDestroy(() => clearTimeout(timer));

	const dirty = $derived(start === null || name.trim() !== start.name || !sameList(games, start.games));
	const users = $derived(start ? onList(live.accounts, start.id) : 0);
	const sources = $derived(live.lists.filter((l) => l.id !== start?.id));
	const sugg = $derived(suggestions(hits, q));
	$effect(() => {
		draft = dirty ? games.length : null;
	});

	function copy(from: ListGame[], label: string): void {
		games = from.map((g) => ({ ...g }));
		origin = t('games.origin_copied', { name: label });
	}

	function copyList(id: string): void {
		const l = live.lists.find((x) => x.id === id);
		if (l) copy(l.games, l.name);
		copyFrom = '';
	}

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
		games = addGame(games, g);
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
		const why = nameProblem(name, live.lists, start?.id ?? null);
		failed = null;
		nameErr = why === 'taken' ? 'games.name_taken' : why === 'length' ? 'games.name_length' : null;
		if (nameErr) return;
		saving = true;
		try {
			if (start) await api.updateList(start.id, name.trim(), games);
			else await api.createList(name.trim(), games);
			onsaved();
		} catch (e) {
			if (e instanceof ApiError && e.code === 'name_taken') nameErr = 'games.name_taken';
			else if (e instanceof ApiError && e.status === 400) nameErr = 'games.list_bad';
			else failed = 'games.list_save_failed';
		} finally {
			saving = false;
		}
	}

	async function remove(): Promise<void> {
		if (!start) return;
		saving = true;
		failed = null;
		try {
			await api.deleteList(start.id);
			onsaved();
		} catch {
			failed = 'games.delete_failed';
		} finally {
			saving = false;
		}
	}
</script>

<label class="row"
	>{t('games.list_name')}
	<input class="inp" bind:value={name} oninput={() => (nameErr = null)} aria-invalid={nameErr !== null} autocomplete="off" />
</label>
{#if nameErr}<p class="bad name" role="alert">{t(nameErr)}</p>{/if}
{#if users > 0}<p class="sub">{tn('games.used_by', users)}</p>{/if}

<div class="tools">
	<button type="button" class="btn sm" onclick={() => copy(shared, t('games.shared'))}>{t('games.copy_shared')}</button>
	{#if sources.length > 0}
		<select class="sel" bind:value={copyFrom} onchange={() => copyList(copyFrom)} aria-label={t('games.copy_from')}>
			<option value="">{t('games.copy_from')}</option>
			{#each sources as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
		</select>
	{/if}
	<button
		type="button"
		class="btn sm danger"
		disabled={games.length === 0}
		onclick={() => {
			games = [];
			origin = t('games.origin_cleared');
		}}>{t('games.clear_all')}</button
	>
</div>
{#if origin && dirty}<p class="note">{origin} {t('games.save_to_apply')}</p>{/if}

{#if games.length === 0}
	<p class="empty">{t('accounts.games_empty')}</p>
{:else}
	<ol class="gl" use:reorder={dragOpts}>
		{#each rows as g, i (g.id || `n:${g.name}`)}
			<li class:dragging={drag !== null && games[drag.from] === g}>
				<span class="n">{i + 1}</span>
				<span class="nm">{g.name}</span>
				<button type="button" class="mini" aria-label={t('accounts.move_up')} title={t('accounts.move_up')} disabled={i === 0} onclick={(e) => (games = moveItem(games, i, moveTarget(games.length, i, -1, e.shiftKey)))}>
					<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m6 15 6-6 6 6" /></svg>
				</button>
				<button
					type="button"
					class="mini"
					aria-label={t('accounts.move_down')}
					title={t('accounts.move_down')}
					disabled={i === games.length - 1}
					onclick={(e) => (games = moveItem(games, i, moveTarget(games.length, i, 1, e.shiftKey)))}
				>
					<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
				</button>
				<button
					type="button"
					class="mini"
					aria-label={t('accounts.games_remove', { game: g.name })}
					title={t('accounts.games_remove', { game: g.name })}
					onclick={() => (games = games.filter((_, j) => j !== i))}
				>
					<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M18 6 6 18M6 6l12 12" /></svg>
				</button>
			</li>
		{/each}
	</ol>
{/if}
<input
	class="inp search"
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
			{@const has = hasGame(games, g)}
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
{:else if !q.trim()}
	<Hint
		{examples}
		onpick={(v) => {
			q = v;
			onInput();
		}}
	/>
{/if}
{#if linkErr}<p class="bad" role="alert">{t(linkErr)}</p>{/if}

{#if failed}<p class="bad" role="alert">{t(failed)}</p>{/if}
{#if confirming && start}
	<div class="confirm" role="group" aria-label={t('games.delete_list')}>
		<span>{t('games.delete_ask', { name: start.name })}</span>
		<button type="button" class="btn sm" onclick={() => (confirming = false)}>{t('accounts.cancel')}</button>
		<button type="button" class="btn sm danger" disabled={saving} onclick={remove}>{t('games.delete')}</button>
	</div>
{/if}
<div class="foot">
	{#if start && !confirming}
		<button type="button" class="btn danger left" onclick={() => (confirming = true)}>{t('games.delete_list')}</button>
	{/if}
	<button type="button" class="btn" onclick={oncancel}>{t('accounts.cancel')}</button>
	<button type="button" class="btn primary" disabled={!dirty || saving} onclick={save}>{t('games.save_n', { n: games.length })}</button>
</div>

<style>
	.row {
		display: flex;
		align-items: center;
		gap: 10px;
		margin-bottom: 10px;
		color: var(--t2);
		font-size: 13px;
	}
	.row .inp {
		flex: 1;
	}
	.sub {
		margin: 0 0 12px;
		color: var(--t2);
		font-size: 13px;
	}
	.tools {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 6px;
	}
	.sel {
		min-width: 0;
		max-width: 100%;
		height: 30px;
		padding: 0 26px 0 8px;
		border: 1px solid var(--border);
		border-radius: 6px;
		background: var(--surface-2)
			url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24' fill='none' stroke='%23a3acb7' stroke-width='2' stroke-linecap='round'%3E%3Cpath d='m6 9 6 6 6-6'/%3E%3C/svg%3E")
			no-repeat right 7px center / 13px;
		appearance: none;
		text-overflow: ellipsis;
		color: var(--text);
		font: 12.5px var(--font);
	}
	.note {
		margin: 10px 0 0;
		padding: 6px 10px;
		border-radius: 6px;
		background: var(--amber-soft);
		color: var(--amber);
		font-size: 13px;
	}
	.empty {
		margin: 14px 0 0;
		font-size: 13px;
		color: var(--t2);
	}
	.bad {
		margin: 12px 0 0;
		color: var(--red);
		font-size: 12.5px;
	}
	.bad.name {
		margin: -4px 0 10px;
	}
	.gl {
		list-style: none;
		margin: 12px 0 0;
		padding: 0;
		border: 1px solid var(--border-soft);
		border-radius: 8px;
		max-height: 260px;
		overflow: auto;
	}
	.gl li {
		display: flex;
		align-items: center;
		gap: 6px;
		padding: 6px 8px 6px 10px;
		font-size: 13px;
	}
	.gl li.dragging {
		background: var(--surface-2);
		box-shadow: 0 8px 24px rgb(0 0 0 / 0.35);
		position: relative;
		z-index: 1;
	}
	.gl li + li {
		border-top: 1px solid var(--border-soft);
	}
	.sugg {
		margin-top: 6px;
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
	.mini:hover:not(:disabled) {
		border-color: var(--border);
		color: var(--text);
		background: var(--surface-2);
	}
	.mini:disabled {
		opacity: 0.35;
		cursor: default;
	}
	.search {
		width: 100%;
		margin-top: 12px;
		box-sizing: border-box;
	}
	.inp {
		height: 34px;
		padding: 0 10px;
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
	.inp[aria-invalid='true'] {
		border-color: var(--red);
	}
	.confirm {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 8px;
		margin-top: 14px;
		font-size: 13px;
	}
	.confirm span {
		flex: 1;
		min-width: 0;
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
	.btn.sm {
		padding: 4px 10px;
		font-size: 12.5px;
	}
	.btn.danger:not(:disabled) {
		color: var(--red);
	}
	.btn:hover:not(:disabled) {
		border-color: var(--t2);
	}
	.btn:disabled {
		opacity: 0.6;
		cursor: default;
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
		flex-wrap: wrap;
		justify-content: flex-end;
		gap: 8px;
		margin-top: 18px;
	}
	.left {
		margin-right: auto;
	}
</style>
