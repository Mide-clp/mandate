/**
 * Safety words (component-plain-language): one sentence per check, the overall word and the footer, built from the
 * core's facts so the block only places them. No dashes; negatives never occur (every figure here is a count or a
 * dollar amount).
 */
import type { SafetyReport, SafetyCheck, SafetyLevel } from './api';

const usd = (v: number) => {
  const a = Math.abs(v);
  if (a >= 1e9) return `$${(v / 1e9).toFixed(1)}B`;
  if (a >= 1e6) return `$${(v / 1e6).toFixed(1)}M`;
  if (a >= 1e3) return `$${Math.round(v / 1e3)}K`;
  return `$${Math.round(v)}`;
};
const short = (a: string) => (a.length > 12 ? `${a.slice(0, 4)}...${a.slice(-4)}` : a);
const pct = (v: number) => `${Math.round(v * 100)}%`;
const EXT: Record<string, string> = {
  transferFeeConfig: 'takes a fee on every transfer', transferHook: 'runs its own code on every transfer', permanentDelegate: 'lets one wallet move anyone\'s coins',
  nonTransferable: 'cannot be sent on', defaultAccountState: 'freezes new holders by default',
};

/** The overall word, its glyph and its tone (colour is only ever the second cue). */
export const OVERALL: Record<SafetyLevel, { word: string; glyph: 'shield-check' | 'triangle-alert' | 'shield-x' | 'circle-help'; tone: 'ok' | 'warning' | 'danger' | 'muted' }> = {
  ok: { word: 'Looks clean', glyph: 'shield-check', tone: 'ok' },
  watch: { word: 'Worth a closer look', glyph: 'triangle-alert', tone: 'warning' },
  risk: { word: 'Red flags', glyph: 'shield-x', tone: 'danger' },
  unknown: { word: 'Not checked', glyph: 'circle-help', tone: 'muted' },
};

/** One plain sentence per check, in the order the core sent them. */
export function line(c: SafetyCheck, r: SafetyReport): string {
  const v = c.value;
  switch (c.key) {
    case 'mint_authority': return c.level === 'ok' ? 'No one can make more of it.' : `One wallet can still make more of it (${short(String(v))}).`;
    case 'freeze_authority': return c.level === 'ok' ? 'No one can freeze holders\' coins.' : `One wallet can freeze holders' coins (${short(String(v))}).`;
    case 'extensions': {
      const bad = (Array.isArray(v) ? v : []) as string[];
      return bad.length ? `Its token program ${bad.map((e) => EXT[e] ?? e).join(' and ')}.` : 'Its newer token program adds nothing risky.';
    }
    case 'top10_share': {
      const s = typeof v === 'number' ? v : 0;
      return `The 10 largest wallets hold ${pct(s)}${c.level === 'ok' ? '' : `; above ${pct(c.limit ?? 0.3)} is a lot`}. Pools count as wallets here.`;
    }
    case 'holders': {
      if (c.level === 'unknown' || !r.holders) return 'Holders were not counted; that needs the Helius key.';
      const n = r.holders.count.toLocaleString('en-US');
      return r.holders.at_least ? `At least ${n} holders.` : `${n} holder${r.holders.count === 1 ? '' : 's'}${c.level === 'ok' ? '' : `, fewer than the ${(c.limit ?? 500).toLocaleString('en-US')} the rules want`}.`;
    }
    case 'liquidity': {
      const l = typeof v === 'number' ? v : 0;
      if (!l) return 'No trading pool was found, so it may not be sellable.';
      return `${usd(l)} in its pools${c.level === 'ok' ? '.' : '; a sale moves the price a lot.'}`;
    }
    case 'volume_24h': return `${usd(typeof v === 'number' ? v : 0)} traded in the last day${c.level === 'ok' ? '.' : '; thin trading.'}`;
    default: return c.key;
  }
}

/** The figures row under the lines: market cap and price, when the market answered. */
export function marketLine(r: SafetyReport): string | null {
  if (!r.market) return null;
  return `Market cap ${usd(r.market.market_cap_usd)} · ${r.market.pairs} pool${r.market.pairs === 1 ? '' : 's'} on DexScreener`;
}

const hhmm = (iso: string) => { const d = new Date(iso); return `${String(d.getUTCHours()).padStart(2, '0')}:${String(d.getUTCMinutes()).padStart(2, '0')} UTC`; };
const NAME: Record<string, string> = { mint: 'the mint', top10: 'the largest wallets', holders: 'the holder count', market: 'the market', check: 'the check' };

/** The footer: when, from where, and what could not be read. */
export function footer(r: SafetyReport): string {
  const from = r.sources.some((s) => s.includes('helius')) ? 'Helius and DexScreener' : 'Solana and DexScreener';
  const miss = Object.keys(r.errors ?? {});
  return `Checked ${hhmm(r.checked_at)} from ${from}.${miss.length ? ` Could not read ${miss.map((k) => NAME[k] ?? k).join(', ')} this time.` : ''}`;
}
