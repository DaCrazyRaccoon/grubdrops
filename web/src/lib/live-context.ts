import { getContext } from 'svelte';
import type { LiveStore } from '$lib/stores/live.svelte';

export const LIVE_KEY = 'live';

export function getLive(): LiveStore {
	return getContext<LiveStore>(LIVE_KEY);
}

export const NET_KEY = 'net';

/** Session boot reachability, set by the app layout while /api/session is Unreachable. */
export interface NetState {
	down: boolean;
	retryIn: number;
}

export function getNet(): NetState {
	return getContext<NetState>(NET_KEY);
}

export const PANEL_KEY = 'account-panel';

/** Opens an account's drawer from any page; set by the app layout. */
export interface AccountPanelCtl {
	open(id: string): void;
}

export function getAccountPanel(): AccountPanelCtl | undefined {
	return getContext<AccountPanelCtl | undefined>(PANEL_KEY);
}
