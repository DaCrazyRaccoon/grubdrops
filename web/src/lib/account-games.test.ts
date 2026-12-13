import { describe, expect, it } from 'vitest';
import { addGame, freeName, gamesOn, isLink, mineCount, moveItem, nameProblem, sameList } from './account-games';

describe('gamesOn', () => {
	const shared = [{ id: 'g1', name: 'One' }];
	const lists = [{ id: 'gl_1', name: 'Kick', games: [{ id: 'g2', name: 'Two' }] }];
	it('reads Shared for null and the named list by id', () => {
		expect(gamesOn(null, shared, lists)).toBe(shared);
		expect(gamesOn('gl_1', shared, lists)).toEqual([{ id: 'g2', name: 'Two' }]);
	});
	it('has nothing for a list that is gone', () => {
		expect(gamesOn('gl_x', shared, lists)).toEqual([]);
	});
});

describe('mineCount', () => {
	const base = [{ id: 'g1', name: 'One' }, { id: 'g2', name: 'Two' }];
	it('is the list minus skips plus the extras off the list', () => {
		expect(mineCount(base, [], [])).toBe(2);
		expect(mineCount(base, ['g1'], [{ id: 'g3', name: 'Three' }])).toBe(2);
	});
	it('counts an extra that is on the list once, even when its list copy is skipped', () => {
		expect(mineCount(base, [], [{ id: 'g2', name: 'Two' }])).toBe(2);
		expect(mineCount(base, ['g2'], [{ id: 'g2', name: 'Two' }])).toBe(1);
	});
});

describe('addGame', () => {
	const list = [{ id: 'g1', name: 'Apex Legends' }];
	it('appends a new game, trimmed', () => {
		expect(addGame(list, { id: '', name: '  Rust ' })).toEqual([...list, { id: '', name: 'Rust' }]);
	});
	it('skips a game already listed by id or by name', () => {
		expect(addGame(list, { id: 'g1', name: 'Other' })).toBe(list);
		expect(addGame(list, { id: '', name: 'apex  legends' })).toBe(list);
		expect(addGame(list, { id: '', name: '   ' })).toBe(list);
	});
});

describe('sameList', () => {
	it('compares order and names', () => {
		const a = [{ id: 'g1', name: 'One' }, { id: '', name: 'Two' }];
		expect(sameList(a, [{ id: 'g1', name: 'One' }, { id: '', name: 'two' }])).toBe(true);
		expect(sameList(a, [a[1], a[0]])).toBe(false);
		expect(sameList(a, a.slice(0, 1))).toBe(false);
	});
});

describe('moveItem', () => {
	it('swaps with the neighbour and stops at the ends', () => {
		const l = ['a', 'b', 'c'];
		expect(moveItem(l, 1, -1)).toEqual(['b', 'a', 'c']);
		expect(moveItem(l, 2, 1)).toBe(l);
		expect(moveItem(l, 0, -1)).toBe(l);
	});
});

describe('freeName', () => {
	it('skips names already in use, any case', () => {
		const name = (n: number) => `List ${n}`;
		expect(freeName(name, [])).toBe('List 1');
		expect(freeName(name, [{ name: 'list 2' }])).toBe('List 3');
		expect(freeName(name, [{ name: 'Kick' }, { name: 'List 3' }])).toBe('List 4');
	});
});

describe('nameProblem', () => {
	const lists = [{ id: 'gl_1', name: 'Kick' }];
	it('wants 1 to 40 characters after trimming', () => {
		expect(nameProblem('🎮'.repeat(40), lists, null)).toBeNull();
		expect(nameProblem('   ', lists, null)).toBe('length');
		expect(nameProblem('x'.repeat(41), lists, null)).toBe('length');
	});
	it('refuses another list name and the Shared list, any case', () => {
		expect(nameProblem(' kick ', lists, null)).toBe('taken');
		expect(nameProblem('SHARED LIST', lists, null)).toBe('taken');
	});
	it('lets a list keep its own name', () => {
		expect(nameProblem('Kick', lists, 'gl_1')).toBeNull();
	});
});

describe('isLink', () => {
	it('spots Twitch and Kick links, not game names', () => {
		expect(isLink('https://www.twitch.tv/directory/category/rust')).toBe(true);
		expect(isLink('kick.com/category/rust')).toBe(true);
		expect(isLink('Rust')).toBe(false);
		expect(isLink('Kick.com Simulator')).toBe(false);
	});
});
