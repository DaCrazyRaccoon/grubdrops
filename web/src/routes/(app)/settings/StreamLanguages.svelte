<script lang="ts">
	import { tick } from 'svelte';
	import type { SettingsPatch } from '$lib/api/types';
	import { reorder } from '$lib/drag';
	import { moveTarget } from '$lib/games';
	import { i18n, t } from '$lib/i18n/index.svelte';
	import Icon from '$lib/components/Icon.svelte';
	import NewPill from '$lib/components/NewPill.svelte';
	import { MAX_STREAM_LANGUAGES, STREAM_LANGUAGES, languageName } from '$lib/settings';
	import { moveItem } from '$lib/upnext';

	let {
		langs,
		save,
		failed
	}: {
		langs: string[];
		save: (key: string, p: SettingsPatch) => Promise<boolean>;
		failed: boolean;
	} = $props();

	const options = $derived(
		STREAM_LANGUAGES.filter((c) => !langs.includes(c))
			.map((code) => ({ code, name: languageName(code, i18n.lang) }))
			.sort((a, b) => a.name.localeCompare(b.name, i18n.lang))
	);
	// One save at a time, so a slow earlier answer can't undo a later order.
	let saving = false;
	async function set(next: string[]): Promise<boolean> {
		if (saving) return false;
		saving = true;
		const ok = await save('stream_languages', { stream_languages: next });
		saving = false;
		return ok;
	}

	let list = $state<HTMLElement>();
	let drag = $state<{ from: number; to: number } | null>(null);
	const rows = $derived(drag ? moveItem(langs, drag.from, drag.to) : langs);
	const dragOpts = {
		enabled: () => !saving && langs.length > 1,
		onStart: (from: number) => (drag = { from, to: from }),
		onMove: (to: number) => {
			if (drag) drag.to = to;
		},
		onEnd: (from: number, to: number) => {
			drag = null;
			if (from !== to) void set(moveItem(langs, from, to));
		},
		onCancel: () => (drag = null)
	};

	async function move(i: number, dir: -1 | 1, toEnd: boolean): Promise<void> {
		const to = moveTarget(langs.length, i, dir, toEnd);
		void set(moveItem(langs, i, to));
		// Moving the row drops keyboard focus: put it back on the same arrow,
		// or on the other one at the end of the list.
		await tick();
		const [up, down] = list?.children[to]?.querySelectorAll('button') ?? [];
		const [same, other] = dir < 0 ? [up, down] : [down, up];
		(same?.disabled ? other : same)?.focus();
	}

	// Add confirms the pick: arrow keys and letters already change a closed
	// list, so saving on change would add whatever they pass over.
	let picked = $state('');
	let sel = $state<HTMLSelectElement>();
	async function add(): Promise<void> {
		if (picked === '' || langs.includes(picked) || !(await set([...langs, picked]))) return;
		picked = '';
		// The button is now disabled, or gone with the list full, which would
		// drop keyboard focus.
		await tick();
		(sel ?? list?.lastElementChild?.querySelector<HTMLElement>('button:not(:disabled)'))?.focus();
	}

	async function remove(i: number): Promise<void> {
		void set(langs.filter((_, j) => j !== i));
		await tick();
		const next = list?.children[Math.min(i, langs.length - 1)];
		(next?.querySelector<HTMLElement>('button:last-child') ?? sel)?.focus();
	}
</script>

<div class="row">
	<div class="lbl">
		<b id="langs-l">{t('settings.stream_languages')}<NewPill since="2.6" /></b>
		<small>{t('settings.stream_languages_sub')}</small>
		{#if langs.length > 0}
			<ol aria-labelledby="langs-l" bind:this={list} use:reorder={dragOpts}>
				{#each rows as code, i (code)}
					{@const name = languageName(code, i18n.lang)}
					<li class:movable={rows.length > 1} class:dragging={drag?.to === i}>
						<span class="n" aria-hidden="true">{i + 1}</span>
						<span class="nm">{name}</span>
						{#if rows.length > 1}
							<button type="button" aria-label={t('welcome.move_up', { game: name })} disabled={i === 0} onclick={(e) => move(i, -1, e.shiftKey)}>
								<Icon name="chevron-up" size={14} />
							</button>
							<button type="button" aria-label={t('welcome.move_down', { game: name })} disabled={i === rows.length - 1} onclick={(e) => move(i, 1, e.shiftKey)}>
								<Icon name="chevron-down" size={14} />
							</button>
						{/if}
						<button type="button" aria-label={t('welcome.remove', { game: name })} onclick={() => remove(i)}>
							<Icon name="x" size={14} />
						</button>
					</li>
				{/each}
			</ol>
		{/if}
		<!-- Below the list, so a failed save never moves a row under the pointer. -->
		{#if failed}<small class="bad">{t('settings.save_failed')}</small>{/if}
	</div>
	{#if langs.length < MAX_STREAM_LANGUAGES}
		<div class="inline">
			<select class="sel" id="stream-lang" aria-labelledby="langs-l" autocomplete="off" bind:this={sel} bind:value={picked}>
				<option value="" disabled>{t('settings.stream_languages_add')}</option>
				{#each options as o (o.code)}<option value={o.code}>{o.name}</option>{/each}
			</select>
			<button type="button" class="btn" disabled={picked === ''} onclick={add}>{t('force.add_btn')}</button>
		</div>
	{/if}
</div>

<style>
	.bad {
		color: var(--red);
	}
	ol + .bad {
		margin-top: 6px;
	}
	ol {
		max-width: 280px;
		margin: 10px 0 0;
		padding: 0;
		border: 1px solid var(--border-soft);
		border-radius: 8px;
		list-style: none;
	}
	li {
		display: flex;
		align-items: center;
		gap: 2px;
		padding: 3px 4px 3px 10px;
		color: var(--text);
		font-size: 13px;
	}
	li + li {
		border-top: 1px solid var(--border-soft);
	}
	li.movable {
		cursor: grab;
	}
	li.dragging {
		position: relative;
		z-index: 1;
		border-radius: 8px;
		background: var(--surface-2);
		box-shadow: 0 8px 24px rgb(0 0 0 / 0.35);
	}
	.n {
		width: 18px;
		flex: none;
		color: var(--t3);
		font: 12px var(--mono);
	}
	.nm {
		flex: 1;
		min-width: 0;
	}
	li button {
		display: grid;
		flex: none;
		place-items: center;
		width: 28px;
		height: 28px;
		padding: 0;
		border: 0;
		border-radius: 5px;
		color: var(--t2);
		background: none;
		cursor: pointer;
	}
	/* A tap would leave :hover stuck on a touch screen. */
	@media (hover: hover) {
		li button:hover:not(:disabled) {
			color: var(--text);
			background: var(--surface-2);
		}
	}
	li button:disabled {
		opacity: 0.35;
		cursor: default;
	}
	@media (pointer: coarse) {
		li button {
			width: 40px;
			height: 40px;
		}
	}
</style>
