<script lang="ts">
	import type { Snippet } from 'svelte';
	import { t } from '$lib/i18n/index.svelte';
	import { getAccountPanel, getLive } from '$lib/live-context';

	/** An account's name that opens its drawer. A removed account stays plain text. */
	let { id, name, children }: { id: string; name: string; children: Snippet } = $props();

	const panel = getAccountPanel();
	const live = getLive();
	const known = $derived(!!panel && !!live?.accounts.some((a) => a.id === id));
</script>

{#if known}
	<button
		type="button"
		class="al"
		data-acct={id}
		title={t('accounts.open', { name })}
		onclick={(e) => {
			e.stopPropagation();
			panel?.open(id);
		}}>{@render children()}</button
	>
{:else}
	{@render children()}
{/if}

<style>
	.al {
		display: inline-flex;
		align-items: center;
		gap: inherit;
		min-width: 0;
		max-width: 100%;
		padding: 0;
		border: 0;
		background: none;
		color: inherit;
		font: inherit;
		text-align: inherit;
		cursor: pointer;
	}
	.al:hover {
		text-decoration: underline;
		text-underline-offset: 3px;
	}
	.al:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
		border-radius: 3px;
	}
</style>
