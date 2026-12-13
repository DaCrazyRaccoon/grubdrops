import type { Account, Game, GameList, ListGame } from '$lib/api/types';

/** Case- and space-insensitive key, so a typed name matches a listed game. */
const nameKey = (name: string) => name.trim().toLowerCase().replace(/\s+/g, ' ');

/** Longest list name the server takes, in characters. */
export const LIST_NAME_MAX = 40;

/** The Shared list's name; the server keeps it from named lists. */
const SHARED_NAME = 'shared list';

/** The Shared list (chosen games, rank order) as list games. */
export function sharedGames(games: Pick<Game, 'id' | 'name'>[]): ListGame[] {
	return games.map((g) => ({ id: g.id, name: g.name }));
}

/** Games of the list an account can be on: id null is the Shared list. An unknown id has none. */
export function gamesOn(id: string | null, shared: ListGame[], lists: GameList[]): ListGame[] {
	if (id === null) return shared;
	return lists.find((l) => l.id === id)?.games ?? [];
}

/** How many games an account mines: its list minus its skips, plus the extras not on the list. */
export function mineCount(base: ListGame[], skip: string[], extra: ListGame[]): number {
	return base.filter((g) => !skip.includes(g.id)).length + extra.filter((e) => !base.some((g) => g.id === e.id)).length;
}

/** Accounts on the list; id null counts the Shared list. */
export function onList(accounts: Pick<Account, 'list_id'>[], id: string | null): number {
	return accounts.filter((a) => a.list_id === id).length;
}

/** Whether the list holds g, by id or by name. */
export function hasGame(list: ListGame[], g: ListGame): boolean {
	const k = nameKey(g.name);
	return list.some((x) => (g.id !== '' && x.id === g.id) || nameKey(x.name) === k);
}

/** Appends g unless the list has it, by id or by name. Blank names are dropped. */
export function addGame(list: ListGame[], g: ListGame): ListGame[] {
	const name = g.name.trim();
	if (!name || hasGame(list, { id: g.id, name })) return list;
	return [...list, { id: g.id, name }];
}

/** Whether two lists hold the same games in the same order. */
export function sameList(a: ListGame[], b: ListGame[]): boolean {
	return a.length === b.length && a.every((g, i) => g.id === b[i].id && nameKey(g.name) === nameKey(b[i].name));
}

/** Swaps item i with its neighbour in dir; the same array when that runs off an end. */
export function moveItem<T>(list: T[], i: number, dir: -1 | 1): T[] {
	const j = i + dir;
	if (j < 0 || j >= list.length) return list;
	const next = [...list];
	[next[i], next[j]] = [next[j], next[i]];
	return next;
}

/** Adds x when missing, else removes it. */
export function flip(list: string[], x: string): string[] {
	return list.includes(x) ? list.filter((y) => y !== x) : [...list, x];
}

/** First name from name(1), name(2)… that no list uses. */
export function freeName(name: (n: number) => string, lists: Pick<GameList, 'name'>[]): string {
	const taken = new Set(lists.map((l) => nameKey(l.name)));
	for (let n = lists.length + 1; ; n++) {
		const s = name(n);
		if (!taken.has(nameKey(s))) return s;
	}
}

/** Why the server would refuse the name, checked before saving; null when it looks fine. */
export function nameProblem(name: string, lists: Pick<GameList, 'id' | 'name'>[], self: string | null): 'length' | 'taken' | null {
	const s = name.trim();
	const n = [...s].length;
	if (n === 0 || n > LIST_NAME_MAX) return 'length';
	const k = nameKey(s);
	if (k === SHARED_NAME || lists.some((l) => l.id !== self && nameKey(l.name) === k)) return 'taken';
	return null;
}

/** A pasted Twitch or Kick category link; api.resolveLink turns it into a game. */
export function isLink(text: string): boolean {
	return /(^|\/\/|\.)(twitch\.tv|kick\.com)\//i.test(text.trim());
}
