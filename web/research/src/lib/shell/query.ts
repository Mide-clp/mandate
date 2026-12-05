/** Shell queries (stack skill thunks): the money figures the kill switch dialog names. */
import { createQuery } from '@tanstack/svelte-query';
import { keys } from '#lib/query/keys';
import { getMoneyHome, getConfirm } from '#lib/api';

/** GET /api/money/home under ['spend', 'home']; `enabled` lets the dialog fetch only while it is open. */
export const useMoneyHome = (enabled: () => boolean = () => true) =>
  createQuery(() => ({ queryKey: keys.spend.one('home'), queryFn: getMoneyHome, staleTime: 60_000, enabled: enabled() }));

/** GET /api/confirm/{action} under ['spend', 'confirm:<action>'] (the spend entity, so ledger events refresh it), fetched
 * fresh each time the dialog opens; until it answers the dialog shows the copy composed from the shell's counts. */
export const useConfirm = (action: 'stop' | 'resume', enabled: () => boolean) =>
  createQuery(() => ({ queryKey: keys.spend.one(`confirm:${action}`), queryFn: () => getConfirm(action), staleTime: 0, enabled: enabled() }));
