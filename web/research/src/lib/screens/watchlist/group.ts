/**
 * Group by on the Watchlists page (the operator, 12 Oct 2026: "for mandate pick watchlist, is there a way to have it
 * grouped by something, so it doesn't get crowded"). The coins are sorted first (the page's Sort) and then split into
 * groups that keep that order inside each. Pure: no markup, no storage.
 */
import { LABELS, sortLabels } from '#lib/labels';
import { isRejected, stageLive } from './words';
import type { WatchItem } from './api';

export type GroupBy = 'kind' | 'sector' | 'label' | 'stage' | 'chain' | 'source' | 'theme' | 'none';
/** Kind and Sector (12 Oct 2026; the operator: "the mandate multi watchlist ability not to cluster everything together
 *  ability to group by a common shared something") come first: Kind splits crypto from stocks (and crypto into coins,
 *  tokens and protocols), Sector puts a stock under its sector (FMP, else SEC's SIC words) and a coin under its label. */
export const GROUP_BYS: { k: GroupBy; label: string }[] = [
  { k: 'kind', label: 'Kind' }, { k: 'sector', label: 'Sector' },
  { k: 'label', label: 'Label' }, { k: 'stage', label: 'Stage' }, { k: 'chain', label: 'Chain' }, { k: 'source', label: 'Source' },
  { k: 'theme', label: 'Theme' }, { k: 'none', label: 'None' },
];
export const DEFAULT_GROUP: GroupBy = 'label';
export const isGroupBy = (v: unknown): v is GroupBy => GROUP_BYS.some((g) => g.k === v);

const isStock = (it: Pick<WatchItem, 'kind' | 'asset_type'>) => it.kind === 'stock' || it.asset_type === 'stock';
/** The grouping a list opens with until the viewer picks one: Kind for a list that mixes crypto and stocks, Sector for a
 *  list of stocks only, Label for a list of crypto only (and an empty list). */
export function defaultGroup(items: Pick<WatchItem, 'kind' | 'asset_type' | 'pending'>[]): GroupBy {
  const real = items.filter((it) => !it.pending);
  const stocks = real.filter(isStock).length;
  if (stocks && stocks < real.length) return 'kind';
  if (stocks && stocks === real.length) return 'sector';
  return DEFAULT_GROUP;
}

const KIND_ORDER = ['coin', 'token', 'protocol', 'stock', 'fx', 'other'];
const KIND_WORDS: Record<string, string> = {
  coin: 'Crypto · Coins', token: 'Crypto · Tokens', protocol: 'Crypto · Protocols and projects', stock: 'Stocks', fx: 'Currencies and cash', other: 'Other',
};
function kindKey(it: Pick<WatchItem, 'kind' | 'asset_type'>): string {
  if (isStock(it)) return 'stock';
  switch (it.kind) {
    case 'coin': return 'coin';
    case 'token': case 'memecoin': return 'token';
    case 'protocol': case 'project': return 'protocol';
    case 'fx': case 'cash': return 'fx';
  }
  return it.asset_type === 'coin' ? 'coin' : it.asset_type === 'crypto' ? 'token' : 'other';
}

export type Group = { key: string; label: string; items: WatchItem[] };

const CHAIN: Record<string, string> = {
  solana: 'Solana', ethereum: 'Ethereum', base: 'Base', bsc: 'BNB Chain', arbitrum: 'Arbitrum', polygon: 'Polygon', avalanche: 'Avalanche',
  sui: 'Sui', ton: 'TON', robinhood: 'Robinhood Chain', evm: 'EVM chain',
};
const FEED: Record<string, string> = {
  dexscreener: 'DexScreener', geckoterminal: 'GeckoTerminal', coingecko: 'CoinGecko', exchange_listings: 'Exchange listings',
  defillama: 'DefiLlama', defillama_fees: 'DefiLlama fees', mispricing: 'Valuation check', manual: 'Added by you',
};
const STAGE_ORDER = ['Watchlist', 'Being researched', 'Researched', 'Found', 'Passed'];

/** One coin's group under a grouping: its key and its words. A coin with several labels sits under its first. */
export function groupOf(it: WatchItem, by: GroupBy): { key: string; label: string } {
  switch (by) {
    case 'kind': {
      const k = kindKey(it);
      return { key: k, label: KIND_WORDS[k] };
    }
    case 'sector': {
      if (isStock(it)) {
        const s = it.sector || it.sic_description;
        return s ? { key: `stock:${s}`, label: s } : { key: '~nosector', label: 'Sector not known yet' };
      }
      const l = sortLabels(it.labels)[0];
      return l ? { key: `crypto:${l}`, label: l } : { key: '~none', label: 'No label' };
    }
    case 'label': {
      const l = sortLabels(it.labels)[0];
      return l ? { key: l, label: l } : { key: '~none', label: 'No label' };
    }
    case 'stage': {
      const w = isRejected(it) ? 'Passed' : stageLive(it.research) ? 'Being researched'
        : it.subject_status === 'researched' || it.research?.stage === 'done' ? 'Researched'
        : it.subject_status === 'watchlist' || it.pending ? 'Watchlist' : 'Found';
      return { key: w, label: w };
    }
    case 'chain': {
      if (it.asset_type === 'stock' || it.kind === 'stock') return { key: '~stock', label: 'Stocks' };
      if (it.place?.native) return { key: 'native', label: 'Native coins' };
      if (it.place && (!it.place.known || !it.place.chain)) return { key: '~nochain', label: 'Chain not known' };
      if (it.place?.chain) return { key: it.place.chain, label: it.place.label };
      if (!it.chain) return it.kind === 'coin' || it.asset_type === 'coin' ? { key: '~coin', label: 'Coins (no single chain)' } : { key: '~nochain', label: 'No chain' };
      return { key: it.chain, label: CHAIN[it.chain] ?? it.chain[0].toUpperCase() + it.chain.slice(1) };
    }
    case 'source': {
      const f = (it.sources ?? []).find((x) => x !== 'manual');
      if (f) return { key: f, label: FEED[f] ?? f };
      return it.added_by === 'mandate' ? { key: '~mandate', label: 'The desk' } : { key: '~you', label: 'Added by you' };
    }
    case 'theme': {
      const t = it.themes?.[0];
      return t ? { key: t, label: t } : { key: '~none', label: 'No theme' };
    }
  }
  return { key: 'all', label: 'All' };
}

/** Split a sorted list into groups, each keeping the list's order. Kinds, labels and stages come in their own order;
 *  sectors, chains, sources and themes largest first; the catch-all groups ("No label", "Added by you") last. */
export function groupItems(items: WatchItem[], by: GroupBy): Group[] {
  const m = new Map<string, Group>();
  for (const it of items) {
    const g = groupOf(it, by);
    const had = m.get(g.key);
    if (had) had.items.push(it); else m.set(g.key, { ...g, items: [it] });
  }
  const rank = (g: Group) => {
    if (by === 'kind') { const i = KIND_ORDER.indexOf(g.key); return i < 0 ? 99 : i; }
    if (by === 'label') { const i = (LABELS as readonly string[]).indexOf(g.key); return i < 0 ? 999 : i; }
    if (by === 'stage') { const i = STAGE_ORDER.indexOf(g.key); return i < 0 ? 99 : i; }
    return g.key.startsWith('~') ? 999 : -g.items.length;
  };
  return [...m.values()].sort((a, b) => rank(a) - rank(b) || a.label.localeCompare(b.label));
}

/** Which groupings make sense for this list: Theme only once a coin has a theme. */
export const groupChoices = (items: WatchItem[]) => GROUP_BYS.filter((g) => g.k !== 'theme' || items.some((it) => it.themes?.length));
