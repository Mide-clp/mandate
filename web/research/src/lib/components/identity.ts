/**
 * An asset's identity as GET /api/subjects/{id}/identity serves it (core/internal/identity), and the words the
 * AssetIdentity block shows for it. Every URL here was checked by the core (http or https only); the block still
 * renders a link only when it starts with one of those, so nothing else ever becomes an href.
 */

export type IdentityLink = { kind: string; label: string; url: string; sources?: string[]; note?: string };
export type IdentityPair = { address: string; dex?: string; chain: string; liquidity_usd: number | null; seen_at: string | null; links: IdentityLink[] };
export type IdentityUnconfirmed = { address: string; chain: string; why: string; confidence?: number; liquidity_usd?: number; links: IdentityLink[] };
export type IdentityTwin = { subject_id: string; name: string; kind: string; chain: string; identifier: string };
export type IdentityWarning = { code: string; level: 'caution' | 'note'; text: string };
export type IdentityList = { list_id: string; list: string; owner: string; added_at: string; added_by: string; entry_price: number | null };
export type IdentityProvenance = {
  found_by: 'mandate' | 'you' | 'unknown'; feed?: string; feed_label?: string; feeds: string[]; first_seen: string | null; seen_count: number;
  listing_url?: string; created_at: string; lists: IdentityList[];
  first_price_usd: number | null; first_price_at: string | null; first_price_source?: string; first_liquidity_usd: number | null; first_liquidity_at: string | null;
  report_id?: string; report_at: string | null; deep_dive_id?: string; deep_dive_at: string | null; deep_dive_status?: string; last_researched: string | null;
};
export type AssetIdentity = {
  subject_id: string; kind: string; name: string; symbol: string; chain: string; chain_label: string; chain_known: boolean;
  address: string; address_source?: string; standard?: string; coingecko_id?: string; coinmarketcap_slug?: string; ticker?: string; exchange?: string; cik?: string; identifier?: string;
  pairs: IdentityPair[]; direct: IdentityLink[]; project: IdentityLink[]; unconfirmed: IdentityUnconfirmed[]; same_symbol: IdentityTwin[];
  provenance: IdentityProvenance; warnings: IdentityWarning[];
};

/** Only http and https ever become an href (the core already checked; this is the second net). */
export const safeHref = (u: string | undefined | null) => (u && /^https?:\/\/[^\s]+$/i.test(u) ? u : null);

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

/** 2 Oct 2026 (UTC): provenance dates carry the year, they are records. */
export function dateWord(iso: string | null | undefined): string {
  if (!iso) return 'not known';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return 'not known';
  return `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]} ${d.getUTCFullYear()}`;
}

/** A price: two decimals at or above $1, four significant figures below. */
export function priceWord(v: number | null | undefined): string {
  if (v === null || v === undefined || !Number.isFinite(v)) return 'not known';
  if (Math.abs(v) >= 1) return `$${v.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`;
  if (v === 0) return '$0.00';
  const n = Number(v.toPrecision(4));
  const digits = Math.max(0, -Math.floor(Math.log10(Math.abs(n))) + 3);
  return `$${n.toFixed(Math.min(12, digits)).replace(/(\.\d*?[1-9])0+$/, '$1')}`;
}

/** Pool money: $4.5M, $612K, $940. */
export function moneyShort(v: number | null | undefined): string {
  if (v === null || v === undefined || !Number.isFinite(v)) return 'not known';
  const a = Math.abs(v);
  if (a >= 1e9) return `$${(v / 1e9).toFixed(1)}B`;
  if (a >= 1e6) return `$${(v / 1e6).toFixed(1)}M`;
  if (a >= 1e3) return `$${Math.round(v / 1e3)}K`;
  return `$${Math.round(v)}`;
}

/** What the address is called on its chain. */
export function addressLabel(id: Pick<AssetIdentity, 'chain'>): string {
  return id.chain === 'solana' ? 'Mint address' : 'Contract address';
}

/** The kind of asset in a word. */
export function kindWord(kind: string): string {
  return ({ token: 'Token', coin: 'Coin', protocol: 'Protocol', stock: 'Stock', fx: 'Currency', cash: 'Cash' } as Record<string, string>)[kind] ?? 'Asset';
}

/** Where it came from, in one sentence. */
export function foundLine(p: IdentityProvenance): string {
  if (p.found_by === 'mandate' && p.first_seen) {
    const via = p.feed_label ? ` in ${p.feed_label}` : '';
    const more = p.feeds.length > 1 ? `, and later on ${p.feeds.length - 1} more feed${p.feeds.length > 2 ? 's' : ''}` : '';
    return `We found it on ${dateWord(p.first_seen)}${via}${more}.`;
  }
  const first = [...p.lists].sort((a, b) => Date.parse(a.added_at) - Date.parse(b.added_at))[0];
  if (p.found_by === 'mandate' && first) return `We put it on ${first.list} on ${dateWord(first.added_at)}.`;
  if (p.found_by === 'you' && first) return `You added it to ${first.list} on ${dateWord(first.added_at)}.`;
  return `No feed found it; it was recorded on ${dateWord(p.created_at)}.`;
}

/** How often the feeds saw it. */
export const seenWord = (n: number) => (n <= 0 ? '' : n === 1 ? 'seen once' : `seen ${n} times`);

/** A link's visible destination: the host and path, shortened. */
export function shownUrl(u: string): string {
  try {
    const x = new URL(u);
    const path = x.pathname === '/' ? '' : x.pathname.replace(/\/$/, '');
    const s = `${x.host.replace(/^www\./, '')}${path}`;
    return s.length > 48 ? `${s.slice(0, 47)}…` : s;
  } catch { return u; }
}

/** The headline warning count, for the block head. */
export function cautionCount(id: AssetIdentity): number {
  return id.warnings.filter((w) => w.level === 'caution').length;
}
