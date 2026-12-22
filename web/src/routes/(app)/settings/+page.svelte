<script lang="ts">
	import { onDestroy, onMount, tick } from 'svelte';
	import { beforeNavigate, replaceState } from '$app/navigation';
	import { advanced, syncAdvanced } from '$lib/advanced.svelte';
	import { api } from '$lib/app';
	import type { Platform, Settings, SettingsPatch } from '$lib/api/types';
	import { Autosave, type Phase } from '$lib/autosave';
	import CountdownToast from '$lib/components/CountdownToast.svelte';
	import Icon from '$lib/components/Icon.svelte';
	import PageHead from '$lib/components/PageHead.svelte';
	import { t } from '$lib/i18n/index.svelte';
	import { getLive } from '$lib/live-context';
	import { applyPrefs } from '$lib/prefs.svelte';
	import { SECTIONS, sectionFromHash, type Section } from '$lib/settings';
	import { SECTION_LOOK, navDots, needLoginCount } from '$lib/settings-look';
	import Accounts from './Accounts.svelte';
	import Engine from './Engine.svelte';
	import Experimental from './Experimental.svelte';
	import General from './General.svelte';
	import Health from './Health.svelte';
	import Notifications from './Notifications.svelte';
	import Password from './Password.svelte';
	import Updates from './Updates.svelte';

	const live = getLive();
	/** Failing canary platforms, reported up by the Health section. */
	let canaryFailing = $state<Platform[]>([]);
	const dots = $derived(navDots({ needLogin: needLoginCount(live.accounts, live.runners), canaryFailing }));
	/** Dots are colour only, so screen readers get the state as text. */
	const DOT_TEXT = { warn: 'settings.dot_warn', bad: 'settings.dot_bad' } as const;

	let s = $state<Settings | null>(null);
	let errs = $state<Record<string, boolean>>({});
	let active = $state<Section>(sectionFromHash(typeof location === 'undefined' ? '' : location.hash));

	/** Applies the change at once, saves only that field, then takes the server body. */
	async function save(key: string, patch: SettingsPatch): Promise<boolean> {
		if (!s) return false;
		const prev = s;
		errs[key] = false;
		const { discord_webhook: hook, telegram_bot_token: tok, telegram_chat_id: chat, webhook_url: wh, ntfy_url: nu, ntfy_token: nt, notify, sleep, ...plain } = patch;
		// Only the server can turn these into the masked hints shown.
		if ([hook, tok, chat, wh, nu, nt].every((v) => v === undefined)) {
			s = { ...s, ...plain, notify: { ...s.notify, ...notify }, sleep: { ...s.sleep, ...sleep } } as Settings;
			applyPrefs(s);
		}
		try {
			const body = await api.saveSettings(patch, leaving);
			s = body;
			applyPrefs(body);
			return true;
		} catch {
			s = prev;
			applyPrefs(prev);
			errs[key] = true;
			return false;
		}
	}

	// Typed fields save 10s after the last edit; the toast counts down.
	let autoPhase = $state<Phase>('idle');
	let autoNow = $state(Date.now());
	const auto = new Autosave(() => {
		autoPhase = auto.phase;
		autoNow = Date.now();
	});
	const autoText = $derived(
		autoPhase === 'wait'
			? t('settings.autosave_in', { n: auto.secondsLeft(autoNow) })
			: autoPhase === 'saving'
				? t('accounts.saving_now')
				: autoPhase === 'saved'
					? t('accounts.saved')
					: null
	);
	$effect(() => {
		if (autoPhase !== 'wait') return;
		const id = setInterval(() => (autoNow = Date.now()), 250);
		return () => clearInterval(id);
	});

	/** True while the page unloads, so saves go out with keepalive. */
	let leaving = false;
	function flushNow(unload: boolean): void {
		leaving = unload;
		void auto.flush(unload);
		leaving = false;
	}

	// Leaving with pending edits saves them at once. Edits that can't save ask first.
	beforeNavigate((nav) => {
		if (!auto.has()) return;
		if (auto.invalid().length > 0) {
			if (nav.willUnload) nav.cancel();
			else if (!confirm(t('settings.autosave_leave'))) {
				nav.cancel();
				return;
			}
		}
		flushNow(nav.willUnload);
	});
	onDestroy(() => auto.dispose());

	/** A section link click or a hash on load wins over scroll tracking while the jump settles. */
	let holdUntil = 0;

	onMount(() => {
		api
			.settings()
			.then(async (b) => {
				s = b;
				await tick();
				if (location.hash) holdUntil = Date.now() + 800;
				if (location.hash) document.getElementById(location.hash.slice(1))?.scrollIntoView();
			})
			.catch(() => {});
	});

	const loaded = $derived(s !== null);

	/** The column that holds every section, so the Advanced pref reaches each one. */
	let body = $state<HTMLElement>();
	$effect(() => {
		if (body) return syncAdvanced(body, advanced.expand);
	});

	/** The last section whose top has passed the line under the top bar, or the last one at the page bottom. */
	function track(): void {
		if (Date.now() < holdUntil) return;
		if (window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 2) {
			active = SECTIONS[SECTIONS.length - 1];
			return;
		}
		// Just under where a nav jump lands a section (its scroll-margin-top), plus some slack.
		const top = parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--top-h')) || 52;
		const line = top + (window.matchMedia('(max-width: 720px)').matches ? 88 : 40) + 40;
		let cur: Section = 'general';
		for (const id of SECTIONS) {
			const el = document.getElementById(id);
			if (el && el.getBoundingClientRect().top <= line) cur = id;
		}
		active = cur;
	}

	function jump(e: MouseEvent, id: Section): void {
		e.preventDefault();
		active = id;
		// Hold the picked link through the smooth scroll; scrollend releases it early.
		holdUntil = Date.now() + 2000;
		replaceState(`#${id}`, {});
		document.getElementById(id)?.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
	}

	/** Phone: keep the active pill in view as the page scrolls. */
	$effect(() => {
		const el = document.getElementById(`sn-${active}`);
		const row = el?.parentElement;
		if (!el || !row || row.scrollWidth <= row.clientWidth) return;
		row.scrollTo({ left: el.offsetLeft - row.clientWidth / 2 + el.offsetWidth / 2, behavior: 'smooth' });
	});

	/** A jump's scroll has landed: drop the hold and read the page again. */
	function settle(): void {
		if (holdUntil === 0) return;
		holdUntil = 0;
		track();
	}

	function onHash(): void {
		active = sectionFromHash(location.hash);
		holdUntil = Date.now() + 800;
	}

	$effect(() => {
		if (!loaded) return;
		const io = new IntersectionObserver(track, { rootMargin: '-120px 0px 0px 0px' });
		for (const id of SECTIONS) {
			const el = document.getElementById(id);
			if (el) io.observe(el);
		}
		return () => io.disconnect();
	});
</script>

<svelte:window onhashchange={onHash} onscroll={track} onscrollend={settle} onpagehide={() => auto.has() && flushNow(true)} />

<PageHead title={t('nav.settings')} stamp={t('settings.stamp')}>
	<div class="settings layout">
		<nav class="subnav" aria-label={t('settings.nav_label')}>
			{#each SECTIONS as id (id)}
				{@const look = SECTION_LOOK[id]}
				<a
					id="sn-{id}"
					href="#{id}"
					class="hue-{look.hue}"
					class:on={active === id}
					aria-current={active === id ? 'true' : undefined}
					onclick={(e) => jump(e, id)}
				>
					<span class="tile sm" aria-hidden="true"><Icon name={look.icon} size={13} /></span>
					<span class="nm">{t(look.label)}</span>
					{#if dots[id]}{@const d = dots[id]}<span class="dot {d}" aria-hidden="true"></span><span class="vh">, {t(DOT_TEXT[d])}</span>{/if}
				</a>
			{/each}
		</nav>
		<div bind:this={body}>
			{#if s}<General {s} {save} {errs} />{:else}<section class="set" id="general"></section>{/if}
			<Accounts />
			{#if s}<Engine {s} {save} {errs} {auto} />{:else}<section class="set" id="engine"></section>{/if}
			{#if s}<Experimental {s} {save} {errs} />{:else}<section class="set" id="experimental"></section>{/if}
			{#if s}<Notifications {s} {save} {errs} {auto} />{:else}<section class="set" id="notifications"></section>{/if}
			{#if s}<Health {s} {save} {errs} bind:failing={canaryFailing} />{:else}<Health bind:failing={canaryFailing} />{/if}
			{#if s}<Updates {s} {save} {errs} />{:else}<section class="set" id="updates"></section>{/if}
			{#if s}<Password {s} {save} {errs} />{:else}<Password />{/if}
		</div>
		{#if autoText}<CountdownToast text={autoText} />{/if}
	</div>
</PageHead>

<style>
	.layout {
		display: grid;
		grid-template-columns: 196px minmax(0, 820px);
		gap: 40px;
		align-items: start;
	}
	.subnav {
		position: sticky;
		top: 76px;
		display: grid;
		gap: 2px;
	}
	.subnav a {
		display: flex;
		align-items: center;
		gap: 10px;
		padding: 5px 8px;
		border-radius: 8px;
		color: var(--t2);
		font-size: 13.5px;
		font-weight: 500;
		transition:
			background 0.15s,
			color 0.15s;
	}
	.subnav a:hover {
		color: var(--text);
		background: var(--surface);
	}
	.subnav a.on {
		color: var(--text);
		font-weight: 600;
		background: color-mix(in srgb, var(--hue) 16%, transparent);
	}
	.subnav a:focus-visible {
		outline: 2px solid var(--hue);
		outline-offset: 2px;
	}
	.nm {
		flex: 1;
	}
	.dot {
		width: 7px;
		height: 7px;
		border-radius: 50%;
		flex: none;
	}
	.dot.warn {
		background: var(--amber);
	}
	.dot.bad {
		background: var(--red);
	}
	/* Every section, its nav link and its controls read --hue (text) and --fill (solid controls); accent until a hue class sets them. */
	.settings {
		--hue: var(--accent);
		--fill: var(--hue);
		/* Phone: the save toast sits under the top bar and the sticky pill row (57px). */
		--toast-top-phone: calc(var(--top-h) + 65px);
	}

	@media (max-width: 720px) {
		.layout {
			grid-template-columns: minmax(0, 1fr);
			gap: 16px;
		}
		/* Phone: the index is a sticky row of pills under the top bar. */
		.subnav {
			top: var(--top-h);
			z-index: 9;
			display: flex;
			gap: 6px;
			overflow-x: auto;
			scrollbar-width: none;
			margin: 0 -16px;
			padding: 10px 16px;
			background: color-mix(in srgb, var(--bg) 94%, transparent);
			backdrop-filter: blur(6px);
			border-bottom: 1px solid var(--border-soft);
		}
		.subnav::-webkit-scrollbar {
			display: none;
		}
		.subnav a {
			flex: none;
			gap: 7px;
			min-height: 36px;
			padding: 6px 12px 6px 7px;
			border: 1px solid var(--border-soft);
			border-radius: 999px;
		}
		.subnav a.on {
			/* Same weight as idle pills so the row does not shift as you scroll. */
			font-weight: 500;
			border-color: color-mix(in srgb, var(--fill) 60%, transparent);
		}
		.subnav a:focus-visible {
			outline-offset: -2px;
		}
		.subnav .tile {
			width: 22px;
			height: 22px;
			border-radius: 50%;
		}
	}
</style>
