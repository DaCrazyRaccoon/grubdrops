import { describe, expect, it } from 'vitest';
import type { DiscoverCampaign } from '$lib/api/types';
import {
	filterGroups,
	gameSlug,
	groupByGame,
	groupUpcoming,
	isAdded,
	isUpcoming,
	longestDrop,
	minutesLeft,
	sortGroups,
	splitByStart
} from './discover';

const camp = (p: Partial<DiscoverCampaign> & Pick<DiscoverCampaign, 'id' | 'game'>): DiscoverCampaign => ({
	platform: 'twitch',
	box_art_url: '',
	name: p.id,
	starts_at: null,
	ends_at: null,
	link_url: '',
	needs_link: false,
	rewards: [],
	...p
});

describe('gameSlug', () => {
	it('mirrors Go gameslug.Slug', () => {
		expect(gameSlug('Apex Legends')).toBe('apex-legends');
		expect(gameSlug('Counter-Strike 2')).toBe('counter-strike-2');
		expect(gameSlug("Tom's Game!!")).toBe('toms-game');
		expect(gameSlug('  _Rust_ ')).toBe('rust');
	});
});

describe('isAdded', () => {
	const chosen = [
		{ name: 'Apex Legends', slug: 'apex-legends' },
		{ name: 'Counter Strike', slug: 'counter-strike-2' }
	];
	it('matches by normalized name', () => {
		expect(isAdded(chosen, '  apex   LEGENDS ')).toBe(true);
	});
	it('matches by slug', () => {
		expect(isAdded(chosen, 'Counter-Strike 2')).toBe(true);
	});
	it('matches by Twitch name', () => {
		expect(isAdded([{ name: 'Overwatch 2', slug: 'overwatch-2', twitch_name: 'Overwatch' }], 'Overwatch')).toBe(true);
	});
	it('misses other games', () => {
		expect(isAdded(chosen, 'Rust')).toBe(false);
		expect(isAdded([], 'Rust')).toBe(false);
	});
});

describe('groupByGame', () => {
	const camps = [
		camp({ id: 'k1', game: 'rust', platform: 'kick', box_art_url: 'kick.jpg', ends_at: '2099-01-03T00:00:00Z' }),
		camp({ id: 't1', game: 'Rust', platform: 'twitch', box_art_url: 'twitch.jpg', ends_at: '2099-01-02T00:00:00Z' }),
		camp({ id: 't2', game: 'Apex Legends', ends_at: null }),
		camp({ id: 't3', game: 'Apex Legends', ends_at: '2099-01-01T00:00:00Z' })
	];
	const groups = groupByGame(camps, [{ name: 'Apex Legends', slug: 'apex-legends' }]);

	it('groups across platforms by slug, games A to Z', () => {
		expect(groups.map((g) => g.name)).toEqual(['Apex Legends', 'Rust']);
		expect(groups[1].platforms).toEqual(['kick', 'twitch']);
	});
	it('prefers Twitch name and box art', () => {
		expect(groups[1].name).toBe('Rust');
		expect(groups[1].box_art_url).toBe('twitch.jpg');
	});
	it('orders campaigns soonest ending first, open-ended last', () => {
		expect(groups[0].campaigns.map((c) => c.id)).toEqual(['t3', 't2']);
		expect(groups[1].campaigns.map((c) => c.id)).toEqual(['t1', 'k1']);
	});
	it('flags chosen games', () => {
		expect(groups.map((g) => g.added)).toEqual([true, false]);
	});
	it('counts named lists as added, apart from Shared', () => {
		const [apex, rust] = groupByGame(camps, [{ name: 'Apex Legends', slug: 'apex-legends' }], [
			{ name: 'Alt', games: [{ id: 'g_rust', name: 'Rust' }] },
			{ name: 'Main', games: [{ id: 'g_ow', name: 'Overwatch' }] }
		]);
		expect([apex.added, apex.onShared, apex.lists]).toEqual([true, true, []]);
		expect([rust.added, rust.onShared, rust.lists]).toEqual([true, false, ['Alt']]);
		expect(filterGroups([apex, rust], { q: '', platform: 'all', hideAdded: true })).toEqual([]);
	});
});

describe('filterGroups', () => {
	const groups = groupByGame(
		[
			camp({ id: 'k1', game: 'Rust', platform: 'kick', name: 'Kick Rust', rewards: [{ name: 'Crate', image_url: '', minutes: 60, type: 'item' }] }),
			camp({ id: 't1', game: 'Rust', name: 'Twitch Rust' }),
			camp({
				id: 't2',
				game: 'Apex Legends',
				rewards: [
					{ name: 'Skin', image_url: '', minutes: 30, type: 'item' },
					{ name: 'Badge', image_url: '', minutes: 60, type: 'badge' }
				]
			})
		],
		[{ name: 'Apex Legends', slug: 'apex-legends' }]
	);
	const all = { q: '', platform: 'all' as const, hideAdded: false };

	it('passes everything with an empty filter', () => {
		expect(filterGroups(groups, all)).toEqual(groups);
	});
	it('keeps only one platform', () => {
		const out = filterGroups(groups, { ...all, platform: 'kick' });
		expect(out.map((g) => g.name)).toEqual(['Rust']);
		expect(out[0].campaigns.map((c) => c.id)).toEqual(['k1']);
		expect(out[0].platforms).toEqual(['kick']);
	});
	it('keeps campaigns with a reward of the chosen type', () => {
		const badge = filterGroups(groups, { ...all, reward: 'badge' });
		expect(badge.map((g) => g.name)).toEqual(['Apex Legends']);
		expect(badge[0].campaigns[0].rewards.map((r) => r.name)).toEqual(['Skin', 'Badge']);
		const item = filterGroups(groups, { ...all, reward: 'item' });
		expect(item.map((g) => [g.name, g.campaigns.map((c) => c.id)])).toEqual([
			['Apex Legends', ['t2']],
			['Rust', ['k1']]
		]);
		expect(filterGroups(groups, { ...all, reward: 'emote' })).toEqual([]);
	});
	it('matches game, campaign and reward names', () => {
		expect(filterGroups(groups, { ...all, q: 'apex' }).map((g) => g.name)).toEqual(['Apex Legends']);
		expect(filterGroups(groups, { ...all, q: 'twitch rust' })[0].campaigns.map((c) => c.id)).toEqual(['t1']);
		expect(filterGroups(groups, { ...all, q: 'CRATE' })[0].campaigns.map((c) => c.id)).toEqual(['k1']);
		expect(filterGroups(groups, { ...all, q: 'nothing' })).toEqual([]);
	});
	it('hides added games', () => {
		expect(filterGroups(groups, { ...all, hideAdded: true }).map((g) => g.name)).toEqual(['Rust']);
	});
});

describe('sortGroups', () => {
	const groups = groupByGame(
		[
			camp({ id: 'a1', game: 'Apex Legends', starts_at: '2099-01-01T00:00:00Z', ends_at: '2099-02-01T00:00:00Z' }),
			camp({ id: 'r1', game: 'Rust', starts_at: '2099-01-05T00:00:00Z', ends_at: '2099-03-01T00:00:00Z' }),
			camp({ id: 'r2', game: 'Rust', starts_at: '2099-01-02T00:00:00Z', ends_at: '2099-01-10T00:00:00Z' }),
			camp({ id: 'z1', game: 'Zula' })
		],
		[]
	);

	it('keeps games A to Z by name', () => {
		expect(sortGroups(groups, 'name').map((g) => g.name)).toEqual(['Apex Legends', 'Rust', 'Zula']);
	});
	it('puts the newest start first, games and campaigns, unknown starts last', () => {
		const out = sortGroups(groups, 'newest');
		expect(out.map((g) => g.name)).toEqual(['Rust', 'Apex Legends', 'Zula']);
		expect(out[0].campaigns.map((c) => c.id)).toEqual(['r1', 'r2']);
	});
	it('puts the soonest ending game first, open-ended last', () => {
		expect(sortGroups(groups, 'ending').map((g) => g.name)).toEqual(['Rust', 'Apex Legends', 'Zula']);
	});
	it('does not mutate the input', () => {
		const before = groups.map((g) => [g.name, g.campaigns.map((c) => c.id)]);
		sortGroups(groups, 'newest');
		sortGroups(groups, 'ending');
		expect(groups.map((g) => [g.name, g.campaigns.map((c) => c.id)])).toEqual(before);
	});
});

describe('minutesLeft', () => {
	const now = Date.parse('2099-01-01T00:00:00Z');
	it('counts whole minutes, floored at 0', () => {
		expect(minutesLeft('2099-01-01T01:30:59Z', now)).toBe(90);
		expect(minutesLeft('2098-12-31T00:00:00Z', now)).toBe(0);
	});
	it('is null without an end', () => {
		expect(minutesLeft(null, now)).toBeNull();
		expect(minutesLeft('bad', now)).toBeNull();
	});
});

describe('isUpcoming', () => {
	const now = Date.parse('2099-01-01T00:00:00Z');
	it('is true only for a start after now', () => {
		expect(isUpcoming(camp({ id: 'a', game: 'Rust', starts_at: '2099-01-01T00:00:01Z' }), now)).toBe(true);
		expect(isUpcoming(camp({ id: 'b', game: 'Rust', starts_at: '2099-01-01T00:00:00Z' }), now)).toBe(false);
		expect(isUpcoming(camp({ id: 'c', game: 'Rust', starts_at: null }), now)).toBe(false);
	});
});

describe('splitByStart', () => {
	const now = Date.parse('2099-01-01T00:00:00Z');
	const live = camp({ id: 'live', game: 'Rust', starts_at: '2098-12-01T00:00:00Z' });
	const started = camp({ id: 'started', game: 'Apex', starts_at: '2098-12-31T23:00:00Z', upcoming: true });
	const later = camp({ id: 'later', game: 'Apex', starts_at: '2099-01-08T00:00:00Z', upcoming: true });
	const soon = camp({ id: 'soon', game: 'Zed', starts_at: '2099-01-01T06:00:00Z', upcoming: true });
	it('moves a started upcoming campaign to live', () => {
		const out = splitByStart([live], [started, later, soon], now);
		expect(out.live.map((c) => c.id)).toEqual(['live', 'started']);
	});
	it('orders upcoming soonest first', () => {
		const out = splitByStart([live], [later, soon], now);
		expect(out.upcoming.map((c) => c.id)).toEqual(['soon', 'later']);
	});
});

describe('groupUpcoming', () => {
	it('orders games and campaigns by soonest start', () => {
		const groups = groupUpcoming(
			[
				camp({ id: 'r2', game: 'Rust', starts_at: '2099-01-09T00:00:00Z' }),
				camp({ id: 'a1', game: 'Apex', starts_at: '2099-01-05T00:00:00Z' }),
				camp({ id: 'r1', game: 'Rust', starts_at: '2099-01-02T00:00:00Z', platform: 'kick' })
			],
			[{ name: 'Apex', slug: 'apex' }]
		);
		expect(groups.map((g) => [g.name, g.campaigns.map((c) => c.id)])).toEqual([
			['Rust', ['r1', 'r2']],
			['Apex', ['a1']]
		]);
		expect(groups[1].added).toBe(true);
		expect(groups[0].platforms).toEqual(['kick', 'twitch']);
	});
});

describe('filterGroups hidden', () => {
	const groups = groupByGame([camp({ id: 'a', game: 'Apex Legends' }), camp({ id: 'r', game: 'Rust' })], []);
	const f = { q: '', platform: 'all' as const, hideAdded: false };

	it('drops hidden games by group key', () => {
		const out = filterGroups(groups, { ...f, hidden: new Set(['rust']) });
		expect(out.map((g) => g.key)).toEqual(['apex-legends']);
	});

	it('keeps them when showHidden is on', () => {
		const out = filterGroups(groups, { ...f, hidden: new Set(['rust']), showHidden: true });
		expect(out.map((g) => g.key)).toEqual(['apex-legends', 'rust']);
	});

	it('hides a game on every platform', () => {
		const both = groupByGame([camp({ id: 't', game: 'Rust' }), camp({ id: 'k', game: 'Rust', platform: 'kick' })], []);
		expect(filterGroups(both, { ...f, hidden: new Set(['rust']) })).toEqual([]);
	});
});

describe('longestDrop', () => {
	const rw = (minutes: number) => ({ name: 'r', image_url: '', minutes });
	it('is the longest drop, not the sum', () => {
		expect(longestDrop(camp({ id: 'a', game: 'G', rewards: [rw(30), rw(240), rw(120)] }))).toBe(240);
	});
	it('is 0 when no drop is timed', () => {
		expect(longestDrop(camp({ id: 'a', game: 'G', rewards: [rw(0)] }))).toBe(0);
		expect(longestDrop(camp({ id: 'a', game: 'G' }))).toBe(0);
	});
});
