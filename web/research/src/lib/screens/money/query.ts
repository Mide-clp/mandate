/** Money queries (stack skill thunks): the ledger, the bill check, the AI services and the paper portfolio. */
import { createQuery } from '@tanstack/svelte-query';
import { keys } from '#lib/query/keys';
import {
  getLedger, getMoneySummary, getReconciliation, listProviders, listPortfolios, listHoldings, getPortfolioHistory,
  getPortfolioAnalytics, getTradingProfit,
} from '#lib/api';

export { useMoneyHome } from '#lib/shell/query';

/** GET /api/money/ledger under ['spend', 'list', {group_by, from, to}]: the bridge invalidates spend on run.finished. */
export const useLedger = (groupBy: () => string, from: () => string, to: () => string) =>
  createQuery(() => ({ queryKey: keys.spend.list({ group_by: groupBy(), from: from(), to: to() }), queryFn: () => getLedger(groupBy(), from(), to()), staleTime: 60_000 }));
export const useSummary = (from: () => string, to: () => string) =>
  createQuery(() => ({ queryKey: keys.spend.list({ summary: true, from: from(), to: to() }), queryFn: () => getMoneySummary(from(), to()), staleTime: 60_000 }));
export const useReconciliation = (from: () => string, to: () => string) =>
  createQuery(() => ({ queryKey: keys.spend.list({ recon: true, from: from(), to: to() }), queryFn: () => getReconciliation(from(), to()), staleTime: 60_000 }));
export const useProviders = () => createQuery(() => ({ queryKey: keys.provider.all(), queryFn: listProviders, staleTime: 30_000 }));

/** The tracked portfolios with an open position: the one with the most open positions is the book Money shows. */
export const usePortfolios = () => createQuery(() => ({ queryKey: keys.portfolio.list({ portfolios: true }), queryFn: listPortfolios, staleTime: 60_000 }));
export const useBook = (id: () => string | null) => createQuery(() => ({
  queryKey: keys.portfolio.list({ book: id() }),
  queryFn: async () => {
    const pid = id()!;
    const [holdings, history, analytics] = await Promise.all([listHoldings(pid), getPortfolioHistory(pid), getPortfolioAnalytics(pid)]);
    return { holdings: holdings.filter((h) => h.qty > 0).sort((a, b) => (b.value ?? 0) - (a.value ?? 0)), history, analytics };
  },
  enabled: !!id(),
  staleTime: 60_000,
}));
export const useTrading = () => createQuery(() => ({ queryKey: keys.portfolio.one('trading-profit'), queryFn: getTradingProfit, staleTime: 60_000 }));
