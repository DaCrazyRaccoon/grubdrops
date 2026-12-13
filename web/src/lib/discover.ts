import type { DiscoverCampaign, Game, GameList, Platform, RewardType } from '$lib/api/types';
import { normName } from '$lib/home';

/** Mirrors Go gameslug.Slug: "Tom's Game!!" -> "toms-game". */
export function gameSlug(name: string): string {
	let out = '';
	for (const ch of name.toLowerCase()) {
		if ((ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9')) out += ch;
		else if ((ch === ' ' || ch === '-' || ch === '_') && out !== '' && !out.endsWith('-')) out += '-';
	}
	return out.replace(/-+$/, '');
}

type ChosenName = Pick<Game, 'name' | 'slug'> & { twitch_name?: string };

/** Name keys a chosen game answers to: its normalized name, slug and Twitch name. */
function chosenKeys(chosen: ChosenName[]): Set<string> {
	const keys = new Set<string>();
	for (const g of chosen) {
		const tw = g.twitch_name ?? '';
		for (const k of [normName(g.name), normName(g.slug ?? ''), normName(tw), gameSlug(g.name), gameSlug(g.slug ?? ''), gameSlug(tw)]) {
			if (k) keys.add(k);
		}
	}
	return keys;
}

/** Whether a campaign game name is already chosen, by name, slug or Twitch name, as the planner matches. */
export function isAdded(chosen: ChosenName[], name: string): boolean {
	const keys = chosenKeys(chosen);
	return keys.has(normName(name)) || keys.has(gameSlug(name));
}

export interface DiscoverGroup {
	key: string;
	name: string;
	box_art_url: string;
	platforms: Platform[];
	campaigns: DiscoverCampaign[];
	/** On the Shared list or a named list. */
	added: boolean;
	/** On the Shared list. */
	onShared: boolean;
	/** Names of the named lists that hold the game. */
	lists: string[];
}

function endMs(c: DiscoverCampaign): number {
	const at = c.ends_at ? Date.parse(c.ends_at) : NaN;
	return Number.isFinite(at) ? at : Infinity;
}

function startMs(c: DiscoverCampaign): number {
	const at = c.starts_at ? Date.parse(c.starts_at) : NaN;
	return Number.isFinite(at) ? at : -Infinity;
}

/**
 * Campaigns grouped by game slug, games A to Z, campaigns soonest ending first.
 * Twitch box art wins: it is keyed by the Twitch game id. chosen is the Shared
 * list; lists are the named lists.
 */
export function groupByGame(
	campaigns: DiscoverCampaign[],
	chosen: ChosenName[],
	lists: Pick<GameList, 'name' | 'games'>[] = []
): DiscoverGroup[] {
	const keys = chosenKeys(chosen);
	const named = lists.map((l) => ({ name: l.name, keys: chosenKeys(l.games.map((g) => ({ name: g.name, slug: '' }))) }));
	const byKey = new Map<string, DiscoverGroup>();
	for (const c of campaigns) {
		const key = gameSlug(c.game) || normName(c.game);
		if (!key) continue;
		let g = byKey.get(key);
		if (!g) {
			const has = (k: Set<string>) => k.has(normName(c.game)) || k.has(key);
			const onShared = has(keys);
			const on = named.filter((l) => has(l.keys)).map((l) => l.name);
			g = {
				key,
				name: c.game,
				box_art_url: c.box_art_url,
				platforms: [],
				campaigns: [],
				added: onShared || on.length > 0,
				onShared,
				lists: on
			};
			byKey.set(key, g);
		}
		if (c.platform === 'twitch' && !g.platforms.includes('twitch')) {
			g.name = c.game;
			g.box_art_url = c.box_art_url;
		}
		if (!g.platforms.includes(c.platform)) g.platforms.push(c.platform);
		g.campaigns.push(c);
	}
	const out = [...byKey.values()];
	for (const g of out) {
		g.platforms.sort();
		g.campaigns.sort((a, b) => endMs(a) - endMs(b) || a.name.localeCompare(b.name));
	}
	return out.sort((a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: 'base' }));
}

export interface DiscoverFilter {
	q: string;
	platform: 'all' | Platform;
	hideAdded: boolean;
	/** Keeps campaigns with at least one reward of this type. */
	reward?: 'all' | RewardType;
	/** Group keys hidden from Discover; dropped unless showHidden. */
	hidden?: ReadonlySet<string>;
	showHidden?: boolean;
}

/**
 * Groups matching the filter. The query matches game, campaign or reward
 * names; the platform filter keeps only that platform's campaigns; the
 * reward filter keeps campaigns with a reward of that type.
 */
export function filterGroups(groups: DiscoverGroup[], f: DiscoverFilter): DiscoverGroup[] {
	const q = normName(f.q);
	const out: DiscoverGroup[] = [];
	for (const g of groups) {
		if (f.hideAdded && g.added) continue;
		if (!f.showHidden && f.hidden?.has(g.key)) continue;
		let camps = f.platform === 'all' ? g.campaigns : g.campaigns.filter((c) => c.platform === f.platform);
		const reward = f.reward ?? 'all';
		if (reward !== 'all') camps = camps.filter((c) => c.rewards.some((r) => r.type === reward));
		if (q && !normName(g.name).includes(q)) {
			camps = camps.filter(
				(c) => normName(c.name).includes(q) || c.rewards.some((r) => normName(r.name).includes(q))
			);
		}
		if (camps.length === 0) continue;
		out.push(camps === g.campaigns ? g : { ...g, campaigns: camps, platforms: [...new Set(camps.map((c) => c.platform))].sort() });
	}
	return out;
}

export type DiscoverSort = 'name' | 'newest' | 'ending';

const byName = (a: DiscoverGroup, b: DiscoverGroup) => a.name.localeCompare(b.name, undefined, { sensitivity: 'base' });

/**
 * Groups in the chosen order: A to Z, newest start first (campaigns too),
 * or soonest ending first. Ties fall back to A to Z. Never mutates groups.
 */
export function sortGroups(groups: DiscoverGroup[], sort: DiscoverSort): DiscoverGroup[] {
	if (sort === 'name') return [...groups].sort(byName);
	if (sort === 'ending') {
		const key = (g: DiscoverGroup) => Math.min(...g.campaigns.map(endMs));
		return [...groups].sort((a, b) => key(a) - key(b) || byName(a, b));
	}
	const newest = groups.map((g) => ({
		...g,
		campaigns: [...g.campaigns].sort((a, b) => startMs(b) - startMs(a) || a.name.localeCompare(b.name))
	}));
	const key = (g: DiscoverGroup) => startMs(g.campaigns[0]);
	return newest.sort((a, b) => key(b) - key(a) || byName(a, b));
}

/** Whether c has not started at now. No start date counts as started. */
export function isUpcoming(c: DiscoverCampaign, now: number): boolean {
	return startMs(c) > now;
}

/**
 * The live and upcoming lists re-split by start time at now, so an upcoming
 * campaign turns live on time without a refetch. Upcoming is soonest first.
 */
export function splitByStart(
	campaigns: DiscoverCampaign[],
	upcoming: DiscoverCampaign[],
	now: number
): { live: DiscoverCampaign[]; upcoming: DiscoverCampaign[] } {
	const live: DiscoverCampaign[] = [];
	const soon: DiscoverCampaign[] = [];
	for (const c of [...campaigns, ...upcoming]) (isUpcoming(c, now) ? soon : live).push(c);
	soon.sort((a, b) => startMs(a) - startMs(b) || a.game.localeCompare(b.game) || a.name.localeCompare(b.name));
	return { live, upcoming: soon };
}

/** Upcoming campaigns grouped by game, soonest start first for games and their campaigns. */
export function groupUpcoming(
	campaigns: DiscoverCampaign[],
	chosen: ChosenName[],
	lists: Pick<GameList, 'name' | 'games'>[] = []
): DiscoverGroup[] {
	const groups = groupByGame(campaigns, chosen, lists);
	for (const g of groups) g.campaigns.sort((a, b) => startMs(a) - startMs(b) || a.name.localeCompare(b.name));
	return groups.sort((a, b) => startMs(a.campaigns[0]) - startMs(b.campaigns[0]) || byName(a, b));
}

/** Watch time a campaign asks for: its longest drop, not the sum, since the drops accrue at once. 0 when none is timed. */
export function longestDrop(c: Pick<DiscoverCampaign, 'rewards'>): number {
	return c.rewards.reduce((m, r) => Math.max(m, r.minutes), 0);
}

/** Whole minutes until iso, floored at 0; null when there is no end. */
export function minutesLeft(iso: string | null, now: number): number | null {
	if (!iso) return null;
	const at = Date.parse(iso);
	if (!Number.isFinite(at)) return null;
	return Math.max(0, Math.floor((at - now) / 60000));
}
