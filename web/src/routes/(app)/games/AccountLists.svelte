<script lang="ts">
	import AccountLink from '$lib/components/AccountLink.svelte';
	import { api } from '$lib/app';
	import type { Account, GameList } from '$lib/api/types';
	import { onList } from '$lib/account-games';
	import NewPill from '$lib/components/NewPill.svelte';
	import PlatformMark from '$lib/components/PlatformMark.svelte';
	import { t, tn } from '$lib/i18n/index.svelte';
	import { getLive } from '$lib/live-context';
	import AccountGames from './AccountGames.svelte';
	import ListEditor from './ListEditor.svelte';
	import ListSelect from './ListSelect.svelte';

	/**
	 * Rail beside the Shared list: the named lists with their editor, and each
	 * account's list with its skips. The row being edited shows the unsaved count.
	 */
	const live = getLive();
	const sharedGames = $derived(live.games?.games.length ?? 0);

	type Open = { kind: 'list'; list: GameList | null } | { kind: 'skips'; account: Account };
	let open = $state<Open | null>(null);
	let draft = $state<number | null>(null);
	let dlg = $state<HTMLDialogElement | null>(null);
	let busy = $state<string | null>(null);
	let failed = $state<string | null>(null);

	async function refresh(): Promise<void> {
		try {
			[live.lists, live.accounts] = await Promise.all([api.lists(), api.accounts()]);
		} catch {
			/* the lists and accounts events refetch */
		}
	}

	function show(o: Open): void {
		failed = null;
		draft = null;
		open = o;
		dlg?.showModal();
	}

	async function setList(a: Account, listId: string | null): Promise<boolean> {
		busy = a.id;
		failed = null;
		try {
			await api.setAccountGames(a.id, listId, []);
		} catch {
			failed = a.id;
			return false;
		} finally {
			busy = null;
		}
		await refresh();
		return true;
	}

	async function saved(): Promise<void> {
		dlg?.close();
		await refresh();
	}

	// The row whose editor holds unsaved changes: l:<list id> (l: alone for a new list) or a:<account id>.
	const drafting = $derived(draft === null || !open ? null : open.kind === 'list' ? `l:${open.list?.id ?? ''}` : `a:${open.account.id}`);
</script>

{#snippet draftTag(n: number)}
	<small class="own">{tn('games.count_games', n)} <span class="pill">{t('games.unsaved')}</span></small>
{/snippet}

{#snippet listIcon()}
	<span class="mk" aria-hidden="true"><svg viewBox="0 0 24 24"><path d="M4 6h16M4 12h16M4 18h10" /></svg></span>
{/snippet}

<aside class="rail" aria-labelledby="lists-h">
	<h2 id="lists-h" class="rh">{t('games.lists')}<NewPill since="2.5" /></h2>
	<ul>
		<li class="ri">
			{@render listIcon()}
			<span class="who">
				<b>{t('games.shared')}</b>
				<small>{tn('games.count_games', sharedGames)} · {tn('games.count_accounts', onList(live.accounts, null))}</small>
			</span>
		</li>
		{#each live.lists as l (l.id)}
			<li class="ri">
				{@render listIcon()}
				<span class="who">
					<b>{l.name}</b>
					{#if drafting === `l:${l.id}`}
						{@render draftTag(draft ?? 0)}
					{:else}
						<small>{tn('games.count_games', l.games.length)} · {tn('games.count_accounts', onList(live.accounts, l.id))}</small>
					{/if}
				</span>
				<button type="button" class="lnk sm" aria-label={t('games.edit_title', { name: l.name })} onclick={() => show({ kind: 'list', list: l })}
					>{t('games.edit')}</button
				>
			</li>
		{/each}
		{#if drafting === 'l:'}
			<li class="ri">
				{@render listIcon()}
				<span class="who">
					<b>{t('games.new_list')}</b>
					{@render draftTag(draft ?? 0)}
				</span>
			</li>
		{/if}
	</ul>
	<button type="button" class="btn ghost new" onclick={() => show({ kind: 'list', list: null })}>+ {t('games.new_list')}</button>

	<h3 class="rh">{t('games.accounts_h')}</h3>
	<ul>
		{#each live.accounts as a (a.id)}
			<li class="ri top">
				<PlatformMark platform={a.platform} />
				<span class="who">
					<AccountLink id={a.id} name={a.name}><b>{a.name}</b></AccountLink>
					<span class="cnt">
						{#if drafting === `a:${a.id}`}
							{@render draftTag(draft ?? 0)}
						{:else}
							<small class:own={a.skip_count > 0 || a.extra_count > 0}
								>{tn('games.count_games', a.game_count)}{#if a.skip_count > 0}{' '}<span class="nw">· {t('games.skips', { n: a.skip_count })}</span>{/if}{#if a.extra_count > 0}{' '}<span class="nw">· {t('games.extras', { n: a.extra_count })}</span>{/if}</small
							>
						{/if}
						<button type="button" class="lnk sm" aria-label={t('accounts.games_title', { name: a.name })} onclick={() => show({ kind: 'skips', account: a })}
							>{t('games.edit')}</button
						>
					</span>
					<span class="ctl">
						<ListSelect value={a.list_id} label={t('games.list_for', { name: a.name })} disabled={busy === a.id} onpick={(id) => setList(a, id)} />
					</span>
					{#if failed === a.id}<small class="bad" role="alert">{t('accounts.games_failed')}</small>{/if}
				</span>
			</li>
		{/each}
	</ul>
</aside>

<dialog
	class="dlg"
	bind:this={dlg}
	aria-labelledby="ag-h"
	onclose={() => {
		open = null;
		draft = null;
	}}
	onclick={(e) => e.target === dlg && dlg?.close()}
>
	{#if open}
		<div class="dlg-head">
			<h2 id="ag-h">
				{#if open.kind === 'skips'}
					{t('accounts.games_title', { name: open.account.name })}
				{:else if open.list}
					{t('games.edit_title', { name: open.list.name })}
				{:else}
					{t('games.new_list')}
				{/if}
			</h2>
			<button type="button" class="ico" aria-label={t('accounts.cancel')} onclick={() => dlg?.close()}>
				<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M18 6 6 18M6 6l12 12" /></svg>
			</button>
		</div>
		{#if open.kind === 'skips'}
			<AccountGames account={open.account} bind:draft onsaved={saved} oncancel={() => dlg?.close()} />
		{:else}
			<ListEditor list={open.list} bind:draft onsaved={saved} oncancel={() => dlg?.close()} />
		{/if}
	{/if}
</dialog>

<style>
	.rail {
		border: 1px solid var(--border-soft);
		border-radius: 10px;
		background: var(--surface);
		padding: 8px;
	}
	.rh {
		margin: 8px 8px 4px;
		font-size: 11px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.06em;
		color: var(--t3);
	}
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	.ri {
		display: flex;
		align-items: center;
		gap: 10px;
		padding: 8px;
	}
	.ri.top {
		align-items: flex-start;
	}
	.mk {
		width: 14px;
		height: 14px;
		display: grid;
		place-items: center;
		color: var(--accent);
		flex: none;
	}
	.mk svg,
	.ico svg {
		width: 14px;
		height: 14px;
		fill: none;
		stroke: currentColor;
		stroke-width: 2;
		stroke-linecap: round;
	}
	.who {
		flex: 1;
		min-width: 0;
		display: grid;
		justify-items: start;
		font-size: 13px;
	}
	.who b {
		max-width: 100%;
		font-weight: 600;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.who small {
		color: var(--t3);
		font-size: 12px;
	}
	.who small.own {
		color: var(--accent);
	}
	.nw {
		white-space: nowrap;
	}
	.cnt {
		justify-self: stretch;
		display: flex;
		align-items: baseline;
		gap: 10px;
	}
	.cnt .lnk {
		margin-left: auto;
	}
	.who small.bad {
		color: var(--red);
	}
	.pill {
		margin-left: 4px;
		padding: 0 6px;
		border-radius: 999px;
		background: var(--amber-soft);
		color: var(--amber);
		font-size: 11px;
	}
	.lnk {
		padding: 0;
		border: 0;
		background: none;
		color: var(--t2);
		font: inherit;
		font-size: 12px;
		text-decoration: underline;
		cursor: pointer;
		white-space: nowrap;
		flex: none;
	}
	.ctl {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 6px 10px;
		margin-top: 6px;
	}
	.lnk:hover {
		color: var(--text);
	}
	.lnk:focus-visible,
	.btn:focus-visible,
	.ico:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}
	.btn {
		display: inline-flex;
		align-items: center;
		font: inherit;
		font-size: 13px;
		font-weight: 500;
		padding: 5px 12px;
		border-radius: 7px;
		border: 1px dashed var(--border);
		background: none;
		color: var(--t2);
		white-space: nowrap;
		cursor: pointer;
	}
	.btn:hover {
		border-color: var(--t2);
		color: var(--text);
	}
	.new {
		margin: 2px 8px 6px;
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
	.ico {
		width: 30px;
		height: 30px;
		display: grid;
		place-items: center;
		border: 0;
		border-radius: 6px;
		background: none;
		color: var(--t2);
		cursor: pointer;
		flex: none;
	}
	.ico:hover {
		background: var(--surface-3);
		color: var(--text);
	}
</style>
