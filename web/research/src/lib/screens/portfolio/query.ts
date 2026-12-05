/**
 * Portfolio queries and mutations (stack skill thunks) over /api/portfolio/*. Home's usePositions and useBookHistory
 * live here now (home/query.ts re-exports them, so Home is unchanged); the per-book reads and every write the
 * Portfolio screen makes sit beside them. Every write invalidates the whole `portfolio` entity, so the curve, the
 * cards, the story figures and Home's desk all settle on the server's numbers after one change. Paper book: nothing
 * here moves real money.
 */
import { createQuery, createMutation, useQueryClient } from '@tanstack/svelte-query';
import { keys } from '#lib/query/keys';
import {
  listPortfolios, listHoldings, getPortfolioHistory, listBookHoldings, getBookAnalytics, getBookHistory, listBookLog, listPositionLog,
  getPriceStatus, listBookAssets, getThesisNotes, listTheses, postLogChange, putPositionNote, putLogNote, postThesisText, postInvalidation, postExitLadder, postPriceRefresh, createPortfolio,
  type PortfolioPoint, type AssetDay, type LogChange, type Rung, type PricePoint,
} from '#lib/api';
import { removeLogLine, removePosition, postBookUndo, getPriceSeries, putMeta, getMetaHistory } from './api';
import { getTradeThesis, postLockNow, postTighten, postRelock, postDismissExit, postDropCondition, getEntryCheck } from './trade';
import {
  getPositionsResearch, getPositionPreview, postPositionResearch, postPositionThesis, postResearchAll, postThesesAll, getReview, getReviewSettings, postReviewRun,
} from './review-api';

export { usePortfolios } from '#lib/screens/money/query';

export type BookDay = { date: string; value: number; invested: number; assets?: AssetDay[]; unlogged?: { value: number; invested: number } };

/** One point per UTC day (the last mark of each day), summed across the histories given, from the first day anything
 * was put in. The one place the book's daily curve is built, for Home's desk and the Portfolio stage alike. A history
 * read by asset keeps each day's rows (and the unlogged rest) on the day. */
export function bookDays(hists: PortfolioPoint[][]): BookDay[] {
  const byDay = new Map<string, BookDay>();
  for (const hist of hists) {
    const last = new Map<string, PortfolioPoint>();
    for (const pt of hist) last.set(pt.date.slice(0, 10), pt);
    for (const [day, v] of last) {
      const o = byDay.get(day) ?? { date: day, value: 0, invested: 0 };
      o.value += v.value; o.invested += v.invested;
      if (v.assets) o.assets = [...(o.assets ?? []), ...v.assets];
      if (v.unlogged) o.unlogged = { value: (o.unlogged?.value ?? 0) + v.unlogged.value, invested: (o.unlogged?.invested ?? 0) + v.unlogged.invested };
      byDay.set(day, o);
    }
  }
  return [...byDay.values()].filter((d) => d.invested > 0).sort((a, b) => a.date.localeCompare(b.date));
}

/** At most n points, evenly sampled, the first and the last always kept. */
export function sample<T>(xs: T[], n: number): T[] {
  if (xs.length <= n) return xs;
  const step = (xs.length - 1) / (n - 1);
  return Array.from({ length: n }, (_, i) => xs[Math.round(i * step)]);
}

/** Open positions across every tracked portfolio that has any, newest prices first; one query so Home has one state. */
export const usePositions = () => createQuery(() => ({
  queryKey: keys.portfolio.list({ open: true }),
  queryFn: async () => {
    const ps = (await listPortfolios()).filter((p) => p.open_positions > 0);
    const all = await Promise.all(ps.map((p) => listHoldings(p.id)));
    return all.flat().filter((h) => h.qty > 0).sort((a, b) => (b.value ?? 0) - (a.value ?? 0));
  },
  staleTime: 60_000,
}));

/** The book's value over time for the desk's curve: every portfolio with open positions, summed per UTC day (the last
 * point of each day), from the first day anything was put in; at most 90 points, evenly sampled, today always kept. */
export const useBookHistory = () => createQuery(() => ({
  queryKey: keys.portfolio.list({ history: true }),
  queryFn: async () => {
    const ps = (await listPortfolios()).filter((p) => p.open_positions > 0);
    return sample(bookDays(await Promise.all(ps.map((p) => getPortfolioHistory(p.id)))), 90);
  },
  staleTime: 300_000,
}));

// ---- one book (the Portfolio screen) ----

type Id = () => string | null;
const on = (id: Id) => !!id();

export const useHoldings = (pid: Id) => createQuery(() => ({
  queryKey: keys.portfolio.list({ holdings: pid() }), enabled: on(pid), staleTime: 60_000,
  queryFn: async () => (await listBookHoldings(pid()!)).filter((h) => h.qty > 0).sort((a, b) => (b.value ?? 0) - (a.value ?? 0)),
}));
export const useAnalytics = (pid: Id) => createQuery(() => ({ queryKey: keys.portfolio.list({ analytics: pid() }), enabled: on(pid), staleTime: 60_000, queryFn: () => getBookAnalytics(pid()!) }));
/** Daily points for one book and one asset class lens (ALL, crypto, stock, fx), each with its per asset rows (the
 *  by=asset read: one point per UTC day); the stage samples after it trims. */
export const useHistory = (pid: Id, lens: () => string) => createQuery(() => ({
  queryKey: keys.portfolio.list({ history: pid(), lens: lens(), by: 'asset' }), enabled: on(pid), staleTime: 300_000,
  queryFn: async () => bookDays([await getBookHistory(pid()!, lens(), true)]),
}));
export const useLog = (pid: Id) => createQuery(() => ({ queryKey: keys.portfolio.list({ log: pid() }), enabled: on(pid), staleTime: 60_000, queryFn: () => listBookLog(pid()!) }));
export const usePositionLog = (pid: Id, subject: Id) => createQuery(() => ({
  queryKey: keys.portfolio.list({ log: pid(), subject: subject() }), enabled: on(pid) && on(subject), staleTime: 60_000,
  queryFn: () => listPositionLog(pid()!, subject()!),
}));
export const usePriceStatus = () => createQuery(() => ({ queryKey: keys.portfolio.one('prices-status'), queryFn: getPriceStatus, staleTime: 60_000, refetchInterval: 60_000 }));
/** Every asset the book or a watchlist ever held: the subject id to ticker map the log rows need (they carry ids only). */
export const useAssets = () => createQuery(() => ({ queryKey: keys.portfolio.list({ assets: true }), queryFn: listBookAssets, staleTime: 300_000 }));
/** Stored prices for one asset, thinned by the core to 120 points (first and last kept). */
export const usePriceHistory = (subject: Id) => createQuery(() => ({
  queryKey: keys.portfolio.list({ prices: subject() }), enabled: on(subject), staleTime: 300_000,
  queryFn: (): Promise<PricePoint[]> => getPriceSeries(subject()!, 120),
}));
/** The edits to the moon target and the invalidation text, newest first. */
export const useMetaHistory = (subject: Id, enabled: () => boolean) => createQuery(() => ({
  queryKey: keys.portfolio.list({ metaHistory: subject() }), enabled: on(subject) && enabled(), staleTime: 60_000, queryFn: () => getMetaHistory(subject()!),
}));
export const useThesisNotes = (subject: Id, enabled: () => boolean) => createQuery(() => ({
  queryKey: keys.portfolio.list({ thesisNotes: subject() }), enabled: on(subject) && enabled(), staleTime: 300_000, queryFn: () => getThesisNotes(subject()!),
}));
/** The researched thesis on file for this asset in this book (read only here; building one costs AI money). */
export const useResearchedThesis = (subject: Id, pid: Id) => createQuery(() => ({
  queryKey: keys.portfolio.list({ thesis: subject(), book: pid() }), enabled: on(subject) && on(pid), staleTime: 300_000,
  queryFn: async () => (await listTheses(subject()!, pid()!)).find((t) => t.status === 'active' || t.status === 'broken') ?? null,
}));

// ---- writes (paper only) ----

const settle = (qc: ReturnType<typeof useQueryClient>) => qc.invalidateQueries({ queryKey: keys.portfolio.all() });
const write = <A, R>(fn: (a: A) => Promise<R>) => {
  const qc = useQueryClient();
  return createMutation(() => ({ mutationFn: fn, onSuccess: () => settle(qc) }));
};

/** Log a change: buy more, sell some, set a new total, or open a new position. Pessimistic (rung 2, from a dialog). */
export const useLogChange = () => write((b: LogChange) => postLogChange(b));
/** Strike a log line or a whole position: done at once, answered with an undo token the core honours for a few seconds. */
export const useUndoEntry = () => write((id: number) => removeLogLine(id));
export const useRemovePosition = () => write(({ pid, subject }: { pid: string; subject: string }) => removePosition(pid, subject));
/** Put back what one of those removed, inside its window. */
export const useBookUndo = () => write((token: string) => postBookUndo(token));
/** The moon target and the invalidation text: a plain edit, each change kept in the asset's history. */
export const useMeta = () => write(({ subject, body }: { subject: string; body: { moon_target?: string; invalidation_price?: string } }) => putMeta(subject, body));
/** Notes, the thesis line, the stamp and the ladder: rung 0, saved as typed; the inline line says when it failed. */
export const usePositionNote = () => write(({ pid, subject, note }: { pid: string; subject: string; note: string }) => putPositionNote(pid, subject, note));
export const useLogNote = () => write(({ id, note }: { id: number; note: string }) => putLogNote(id, note));
export const useThesisText = () => write(({ subject, text }: { subject: string; text: string }) => postThesisText(subject, text));
export const useInvalidation = () => write(({ subject, broken }: { subject: string; broken: boolean }) => postInvalidation(subject, broken));
export const useExitLadder = () => write(({ subject, ladder }: { subject: string; ladder: Rung[] }) => postExitLadder(subject, ladder));
export const useRefreshPrices = () => write(() => postPriceRefresh());
export const useCreatePortfolio = () => write((name: string) => createPortfolio(name));

// ---- research and theses from the book; the daily review (review-api.ts) ----

/** Each open position's research and thesis state, both budgets and the batches' totals. Read again every minute while
 *  the page is open, so a queued deep dive or build shows its progress; every research write settles it at once. */
export const usePositionsResearch = (pid: Id) => createQuery(() => ({
  queryKey: keys.portfolio.list({ research: pid() }), enabled: on(pid), staleTime: 30_000, refetchInterval: 60_000,
  queryFn: () => getPositionsResearch(pid()!),
}));
/** The Research this confirm's facts for one held asset, read fresh each time (never a stale cost). */
export const fetchPositionPreview = (qc: ReturnType<typeof useQueryClient>, pid: string, subject: string) =>
  qc.fetchQuery({ queryKey: keys.portfolio.list({ preview: subject, book: pid }), queryFn: () => getPositionPreview(pid, subject), staleTime: 0 });
const research = <A, R>(fn: (a: A) => Promise<R>) => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: fn,
    onSettled: () => { qc.invalidateQueries({ queryKey: keys.portfolio.all() }); qc.invalidateQueries({ queryKey: keys.subject.all() }); },
  }));
};
/** Research this, Build or Rebuild thesis, and the two batches: the operator's lane, each answered by the core. */
export const useResearchPosition = () => research(({ pid, subject }: { pid: string; subject: string }) => postPositionResearch(pid, subject));
export const usePositionThesis = () => research(({ pid, subject }: { pid: string; subject: string }) => postPositionThesis(pid, subject));
export const useResearchAll = () => research((pid: string) => postResearchAll(pid));
export const useThesesAll = () => research((pid: string) => postThesesAll(pid));

/** A day's review (the newest when day is null); notes land a few minutes after the pass, so it is read every minute. */
export const useReview = (day: () => string | null) => createQuery(() => ({
  queryKey: keys.portfolio.list({ review: day() ?? 'latest' }), staleTime: 30_000, refetchInterval: 60_000, queryFn: () => getReview(day()),
}));
export const useReviewSettings = () => createQuery(() => ({ queryKey: keys.portfolio.one('review-settings'), staleTime: 60_000, queryFn: getReviewSettings }));
/** Run the review now (the operator's own ask): the page reads the new day at once. */
export const useRunReview = () => research(() => postReviewRun());

// ---- the locked trade thesis (trade.ts) ----

/** One position's locked thesis, its proposal, the research view and the close flow's prefill. */
export const useTradeThesis = (pid: Id, subject: Id) => createQuery(() => ({
  queryKey: keys.portfolio.list({ trade: subject(), book: pid() }), enabled: on(pid) && on(subject), staleTime: 30_000, retry: false,
  queryFn: () => getTradeThesis(pid()!, subject()!),
}));
/** The add confirm's warning for a position about to open (subject: an id or a ticker). Read fresh each time. */
export const fetchEntryCheck = (qc: ReturnType<typeof useQueryClient>, pid: string, subject: string, assetType?: string) =>
  qc.fetchQuery({ queryKey: keys.portfolio.list({ entryCheck: subject, book: pid, assetType }), queryFn: () => getEntryCheck(pid, subject, assetType), staleTime: 0 });
/** Lock, tighten, re-lock and dismiss: the operator's writes on a lock. Each settles the book and the asset's thesis. */
export function useLockWrites() {
  const qc = useQueryClient();
  const done = () => { qc.invalidateQueries({ queryKey: keys.portfolio.all() }); qc.invalidateQueries({ queryKey: keys.job.all() }); };
  return {
    lockNow: createMutation(() => ({ mutationFn: ({ pid, subject, thesisId }: { pid: string; subject: string; thesisId: string }) => postLockNow(pid, subject, thesisId), onSuccess: done })),
    tighten: createMutation(() => ({ mutationFn: ({ lockId, thesisId }: { lockId: string; thesisId: string }) => postTighten(lockId, thesisId), onSuccess: done })),
    relock: createMutation(() => ({ mutationFn: ({ lockId, thesisId, reason }: { lockId: string; thesisId: string; reason: string }) => postRelock(lockId, thesisId, reason), onSuccess: done })),
    dismiss: createMutation(() => ({ mutationFn: ({ lockId, reason }: { lockId: string; reason: string }) => postDismissExit(lockId, reason), onSuccess: done })),
    drop: createMutation(() => ({ mutationFn: ({ lockId, predicateId, note }: { lockId: string; predicateId: string; note?: string }) => postDropCondition(lockId, predicateId, note), onSuccess: done })),
  };
}
