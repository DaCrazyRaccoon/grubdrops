<script lang="ts">
	import type { Account } from '$lib/api/types';
	import NewPill from '$lib/components/NewPill.svelte';
	import { blockName } from '$lib/force-watch';
	import { t } from '$lib/i18n/index.svelte';
	import type { AccountActions } from './account-actions.svelte';

	/** Extra settings: channels this account never watches for drops. */
	let { act, a }: { act: AccountActions; a: Account } = $props();

	const PLATFORM = { twitch: 'Twitch', kick: 'Kick' } as const;
	const blocked = $derived(act.blocked[a.id] ?? []);
	const note = $derived(act.note(a.id, 'blk'));
	let raw = $state('');
	let bad = $state(false);
	let saving = $state(false);

	$effect(() => {
		void act.loadBlocked(a);
	});

	async function add(e: SubmitEvent): Promise<void> {
		e.preventDefault();
		const name = blockName(raw, a.platform);
		if (!name) {
			bad = true;
			return;
		}
		saving = true;
		if (await act.blockChannel(a, name, 'blk')) raw = '';
		saving = false;
	}
</script>

<section class="sec" aria-labelledby="ex-{a.id}">
	<h4 class="sh" id="ex-{a.id}">{t('accounts.extra_h')}<NewPill since="2.5" /></h4>
	<div class="lbl">
		<b id="bl-{a.id}">{t('accounts.blocked_h')}</b>
		<small>{t('accounts.blocked_sub')}</small>
	</div>
	{#if blocked.length > 0}
		<ul class="blk" aria-labelledby="bl-{a.id}">
			{#each blocked as c (c)}
				<li class="tag">{c}<button type="button" class="x" aria-label={t('accounts.unblock', { channel: c })} onclick={() => act.unblockChannel(a, c)}>×</button></li>
			{/each}
		</ul>
	{/if}
	<form class="add" onsubmit={add}>
		<input
			class="inp"
			aria-label={t('accounts.block_add', { platform: PLATFORM[a.platform] })}
			placeholder={t('accounts.block_ph')}
			bind:value={raw}
			oninput={() => (bad = false)}
		/>
		<button type="submit" class="btn" disabled={!raw.trim() || saving}>{t('accounts.block_yes')}</button>
	</form>
	{#if bad}
		<p class="note bad" role="alert">{t('accounts.block_bad', { platform: PLATFORM[a.platform] })}</p>
	{:else if note}
		<p class="note {note.tone}" role={note.tone === 'bad' ? 'alert' : 'status'}>{note.text}</p>
	{/if}
</section>

<style>
	.blk {
		display: flex;
		flex-wrap: wrap;
		gap: 6px;
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.tag {
		padding: 2px 8px;
		border: 1px solid var(--border);
		border-radius: 999px;
		color: var(--text);
		font-size: 12.5px;
	}
	.x {
		margin-left: 4px;
		padding: 0 2px;
		border: 0;
		background: none;
		color: inherit;
		cursor: pointer;
	}
	.add {
		display: flex;
		gap: 8px;
	}
</style>
