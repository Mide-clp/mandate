/**
 * Watchlists queries (stack skill thunks): the lists, one list's rows, their live quotes, each coin's stored price
 * history (the sparkline), theses, open alerts and alert rules. Every key sits under the `watchlist` entity.
 * Mutations are optimistic (forms skill rung 0 shape: snapshot, write the cache, restore on error, invalidate on
 * settle). Stopping watching is soft state on the core (M7): the delete answers with an undo token good for a few
 * seconds, so the screen offers Undo in a toast instead of a dialog; an add and a new list undo by a compensating
 * call. Acknowledging an alert and the alert rules write through here too. No formatting here.
 */
import { createQuery, createMutation, useQueryClient, type QueryClient } from '@tanstack/svelte-query';
import { keys } from '#lib/query/keys';
import {
  listWatchlists, listItems, getItemPrices, getPriceHistory, getListHistory, listOpenAlerts, listAlertRules,
  createWatchlist, deleteWatchlist, addItem, deleteItem, postBookUndo, ackAlert, createRule, updateRule, deleteRule,
  getResearchPreview, postResearch, putResearchOnAdd, getResearchCost, getSubjectLists, getBatchPreview, postBatchResearch,
  type Watchlist, type WatchItem, type AddSpec, type AlertRow, type RuleBody,
} from './api';

const k = {
  lists: () => keys.watchlist.all(),
  items: (id: string) => keys.watchlist.one(id),
  prices: (id: string) => keys.watchlist.list({ prices: id }),
  history: (subject: string) => keys.watchlist.list({ history: subject }),
  lines: (id: string) => keys.watchlist.list({ lines: id }),
  alerts: () => keys.watchlist.list({ alerts: true }),
  rules: () => keys.watchlist.list({ rules: true }),
  preview: (item: string) => keys.watchlist.list({ research: item }),
  cost: (list: string) => keys.watchlist.list({ cost: list }),
  batch: (list: string, ids: string) => keys.watchlist.list({ batch: list, ids }),
  onLists: (subject: string) => keys.watchlist.list({ onLists: subject }),
};

/** A deep dive is running or queued on some card: the list is read again every 20 s until none is. */
const live = (rows: WatchItem[] | undefined) => (rows ?? []).some((r) => ['queued', 'waiting', 'researching', 'testing', 'writing'].includes(r.research?.stage ?? ''));

export const useWatchlists = () => createQuery(() => ({ queryKey: k.lists(), queryFn: listWatchlists, staleTime: 60_000 }));
export const useItems = (id: () => string | null) => createQuery(() => ({
  queryKey: k.items(id() ?? 'none'), queryFn: () => listItems(id()!), enabled: !!id() && !id()!.startsWith('pending:'), staleTime: 60_000,
  refetchInterval: (q: { state: { data?: WatchItem[] } }) => (live(q.state.data) ? 20_000 : false),
}));
/** Live quotes for one list, every minute while the screen is open (the core quotes on request, nothing is pushed). */
export const usePrices = (id: () => string | null) => createQuery(() => ({
  queryKey: k.prices(id() ?? 'none'), queryFn: () => getItemPrices(id()!), enabled: !!id() && !id()!.startsWith('pending:'),
  staleTime: 30_000, refetchInterval: 60_000,
}));
/** One coin's stored prices for the panel's big chart, thinned by the core to 240 points. */
export const useHistory = (subject: () => string | null) => createQuery(() => ({
  queryKey: k.history(subject() ?? 'none'), queryFn: () => getPriceHistory(subject()!, 240), enabled: !!subject(), staleTime: 300_000, retry: false,
}));
/** Every card's line on one list in one call: each from its add date, 64 points at most. */
export const useListHistory = (id: () => string | null) => createQuery(() => ({
  queryKey: k.lines(id() ?? 'none'), queryFn: () => getListHistory(id()!, 64), enabled: !!id() && !id()!.startsWith('pending:'),
  staleTime: 300_000, retry: false,
}));
export const useOpenAlerts = () => createQuery(() => ({ queryKey: k.alerts(), queryFn: listOpenAlerts, staleTime: 60_000, retry: false }));
export const useAlertRules = () => createQuery(() => ({ queryKey: k.rules(), queryFn: listAlertRules, staleTime: 300_000, retry: false }));

const bump = (qc: QueryClient, listId: string, by: number) =>
  qc.setQueryData<Watchlist[]>(k.lists(), (old) => old?.map((w) => (w.id === listId ? { ...w, items: Math.max(0, w.items + by) } : w)));
const settle = (qc: QueryClient, listId: string) => {
  qc.invalidateQueries({ queryKey: k.items(listId) });
  qc.invalidateQueries({ queryKey: k.prices(listId) });
  qc.invalidateQueries({ queryKey: k.lines(listId) });
  qc.invalidateQueries({ queryKey: k.lists(), exact: true });
};

/** Add a coin: a placeholder card appears at once (pending), the server's row replaces it, an error removes it. */
export const useAddItem = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: ({ listId, spec }: { listId: string; spec: AddSpec; temp: string }) => addItem(listId, spec),
    onMutate: async ({ listId, spec, temp }) => {
      await qc.cancelQueries({ queryKey: k.items(listId) });
      const prev = qc.getQueryData<WatchItem[]>(k.items(listId));
      const now = new Date().toISOString();
      const ghost: WatchItem = {
        id: temp, watchlist_id: listId, subject_id: '', kind: spec.asset_type === 'crypto' ? 'token' : spec.asset_type, asset_type: spec.asset_type,
        chain: '', identifier: spec.identifier, symbol: '', name: '', subject_status: 'watchlist', entry_price: null, entry_price_at: null,
        added_at: now, added_by: 'user', note: '', promoted_at: null, pending: true,
      };
      qc.setQueryData<WatchItem[]>(k.items(listId), (old) => [ghost, ...(old ?? [])]);
      bump(qc, listId, 1);
      return { prev };
    },
    onSuccess: (item, { listId, temp }) => {
      // The core answers an add that is already on the list with the existing row, so drop any duplicate of it.
      qc.setQueryData<WatchItem[]>(k.items(listId), (old) => {
        const rest = (old ?? []).filter((r) => r.id !== temp && r.id !== item.id);
        return [item, ...rest];
      });
    },
    onError: (_e, { listId }, ctx) => { qc.setQueryData(k.items(listId), ctx?.prev); bump(qc, listId, -1); },
    onSettled: (_d, _e, { listId }) => settle(qc, listId),
  }));
};

/** Stop watching: the card leaves the cache at once; an error puts it back where it was. The answer carries the undo
 *  token the core keeps the row under for a few seconds. */
export const useRemoveItem = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: ({ item }: { item: WatchItem }) => deleteItem(item.id),
    onMutate: async ({ item }) => {
      await qc.cancelQueries({ queryKey: k.items(item.watchlist_id) });
      const prev = qc.getQueryData<WatchItem[]>(k.items(item.watchlist_id));
      qc.setQueryData<WatchItem[]>(k.items(item.watchlist_id), (old) => old?.filter((r) => r.id !== item.id));
      bump(qc, item.watchlist_id, -1);
      return { prev };
    },
    onError: (_e, { item }, ctx) => { qc.setQueryData(k.items(item.watchlist_id), ctx?.prev); bump(qc, item.watchlist_id, 1); },
    onSettled: (_d, _e, { item }) => settle(qc, item.watchlist_id),
  }));
};

/** Undo a stop watching inside its window: the core puts the row back and the list settles on it. */
export const useUndoRemove = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: ({ token }: { token: string; listId: string }) => postBookUndo(token),
    onSettled: (_d, _e, { listId }) => settle(qc, listId),
  }));
};

/** Acknowledge an alert: it leaves the open alerts at once; an error puts it back. */
export const useAckAlert = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: ({ id }: { id: string }) => ackAlert(id),
    onMutate: async ({ id }) => {
      await qc.cancelQueries({ queryKey: k.alerts() });
      const prev = qc.getQueryData<AlertRow[]>(k.alerts());
      qc.setQueryData<AlertRow[]>(k.alerts(), (old) => old?.filter((a) => a.id !== id));
      return { prev };
    },
    onError: (_e, _v, ctx) => qc.setQueryData(k.alerts(), ctx?.prev),
    onSettled: () => qc.invalidateQueries({ queryKey: k.alerts() }),
  }));
};

/** Save an alert rule: a new one is created, an existing one updated; the rules settle on the core's answer. */
export const useSaveRule = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: ({ id, body }: { id: string | null; body: RuleBody }) => (id ? updateRule(id, body) : createRule(body)),
    onSettled: () => qc.invalidateQueries({ queryKey: k.rules() }),
  }));
};
export const useDeleteRule = () => {
  const qc = useQueryClient();
  return createMutation(() => ({ mutationFn: ({ id }: { id: string }) => deleteRule(id), onSettled: () => qc.invalidateQueries({ queryKey: k.rules() }) }));
};

/** A new list: its pill appears at once and takes the server's id when it answers. */
export const useCreateList = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: ({ name }: { name: string; temp: string }) => createWatchlist(name),
    onMutate: async ({ name, temp }) => {
      await qc.cancelQueries({ queryKey: k.lists(), exact: true });
      const prev = qc.getQueryData<Watchlist[]>(k.lists());
      const ghost: Watchlist = { id: temp, owner: 'user', name, created_at: new Date().toISOString(), items: 0 };
      // The mandate list stays first (the core's order); a new user list goes straight after it.
      qc.setQueryData<Watchlist[]>(k.lists(), (old) => {
        const all = old ?? [];
        const h = all.filter((w) => w.owner === 'mandate');
        return [...h, ghost, ...all.filter((w) => w.owner !== 'mandate')];
      });
      return { prev };
    },
    onSuccess: (w, { temp }) => qc.setQueryData<Watchlist[]>(k.lists(), (old) => old?.map((x) => (x.id === temp ? { ...w, items: 0 } : x))),
    onError: (_e, _v, ctx) => qc.setQueryData(k.lists(), ctx?.prev),
    onSettled: () => qc.invalidateQueries({ queryKey: k.lists(), exact: true }),
  }));
};

export const useDeleteList = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: ({ id }: { id: string }) => deleteWatchlist(id),
    onMutate: async ({ id }) => {
      await qc.cancelQueries({ queryKey: k.lists(), exact: true });
      const prev = qc.getQueryData<Watchlist[]>(k.lists());
      qc.setQueryData<Watchlist[]>(k.lists(), (old) => old?.filter((w) => w.id !== id));
      return { prev };
    },
    onError: (_e, _v, ctx) => qc.setQueryData(k.lists(), ctx?.prev),
    onSettled: (_d, _e, { id }) => { qc.removeQueries({ queryKey: k.items(id) }); qc.invalidateQueries({ queryKey: k.lists(), exact: true }); },
  }));
};

/** The research confirm's facts for one card, read fresh each time the operator asks (never a stale cost). */
export const fetchResearchPreview = (qc: QueryClient, itemId: string) => qc.fetchQuery({ queryKey: k.preview(itemId), queryFn: () => getResearchPreview(itemId), staleTime: 0 });
/** What one deep dive costs now, for the list switch's confirm. */
export const fetchResearchCost = (qc: QueryClient, listId: string) => qc.fetchQuery({ queryKey: k.cost(listId), queryFn: () => getResearchCost(listId), staleTime: 0 });

/** The batch dialog's facts for the ticked items, read fresh each time. */
export const fetchBatchPreview = (qc: QueryClient, listId: string, itemIds: string[]) =>
  qc.fetchQuery({ queryKey: k.batch(listId, itemIds.join(',')), queryFn: () => getBatchPreview(listId, itemIds), staleTime: 0 });

/** Research the ticked items together: one deep dive each through the core's job path, each answered on its own. */
export const useResearchBatch = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: ({ listId, itemIds }: { listId: string; itemIds: string[] }) => postBatchResearch(listId, itemIds),
    onSettled: (_d, _e, { listId }) => { qc.invalidateQueries({ queryKey: k.items(listId) }); },
  }));
};

/** Research this coin: one deep dive through the core's job path. Pessimistic (it spends money); the card's chip comes
 *  from the list read again on settle. */
export const useResearchItem = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: ({ item }: { item: WatchItem }) => postResearch(item.id),
    onSettled: (_d, _e, { item }) => { qc.invalidateQueries({ queryKey: k.items(item.watchlist_id) }); qc.removeQueries({ queryKey: k.preview(item.id) }); },
  }));
};

/** The list switch: the new value shows at once and the old one comes back on an error. */
export const useResearchOnAdd = () => {
  const qc = useQueryClient();
  const set = (id: string, on: boolean) => qc.setQueryData<Watchlist[]>(k.lists(), (old) => old?.map((w) => (w.id === id ? { ...w, research_on_add: on } : w)));
  return createMutation(() => ({
    mutationFn: ({ id, on }: { id: string; on: boolean }) => putResearchOnAdd(id, on),
    onMutate: async ({ id, on }) => {
      await qc.cancelQueries({ queryKey: k.lists(), exact: true });
      const prev = qc.getQueryData<Watchlist[]>(k.lists())?.find((w) => w.id === id)?.research_on_add ?? false;
      set(id, on);
      return { prev };
    },
    onError: (_e, { id }, ctx) => set(id, ctx?.prev ?? false),
    onSettled: () => qc.invalidateQueries({ queryKey: k.lists(), exact: true }),
  }));
};

/** Every list a coin is on (the asset page). */
export const useSubjectLists = (subject: () => string | null) => createQuery(() => ({
  queryKey: k.onLists(subject() ?? 'none'), queryFn: () => getSubjectLists(subject()!), enabled: !!subject(), staleTime: 60_000, retry: false,
}));
