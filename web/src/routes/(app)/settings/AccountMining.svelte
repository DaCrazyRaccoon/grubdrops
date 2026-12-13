<script lang="ts">
	import type { Account, Runner } from '$lib/api/types';
	import { fieldKey, mineBlock, nextDrop } from '$lib/account-panel';
	import { t, tn } from '$lib/i18n/index.svelte';
	import NewPill from '$lib/components/NewPill.svelte';
	import AccountGames from '../games/AccountGames.svelte';
	import ListSelect from '../games/ListSelect.svelte';
	import type { AccountActions } from './account-actions.svelte';
	import SaveMark from './SaveMark.svelte';

	/** Mining: on or paused, game list and skips, skip sleep window, Mine now. */
	let { act, a, r }: { act: AccountActions; a: Account; r: Runner | undefined } = $props();

	const next = $derived(nextDrop(r));
	const why = $derived(mineBlock(a, r));
	const mine = $derived(act.note(a.id, 'mine'));
	const errs = $derived(
		(['enabled', 'list', 'skip'] as const).flatMap((f) => {
			const n = act.note(a.id, f);
			return n ? [{ f, text: n.text }] : [];
		})
	);

	const chan = $derived(act.note(a.id, 'chan'));
	const watching = $derived(r?.state === 'watching' && r.channel ? r.channel : null);
	const blocked = $derived(act.blocked[a.id] ?? []);
	let asking = $state(false);
	$effect(() => {
		void act.loadBlocked(a);
	});
	$effect(() => {
		if (!watching) asking = false;
	});

	let dlg = $state<HTMLDialogElement | null>(null);
	let editing = $state(false);

	function edit(): void {
		editing = true;
		dlg?.showModal();
	}
</script>

<section class="sec" aria-labelledby="mn-{a.id}">
	<h4 class="sh" id="mn-{a.id}">{t('accounts.mining_h')}</h4>
	<div class="opt">
		<div class="lbl">
			<b id="en-{a.id}">{t('accounts.mining')}<SaveMark mark={act.marks[fieldKey(a.id, 'enabled')]} /></b>
			<small>{t(a.enabled ? 'accounts.mining_on' : 'accounts.mining_off')}</small>
		</div>
		<button
			type="button"
			class="sw"
			role="switch"
			aria-checked={a.enabled}
			aria-labelledby="en-{a.id}"
			disabled={act.marks[fieldKey(a.id, 'enabled')] === 'wait'}
			onclick={() => act.setEnabled(a, !a.enabled)}
		></button>
	</div>
	<div class="opt">
		<div class="lbl">
			<b id="gl-{a.id}">{t('accounts.game_list')}<NewPill since="2.5" /><SaveMark mark={act.marks[fieldKey(a.id, 'list')]} /></b>
			<small
				>{tn('games.count_games', a.game_count)}{#if a.skip_count > 0}{' '}· {t('games.skips', { n: a.skip_count })}{/if}{#if a.extra_count > 0}{' '}· {t('games.extras', { n: a.extra_count })}{/if} ·
				<button type="button" class="lnk" onclick={edit}>{t('games.customize')}</button></small
			>
		</div>
		<ListSelect
			value={a.list_id}
			label={t('games.list_for', { name: a.name })}
			disabled={act.marks[fieldKey(a.id, 'list')] === 'wait'}
			onpick={(id) => act.setList(a, id)}
		/>
	</div>
	<div class="opt">
		<div class="lbl">
			<b id="sk-{a.id}">{t('accounts.skip_sleep')}<SaveMark mark={act.marks[fieldKey(a.id, 'skip')]} /></b>
			<small>{t('accounts.skip_sleep_sub')}</small>
		</div>
		<button
			type="button"
			class="sw"
			role="switch"
			aria-checked={a.skip_sleep}
			aria-labelledby="sk-{a.id}"
			disabled={act.marks[fieldKey(a.id, 'skip')] === 'wait'}
			onclick={() => act.setSkipSleep(a, !a.skip_sleep)}
		></button>
	</div>
	{#each errs as e (e.f)}<p class="note bad" role="alert">{e.text}</p>{/each}
	<div class="opt">
		<div class="lbl">
			<b>{t('accounts.up_next')}</b>
			{#if next}
				<small>{t('accounts.next_line', { game: next.game, drop: next.benefit_name, m: next.minutes, req: next.required_minutes })}</small>
				{#if why}<small class="dim">{t(why)}</small>{/if}
			{:else}
				<small>{t('accounts.next_none')}</small>
			{/if}
			{#if mine}<small class="note {mine.tone}" role={mine.tone === 'bad' ? 'alert' : 'status'}>{mine.text}</small>{/if}
		</div>
		{#if why}
			<span class="chip off">{t('settings.unavailable')}</span>
		{:else}
			<button type="button" class="btn" disabled={mine?.tone === 'wait'} onclick={() => act.mineNow(a)}>
				<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d="M7 5v14l11-7z" /></svg>{t('accounts.mine_now')}
			</button>
		{/if}
	</div>
	{#if watching}
		<div class="opt">
			<div class="lbl">
				<b>{t('accounts.channel')}<NewPill since="2.5" /></b>
				{#if asking}
					<small>{t('accounts.block_confirm', { channel: watching })}</small>
				{:else}
					<small>{watching}</small>
				{/if}
				{#if chan}<small class="note {chan.tone}" role={chan.tone === 'bad' ? 'alert' : 'status'}>{chan.text}</small>{/if}
			</div>
			<div class="acts">
				{#if asking}
					<button
						type="button"
						class="btn"
						onclick={() => {
							asking = false;
							void act.blockChannel(a, watching);
						}}>{t('accounts.block_yes')}</button
					>
					<button type="button" class="btn" onclick={() => (asking = false)}>{t('accounts.cancel')}</button>
				{:else}
					<button type="button" class="btn" disabled={chan?.tone === 'wait'} onclick={() => act.switchChannel(a)}>{t('accounts.switch_channel')}</button>
					<button type="button" class="btn" onclick={() => (asking = true)}>{t('accounts.block_channel')}</button>
				{/if}
			</div>
		</div>
	{/if}
	{#if blocked.length > 0}
		<div class="opt">
			<div class="lbl">
				<b>{t('accounts.blocked_h')}<NewPill since="2.5" /></b>
				<small class="blk">
					{#each blocked as c (c)}
						<span class="tag">{c}<button type="button" class="x" aria-label={t('accounts.unblock', { channel: c })} onclick={() => act.unblockChannel(a, c)}>×</button></span>
					{/each}
				</small>
			</div>
		</div>
	{/if}
</section>

<dialog class="dlg" bind:this={dlg} aria-labelledby="ag-{a.id}" onclose={() => (editing = false)} onclick={(e) => e.target === dlg && dlg?.close()}>
	{#if editing}
		<div class="dlg-head">
			<h2 id="ag-{a.id}">{t('accounts.games_title', { name: a.name })}</h2>
			<button type="button" class="ico" aria-label={t('accounts.cancel')} onclick={() => dlg?.close()}>
				<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d="M18 6 6 18M6 6l12 12" /></svg>
			</button>
		</div>
		<AccountGames
			account={a}
			onsaved={() => {
				dlg?.close();
				void act.listSaved(a);
			}}
			oncancel={() => dlg?.close()}
		/>
	{/if}
</dialog>

<style>
	.blk {
		display: flex;
		flex-wrap: wrap;
		gap: 6px;
	}
	.tag {
		padding: 2px 8px;
		border: 1px solid var(--border);
		border-radius: 999px;
		color: var(--text);
	}
	.x {
		margin-left: 4px;
		padding: 0 2px;
		border: 0;
		background: none;
		color: inherit;
		cursor: pointer;
	}
	.dim {
		color: var(--t3) !important;
	}
	.dlg {
		width: min(520px, calc(100vw - 32px));
		max-height: calc(100dvh - 32px);
		padding: 20px;
		border: 1px solid var(--border);
		border-radius: 12px;
		background: var(--bg);
		color: var(--text);
	}
	.dlg::backdrop {
		background: rgb(0 0 0 / 0.55);
	}
	.dlg-head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		margin-bottom: 10px;
	}
	.dlg-head h2 {
		margin: 0;
		font-size: 17px;
		font-weight: 600;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
</style>
