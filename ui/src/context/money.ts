/** Money words for the charts and cards. An app with its own units (SOL) gives formatted strings or its own formatter as a prop. */
/**
 * The one money formatter. It works on the decimal digit string, never on a float.
 * Three decimals below $1, two at $1 or more. ROUND_HALF_UP on the string.
 * A known zero prints $0.000. A value above 0 that rounds to zero prints <$0.001.
 * formatUsd("0.02750000") is "$0.028". formatUsd("4.92000000") is "$4.92".
 */

/** Normalizes a number or decimal string to [sign, integer digits, fraction digits]. Returns null when it is not a figure. */
function parts(v: number | string): [string, string, string] | null {
  const s = typeof v === 'number' ? (Number.isFinite(v) ? v.toFixed(8) : '') : String(v).trim();
  const m = /^(-?)(\d*)(?:\.(\d*))?$/.exec(s);
  if (!m || (m[2] === '' && (m[3] ?? '') === '')) return null;
  return [m[1], m[2].replace(/^0+(?=\d)/, '') || '0', m[3] ?? ''];
}

/** Rounds the digit string half up to `places` fraction digits. */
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
  // A value below one dollar that rounds up to 1.000 prints in the form for $1 or more.
  if (!atLeastOne && i !== '0') return `${sign ? '-' : ''}$${i}.${f.slice(0, 2)}`;
  return `${sign ? '-' : ''}$${i}.${f}`;
}

/** The eight-digit audit form for tooltips. It pads or truncates the fraction. It never rounds. */
export function usd8(v: number | string | null | undefined): string {
  if (v === null || v === undefined) return 'n/a';
  const p = parts(v);
  if (!p) return 'n/a';
  return `${p[0] ? '-' : ''}$${p[1]}.${(p[2] + '00000000').slice(0, 8)}`;
}

/**
 * An expected cost (an estimate, the figure of a confirm), in the sign-off and stage words.
 * It uses the same rule as ledger.EstimateUSD in the core: two decimals, three only below a cent ("$1.27", "$0.13", "$0.004").
 * Below a twentieth of a cent, it uses the first significant digit ("$0.0003").
 * Thus a small estimate says how small it is, not "under $0.001".
 * Zero prints "$0.00". Returns null when there is no figure, so the caller can say why.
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

/** True when a string is already a formatted figure ("$0.610", "<$0.001"), not a raw decimal. */
export const isFormatted = (s: string) => /^<?\$/.test(s.trim());
