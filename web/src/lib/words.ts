// Plain words for what the core names in code. The design's names: rule, treasury, problem, fix to sign.
import type { Line } from '$lib/types';

/** What a broken rule means, in a few words: "too much in one token". */
export const problemOf: Record<string, string> = {
  largest_position_share: 'too much in one token',
  runway_months: 'runway too short',
  stable_share: 'too little in stablecoins',
  days_to_exit: 'too slow to sell',
  authority_live: 'a token someone can still mint or freeze',
  stable_peg_gap: 'a stablecoin off its dollar'
};

export const problemWords = (l: Pick<Line, 'metric'>) => problemOf[l.metric] ?? 'a rule is outside its limit';

/** A rule's name, as the design names rules: never a number or a section sign. */
export const ruleNames: Record<string, string> = {
  largest_position_share: 'One token too big',
  runway_months: 'Runway',
  stable_share: 'Enough in stablecoins',
  days_to_exit: 'Can sell without moving the price',
  authority_live: 'No one can mint or freeze',
  stable_peg_gap: 'Stablecoins hold their dollar'
};
export const ruleName = (l: Pick<Line, 'metric'> & { name?: string }) => l.name ?? ruleNames[l.metric] ?? 'This rule';

/** A problem is named by its rule: "Too much in one token (JUP)". */
export const problemTitle = (l: Pick<Line, 'metric'>, symbol?: string | null) => {
  const w = problemWords(l);
  return w.charAt(0).toUpperCase() + w.slice(1) + (symbol ? ` (${symbol})` : '');
};

/** The core's sentences still say vault and use section signs in places; the interface says treasury and names
    rules. Pass the team's rules so "§2" becomes that rule's name in quotes. */
export const plain = (s: string | null | undefined, lines: Pick<Line, 'number' | 'metric'>[] = []) =>
  (s ?? '')
    .replace(/§\s?(\d+)/g, (_, n) => {
      const l = lines.find((x) => x.number === Number(n));
      return l ? `"${ruleName(l)}"` : 'this rule';
    })
    .replace(/\bceiling\b/g, 'limit')
    .replace(/\bfloor\b/g, 'limit')
    .replace(/\bthe vault's\b/gi, "the treasury's")
    .replace(/\bvault\b/g, 'treasury')
    .replace(/\bVault\b/g, 'Treasury');

/** The eleven steps a problem passes through (the core's stations), in plain words. */
export const STEPS: { id: string; name: string; mark?: string; says: string; could: string[]; couldnt: string[]; see: 'home' | 'case' | 'proposal' }[] = [
  { id: 'written', name: 'Rule in force', says: 'The team put its rules in force. From then on the agent checks each one on a schedule.', could: ['Read the treasury and prices'], couldnt: ['Change a rule'], see: 'home' },
  { id: 'checked', name: 'Checked', says: 'Code read the treasury and prices and checked every rule against its limit.', could: ['Read the treasury and prices'], couldnt: ['Act on a reading'], see: 'home' },
  { id: 'tripping', name: 'Over the limit', mark: 'Found', says: 'A check found the rule outside its limit. One reading is not enough: the rule asks for several in a row.', could: ['Count the readings'], couldnt: ['Act on one reading'], see: 'home' },
  { id: 'breached', name: 'Confirmed', says: 'The rule read outside its limit on enough checks in a row, so it is marked broken and every member gets a message.', could: ['Mark the rule broken', 'Tell every member'], couldnt: ['Change the limit'], see: 'home' },
  { id: 'investigated', name: 'Looked into', mark: 'Looked into', says: 'AI analysts read prices, trading and the token itself. Each claim is tied to a figure Mandate stored, and a third AI argues against acting.', could: ['Read CoinGecko and Solana'], couldnt: ['Use a figure it did not store'], see: 'case' },
  { id: 'sized', name: 'Fix sized', says: 'Code worked out the possible sales, including doing nothing. The agent chose one inside the caps.', could: ['Pick a size, or decline'], couldnt: ['Sell more than the caps allow'], see: 'case' },
  { id: 'guarded', name: 'Safety checks', says: 'Before filing, code re-read everything: still outside the limit, prices agree, inside the caps, and the trade does only what it says.', could: ['Run the 4 checks'], couldnt: ['File with a check failing'], see: 'proposal' },
  { id: 'proposed', name: 'Fix proposed', mark: 'Fix proposed', says: 'The agent filed the fix in Squads with a key that can only propose. It cannot sign it.', could: ['File one fix in Squads'], couldnt: ['Sign it', 'Move any money'], see: 'proposal' },
  { id: 'signed', name: 'Signed', mark: 'Signed', says: 'Enough signers approved in Squads, each with their own wallet.', could: ['Read the signatures from the chain'], couldnt: ['Sign', 'Hurry a signer'], see: 'proposal' },
  { id: 'executed', name: 'Done', says: 'A signer carried out the fix in Squads. The sale went through.', could: ['Read the result from the chain'], couldnt: ['Carry it out itself'], see: 'proposal' },
  { id: 'checked_again', name: 'Back within limit', mark: 'Back within limit', says: 'The next check read the rule again. Inside its limit, the problem is closed.', could: ['Check the rule again'], couldnt: ['Grade its own advice'], see: 'home' }
];

/** A rule's state as a Word kind: Holds, Broken, Could not check, or outside but not yet broken. */
export const lineKind = (l: Pick<Line, 'state'>) => (l.state === 'holding' ? 'holds' : l.state === 'breached' ? 'breach' : l.state === 'tripping' ? 'tripping' : 'unchecked');

/** The limit of a rule in its unit: "40%", "9 months". */
export const limitText = (l: Pick<Line, 'threshold' | 'unit'>) => valueText(l.threshold, l.unit);
export const valueText = (v: number | null | undefined, unit: string, digits = 1) => {
  if (v == null) return '';
  if (unit === 'share') return (v * 100).toFixed(v * 100 === Math.round(v * 100) ? 0 : digits) + '%';
  if (unit === 'count') return String(Math.round(v));
  const n = Number.isInteger(v) ? String(v) : v.toFixed(digits);
  return unit ? `${n} ${unit === 'months' && v === 1 ? 'month' : unit === 'days' && v === 1 ? 'day' : unit}` : n;
};

/** The plain state a screen shows until its body is built. */
export const soon = {
  title: 'Coming soon',
  line: 'This part of Mandate is not built yet. The line above is read from your team now.'
};
