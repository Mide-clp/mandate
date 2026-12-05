/**
 * The platform pages' own reads (decision D37): each app's spend from the money routes' ?app= (P1d) and its last 14
 * UTC days. Thunks only; the pages format. The switcher contract and the notifications count are the shell's
 * (#lib/shell/apps, #lib/screens/notifications/query), shared with the research layout.
 */
import { createQuery } from '@tanstack/svelte-query';
import { api, type MoneyHome, type LedgerResponse } from '#lib/api';

export type AppId = 'research' | 'meme';
export const APP_IDS: AppId[] = ['research', 'meme'];
const day = (d: Date) => d.toISOString().slice(0, 10);
/** The last 14 UTC days, oldest first, as the ledger's window. */
export function lastDays(now = new Date(), n = 14): string[] {
  const out: string[] = [];
  for (let i = n - 1; i >= 0; i--) out.push(day(new Date(now.getTime() - i * 86_400_000)));
  return out;
}
export const getAppMoney = (app: AppId | 'all') => api.get<MoneyHome & { calls_today?: number }>(`/api/money/home?app=${app}`);
export const getAppDays = (app: AppId, from: string, to: string) => api.get<LedgerResponse>(`/api/money/ledger?app=${app}&group_by=day&from=${from}&to=${to}`);

export const useAppMoney = (app: AppId | 'all') => createQuery(() => ({ queryKey: ['platform', 'money', app], queryFn: () => getAppMoney(app), staleTime: 60_000, retry: false }));
export const useAppDays = (app: AppId) => {
  const days = lastDays();
  return createQuery(() => ({ queryKey: ['platform', 'days', app, days[0]], queryFn: () => getAppDays(app, days[0], days[days.length - 1]), staleTime: 300_000, retry: false }));
};
/** A ledger answer as one number per day, oldest first, 0 for a day with nothing. */
export function perDay(rows: LedgerResponse['rows'] | undefined, days = lastDays()): number[] {
  const by = new Map((rows ?? []).map((r) => [r.day, Number(r.cost_usd) || 0]));
  return days.map((d) => by.get(d) ?? 0);
}
