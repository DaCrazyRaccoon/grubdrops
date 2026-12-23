<script lang="ts">
	import type { Settings, SettingsPatch } from '$lib/api/types';
	import { typed, type Autosave } from '$lib/autosave';
	import { t } from '$lib/i18n/index.svelte';
	import { isHTTPURL, isNtfyToken, isNtfyURL } from '$lib/settings';
	import Icon from '$lib/components/Icon.svelte';
	import NewPill from '$lib/components/NewPill.svelte';

	// A service reached by one URL: the JSON webhook, or an ntfy topic with an
	// optional access token.
	let {
		id,
		s,
		save,
		auto,
		failed
	}: {
		id: 'webhook' | 'ntfy';
		s: Settings;
		save: (key: string, p: SettingsPatch) => Promise<boolean>;
		auto: Autosave;
		failed: boolean;
	} = $props();

	const SERVICES = {
		webhook: { icon: 'link', ph: 'https://homeassistant.local:8123/api/webhook/…', valid: isHTTPURL },
		ntfy: { icon: 'bell', ph: 'https://ntfy.sh/my-topic', valid: isNtfyURL }
	} as const;
	/** Save keys. The Discord field already uses "webhook". */
	const KEYS = { webhook: 'webhook_json', ntfy: 'ntfy' } as const;
	const svc = $derived(SERVICES[id]);
	const name = $derived(id === 'ntfy' ? t('settings.ntfy') : t('settings.json_webhook'));
	const help = $derived(id === 'ntfy' ? t('settings.ntfy_help') : t('settings.json_webhook_help'));
	const invalid = $derived(id === 'ntfy' ? t('settings.ntfy_invalid') : t('settings.url_invalid'));
	const configured = $derived(s[id].configured);

	let editing = $state(false);
	let url = $state('');
	let token = $state('');
	let urlBad = $state(false);
	let tokenBad = $state(false);
	let busy = false;
	let input: HTMLInputElement | undefined = $state();

	// A connected topic can take a new token without the URL typed again.
	const canSave = $derived(url.trim() !== '' || (configured && token.trim() !== ''));
	const urlOK = (): boolean => url.trim() === '' || svc.valid(url.trim());
	const tokenOK = (): boolean => token.trim() === '' || isNtfyToken(token.trim());
	const valid = (): boolean => canSave && urlOK() && tokenOK();

	async function commit(): Promise<boolean> {
		if (busy || !canSave) return false;
		urlBad = !urlOK();
		tokenBad = !tokenOK();
		if (urlBad || tokenBad) return false;
		const patch: SettingsPatch = {};
		if (url.trim() !== '') patch[id === 'ntfy' ? 'ntfy_url' : 'webhook_url'] = url.trim();
		if (token.trim() !== '') patch.ntfy_token = token.trim();
		busy = true;
		const ok = await save(KEYS[id], patch);
		busy = false;
		if (ok) close();
		return ok;
	}
	const commitNow = (): Promise<boolean> => auto.now(KEYS[id], commit, valid);

	// Only typing or pasting starts the autosave, as on the other services.
	function edit(e: Event): void {
		urlBad = false;
		tokenBad = false;
		if (url.trim() === '' && token.trim() === '') auto.drop(KEYS[id]);
		else if (typed(e as InputEvent)) auto.edit(KEYS[id], commit, valid);
	}

	function close(): void {
		url = '';
		token = '';
		urlBad = false;
		tokenBad = false;
		editing = false;
	}
	function cancel(): void {
		auto.drop(KEYS[id]);
		close();
	}
	function open(): void {
		editing = true;
		queueMicrotask(() => input?.focus());
	}
	function key(e: KeyboardEvent): void {
		if (e.key === 'Enter' && e.isTrusted) void commitNow();
		else if (e.key === 'Escape') cancel();
	}

	async function disconnect(): Promise<void> {
		auto.drop(KEYS[id]);
		if (await save(KEYS[id], id === 'ntfy' ? { ntfy_url: '', ntfy_token: '' } : { webhook_url: '' })) close();
	}
</script>

<div class="card-body">
	<div class="title">
		<span class="brand {id}" aria-hidden="true"><Icon name={svc.icon} size={13} /></span>
		<b>{name}<NewPill since="2.6" /></b>
		{#if configured}
			<span class="chip ok">{t('settings.connected')}</span>
		{:else}
			<span class="chip off">{t('settings.not_connected')}</span>
		{/if}
		{#if !editing && !configured}
			<button type="button" class="btn tint push" aria-label="{t('settings.connect')} {name}" onclick={open}>{t('settings.connect')}</button>
		{/if}
	</div>
	{#if editing}
		<div class:two={id === 'ntfy'}>
			<div class="field">
				<label for="{id}-url">{id === 'ntfy' ? t('settings.ntfy_url') : t('settings.webhook_url')}</label>
				<input
					class="inp masked"
					id="{id}-url"
					name="{id}-url"
					type="text"
					inputmode="url"
					autocomplete="off"
					spellcheck="false"
					data-1p-ignore
					data-lpignore="true"
					data-bwignore
					placeholder={configured ? s[id].url_hint : svc.ph}
					aria-invalid={urlBad ? true : undefined}
					bind:value={url}
					bind:this={input}
					oninput={edit}
					onkeydown={key}
				/>
			</div>
			{#if id === 'ntfy'}
				<div class="field">
					<label for="ntfy-token">{t('settings.ntfy_token')}</label>
					<input
						class="inp masked"
						id="ntfy-token"
						name="ntfy-token"
						type="text"
						autocomplete="off"
						spellcheck="false"
						data-1p-ignore
						data-lpignore="true"
						data-bwignore
						placeholder={s.ntfy.token_set ? t('settings.token_keep') : 'tk_…'}
						aria-invalid={tokenBad ? true : undefined}
						bind:value={token}
						oninput={edit}
						onkeydown={key}
					/>
				</div>
			{/if}
		</div>
		<p class="help">{help}</p>
		<div class="inline wrap">
			<button type="button" class="btn" disabled={!canSave} onclick={commitNow}>{t('accounts.save')}</button>
			<button type="button" class="btn ghost" onclick={cancel}>{t('accounts.cancel')}</button>
		</div>
	{:else if configured}
		<div class="inline wrap">
			<input
				class="inp grow"
				type="text"
				aria-label={id === 'ntfy' ? t('settings.ntfy_url') : t('settings.webhook_url')}
				value={s[id].url_hint}
				readonly
			/>
			<button type="button" class="btn" onclick={open}>{t('settings.change')}</button>
			<button type="button" class="btn ghost" onclick={disconnect}>{t('settings.disconnect')}</button>
		</div>
	{/if}
	{#if urlBad}<span class="feedback bad" role="alert">{invalid}</span>{/if}
	{#if tokenBad}<span class="feedback bad" role="alert">{t('settings.ntfy_token_invalid')}</span>{/if}
	{#if failed}<span class="feedback bad">{t('settings.save_failed')}</span>{/if}
</div>

<style>
	.title {
		display: flex;
		align-items: center;
		gap: 10px;
		flex-wrap: wrap;
	}
	.title b {
		font-size: 13.5px;
		font-weight: 500;
	}
	.brand {
		width: 24px;
		height: 24px;
		border-radius: 7px;
		display: grid;
		place-items: center;
		flex: none;
		color: #fff;
	}
	.webhook {
		background: #64748b;
	}
	.ntfy {
		background: #338574;
	}
	.push {
		margin-left: auto;
	}
	/* Beats the page's .btn rule. */
	.inline .btn.ghost {
		background: none;
		border-color: transparent;
		color: var(--t2);
	}
	.inline .btn.ghost:hover {
		color: var(--text);
	}
	/* Masked by CSS, not a password input, so password managers leave it alone. */
	.masked {
		-webkit-text-security: disc;
	}
	.inp[readonly] {
		color: var(--t2);
		background: var(--surface);
	}
	.grow {
		flex: 1;
		min-width: 0;
	}
	.bad {
		color: var(--red);
	}
	.help {
		margin: 0;
		color: var(--t2);
		font-size: 12.5px;
	}
</style>
