/** Detail page queries (stack skill thunks). Keys start with the SSE entity so the bridge patches and invalidates them. */
import { createQuery, keepPreviousData } from '@tanstack/svelte-query';
import { listSubjects } from '#lib/api';
import { keys } from '#lib/query/keys';
import { getSubject, getSubjectEvents, getSubjectCost, getIdentity, getReport, getRun, getRunLedger, getBundle, listBundles, getMarket, getFinding, getFilings } from './api';

const live = (status: string | undefined) => status === 'running' || status === 'waiting' || status === 'queued';

export const useSubject = (id: () => string) => createQuery(() => ({ queryKey: keys.subject.one(id()), queryFn: () => getSubject(id()), enabled: !!id(), staleTime: 60_000, placeholderData: keepPreviousData }));
export const useSubjectEvents = (id: () => string) => createQuery(() => ({ queryKey: [...keys.subject.one(id()), 'events'], queryFn: () => getSubjectEvents(id()), staleTime: 60_000, placeholderData: keepPreviousData }));
export const useSubjectCost = (id: () => string) => createQuery(() => ({ queryKey: [...keys.subject.one(id()), 'cost'], queryFn: () => getSubjectCost(id()), staleTime: 60_000, retry: false }));
/** The asset's identity (shared by the asset page and the Watchlists coin panel); null id never asks. */
export const useIdentity = (id: () => string | null) => createQuery(() => ({ queryKey: [...keys.subject.one(id() ?? ''), 'identity'], queryFn: () => getIdentity(id()!), enabled: !!id(), staleTime: 5 * 60_000, retry: false }));
/** The asset's market read: its own query so the page never waits on it (skeleton, then fill); the core caches five
 *  minutes, so the page asks again on that rhythm while it is open. */
export const useMarket = (id: () => string) => createQuery(() => ({ queryKey: [...keys.subject.one(id()), 'market'], queryFn: () => getMarket(id()), enabled: !!id(), staleTime: 5 * 60_000, refetchInterval: 5 * 60_000, retry: 1 }));
/** A stock's company and newest SEC filings (the asset page's stock block); only asked for a stock. */
export const useFilings = (id: () => string | null) => createQuery(() => ({ queryKey: [...keys.subject.one(id() ?? ''), 'filings'], queryFn: () => getFilings(id()!), enabled: !!id(), staleTime: 30 * 60_000, retry: 1 }));
/** Why the mandate found it and what the checks said (read only, from the database). */
export const useFinding = (id: () => string) => createQuery(() => ({ queryKey: [...keys.subject.one(id()), 'finding'], queryFn: () => getFinding(id()), enabled: !!id(), staleTime: 60_000, retry: 1 }));
export const useReport = (id: () => string | null) => createQuery(() => ({ queryKey: keys.report.one(id() ?? ''), queryFn: () => getReport(id()!), enabled: !!id(), staleTime: 300_000, placeholderData: keepPreviousData }));
/** Every subject (the Research list's key), for the Subject page's tabs of researched assets. */
export const useSubjectList = () => createQuery(() => ({ queryKey: keys.subject.all(), queryFn: () => listSubjects(), staleTime: 60_000 }));
export const useBundles = () => createQuery(() => ({ queryKey: keys.bundle.all(), queryFn: listBundles, staleTime: 60_000 }));

/** An AI session; polled every 3 s while it runs, so new steps reach the terminal without waiting for an event. */
export const useRun = (id: () => string | null) => createQuery(() => ({
  queryKey: keys.run.one(id() ?? ''), queryFn: () => getRun(id()!), enabled: !!id(), staleTime: 30_000, placeholderData: keepPreviousData,
  refetchInterval: (q: { state: { data?: { run?: { status?: string } } } }) => (live(q.state.data?.run?.status) ? 3000 : false),
}));
export const useRunLedger = (id: () => string | null, running: () => boolean) => createQuery(() => ({
  queryKey: [...keys.run.one(id() ?? ''), 'ledger'], queryFn: () => getRunLedger(id()!), enabled: !!id(), staleTime: 60_000, retry: false,
  refetchInterval: running() ? 5000 : false,
}));
/** A deep dive; polled every 4 s while any role runs, so each role inks in as it finishes. */
export const useBundle = (id: () => string) => createQuery(() => ({
  queryKey: keys.bundle.one(id()), queryFn: () => getBundle(id()), enabled: !!id(), staleTime: 30_000, placeholderData: keepPreviousData,
  refetchInterval: (q: { state: { data?: { bundle?: { status?: string } } } }) => (live(q.state.data?.bundle?.status) ? 4000 : false),
}));
