/** Money words shared by the charts and cards (platform/ui; copied from the research console's lib/money.ts). A console with its own units (SOL) passes formatted strings or its own formatter as a prop. */
/**
 * The one money formatter (cost ledger skill). Works on the decimal digit string, never on a float: three decimals
 * below $1, two at or above, ROUND_HALF_UP on the string; a known zero prints $0.000 and a value above 0 that rounds
 * to zero prints <$0.001. formatUsd("0.02750000") is "$0.028", formatUsd("4.92000000") is "$4.92".
 */

/** Normalise a number or decimal string to [sign, integer digits, fraction digits], or null when it is not a figure. */
function parts(v: number | string): [string, string, string] | null {
  const s = typeof v === 'number' ? (Number.isFinite(v) ? v.toFixed(8) : '') : String(v).trim();
  const m = /^(-?)(\d*)(?:\.(\d*))?$/.exec(s);
  if (!m || (m[2] === '' && (m[3] ?? '') === '')) return null;
  return [m[1], m[2].replace(/^0+(?=\d)/, '') || '0', m[3] ?? ''];
}

/** Round the digit string half up to `places` fraction digits. */
function roundHalfUp(int: string, frac: string, places: number): [string, string] {
  const padded = (frac + '0'.repeat(places + 1)).slice(0, places + 1);
  let digits = (int + padded.slice(0, places)).split('').map(Number);
  if (Number(padded[places]) >= 5) {
    let i = digits.length - 1;
    while (i >= 0) { if (digits[i] === 9) { digits[i] = 0; i--; } else { digits[i]++; break; } }
    if (i < 0) digits = [1, ...digits];
  }
  const all = digits.join('');
  const cut = all.length - places;
  return [all.slice(0, cut) || '0', all.slice(cut)];
}

export function formatUsd(v: number | string | null | undefined): string {
  if (v === null || v === undefined) return 'n/a';
  const p = parts(v);
  if (!p) return 'n/a';
  const [sign, int, frac] = p;
  if (/^0*$/.test(int) && /^0*$/.test(frac)) return '$0.000';
  const atLeastOne = int !== '0';
  const [i, f] = roundHalfUp(int, frac, atLeastOne ? 2 : 3);
  if (!atLeastOne && i === '0' && /^0*$/.test(f)) return '<$0.001';
  // A sub-dollar value that rounds up to 1.000 prints in the at-or-above form.
  if (!atLeastOne && i !== '0') return `${sign ? '-' : ''}$${i}.${f.slice(0, 2)}`;
  return `${sign ? '-' : ''}$${i}.${f}`;
}

/** The eight-digit audit form for tooltips: pad or truncate the fraction, never round (tooltips skill). */
export function usd8(v: number | string | null | undefined): string {
  if (v === null || v === undefined) return 'n/a';
  const p = parts(v);
  if (!p) return 'n/a';
  return `${p[0] ? '-' : ''}$${p[1]}.${(p[2] + '00000000').slice(0, 8)}`;
}

/**
 * An expected cost (an estimate, a confirm's figure) in the sign-off and stage words, the same rule as the core's
 * ledger.EstimateUSD: two decimals, three only under a cent ("$1.27", "$0.13", "$0.004"), and under a twentieth of a
 * cent the first significant digit ("$0.0003"), so a small estimate says how small instead of "under $0.001". Zero
 * prints "$0.00"; null when there is no figure, for the caller to say why.
 */
export function estimateUsd(v: number | string | null | undefined): string | null {
  if (v === null || v === undefined || v === '') return null;
  const n = typeof v === 'number' ? v : Number(v);
  if (!Number.isFinite(n)) return null;
  if (n <= 0) return '$0.00';
  if (n < 0.0005) {
    let places = 4;
    while (places < 8 && Number(n.toFixed(places)) === 0) places++;
    return Number(n.toFixed(places)) === 0 ? '$0.00000001' : `$${n.toFixed(places)}`;
  }
  if (n < 0.01 && n.toFixed(3) !== '0.010') return `$${n.toFixed(3)}`;
  return `$${n.toFixed(2)}`;
}

/** True when a string is already a formatted figure ("$0.610", "<$0.001") rather than a raw decimal. */
export const isFormatted = (s: string) => /^<?\$/.test(s.trim());
