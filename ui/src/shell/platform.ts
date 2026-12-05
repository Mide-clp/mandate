// copy-lint-ignore-file: harness-only words; no Long Tail app shows them.
/**
 * The platform's switcher contract (GET /api/platform/apps; FRONTEND 4.0, decisions D21 and D37) and the words every
 * app's bell and switcher say about it. One shape for every console: the research console, Meme Desk and the neutral
 * platform pages read the same answer and draw it with AppSwitcher and PlatformBell.
 */
export type PlatformApp = { id: string; name: string; line: string; href: string; state: string; reachable?: boolean };
export type PlatformService = { id: string; name: string; href: string };
/** The platform-wide unread (needs you and worth knowing), split by Notification Center group when every app is counted. */
export type PlatformBell = { count: number; by_app?: Partial<Record<NoteScope, number>> };
export type PlatformApps = {
  apps: PlatformApp[];
  services: PlatformService[];
  /** The platform's own page (/platform); absent from an app that answers on its own. */
  platform?: { name: string; href: string };
  bell: PlatformBell;
  kill: { stopped: boolean; since: string | null };
  source?: string;
};

/** The Notification Center's groups, in the order the page shows them (D37). */
export type NoteScope = 'research' | 'meme' | 'platform';
export const NOTE_SCOPES: { id: NoteScope; name: string; line: string }[] = [
  { id: 'research', name: 'Research', line: 'research jobs, deep dives, the portfolio and themes' },
  { id: 'meme', name: 'Meme Desk', line: 'the desk, its sources and its paper book' },
  { id: 'platform', name: 'Platform', line: 'the kill switch, the daily cap, AI services and spend' },
];
export const scopeName = (s: string) => NOTE_SCOPES.find((x) => x.id === s)?.name ?? s;

/** The platform's links, newest first in the switcher; the ids are the contract's. */
export const PLATFORM_PAGES = {
  home: '/platform',
  notifications: '/platform/notifications',
  settings: '/platform/settings',
  spend: '/platform/spend',
} as const;

/** "3 unread across the platform: 2 Research, 1 Meme Desk" (the bell's accessible name and tooltip). */
export function bellWords(bell: PlatformBell | undefined): string {
  if (!bell) return 'Notifications for every app';
  if (!bell.count) return 'Notifications for every app, nothing unread';
  const parts = NOTE_SCOPES.filter((s) => (bell.by_app?.[s.id] ?? 0) > 0).map((s) => `${bell.by_app![s.id]} ${s.name}`);
  return `Notifications for every app, ${bell.count} unread${parts.length ? `: ${parts.join(', ')}` : ''}`;
}

/** The pill's numeral: 9+ past nine. */
export const bellPill = (n: number) => (n > 9 ? '9+' : String(n));

const STATE_WORD: Record<string, string> = { running: 'running', halted: 'halted', stopped: 'stopped', paper: 'paper', live: 'live', unknown: 'not answering' };
export const appStateWord = (s: string) => STATE_WORD[s] ?? s;
