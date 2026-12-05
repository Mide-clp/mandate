/**
 * What both layouts share about the platform (decision D37): the switcher contract (GET /api/platform/apps) and the
 * kill switch's two actions, which the root layout owns and hands to the research shell and the platform layout.
 */
import { createQuery } from '@tanstack/svelte-query';
import { getContext, setContext } from 'svelte';
import type { PlatformApps } from '@platform/ui/shell/platform';
import { api } from '#lib/api';

export type { PlatformApps };
export const getPlatformApps = () => api.get<PlatformApps>('/api/platform/apps');
/** The switcher's apps, their states and the platform links; the bell's number comes from the notifications count. */
export const usePlatformApps = () => createQuery(() => ({ queryKey: ['platform', 'apps'], queryFn: getPlatformApps, staleTime: 30_000, refetchInterval: 60_000, retry: false }));

export type KillActions = { stop: () => Promise<unknown>; resume: () => Promise<unknown> };
const KILL = Symbol('kill');
export const setKill = (k: KillActions) => setContext(KILL, k);
export const getKill = () => getContext<KillActions>(KILL);
/** Open the kill switch's own two-step dialog (the switcher's Kill switch row asks the console to). */
export const openKill = () => document.querySelector<HTMLElement>('[data-testid="kill-switch"]')?.click();
/** The research app remembers its last screen, as Meme Desk does under meme.last_route, so the switcher's way back
 *  lands where the operator was. */
export const LAST_ROUTE_KEY = 'research.last_route';
