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

export const problemWords = (l: Line) => problemOf[l.metric] ?? 'a rule is outside its limit';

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
export const problemTitle = (l: Line, symbol?: string | null) => {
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

/** Help marks: one plain sentence per label, keyed by the label's text, per page and in common. The shape follows
 *  the prototype's help.js (the designer's copy file). Only the designer's sentences go here: the Guide's glossary
 *  (docs/GUIDE.md, "Words you will see") and the prototype's title text. A label with no sentence gets no mark;
 *  the missing ones are listed in API-GAPS under "Help copy needed". `term` links to the Guide's glossary word. */
export type HelpItem = string | { say: string; term?: string };
export const help: { ui: { about: string; glossary: string }; common: Record<string, HelpItem>; pages: Record<string, Record<string, HelpItem>> } = {
  ui: { about: 'About', glossary: 'In the glossary:' },
  common: {
    Rule: { say: 'One sentence your team agreed, with a limit, such as "No single token is more than 40% of the treasury."', term: 'Rule' },
    Holds: { say: 'What the last hourly check found for a rule. Could not check always says why.', term: 'Holds, Broken, Could not check' },
    Broken: { say: 'What the last hourly check found for a rule. Could not check always says why.', term: 'Holds, Broken, Could not check' },
    'Could not check': { say: 'What the last hourly check found for a rule. Could not check always says why.', term: 'Holds, Broken, Could not check' },
    Problem: { say: 'A rule outside its limit on 3 checks in a row. It goes Found, Looked into, Fix waiting, Signed, Back within limit.', term: 'Problem' },
    'Fix to sign': { say: 'A proposal the agent posted in your Squads treasury. Your signers sign it in Squads, not in Mandate.', term: 'Fix to sign' },
    "The agent's rounds": { say: 'A closer look over your whole treasury, a few times a day, on top of the hourly checks.', term: "The agent's rounds" },
    'Track record': { say: 'How past fixes did against doing nothing.', term: 'Track record' }
  },
  pages: {
    vault: {
      'Can sell before price moves 2%': 'How much can trade before the price moves 2%',
      'Can be minted by': 'Someone who can create more of this token',
      'Can be frozen by': 'Someone who can freeze this token in your treasury',
      Propose: 'Put a fix up for signing',
      Approve: 'Approve or reject a fix',
      Execute: 'Carry out a fix once enough have approved'
    },
    proposal: { Squads: "Squads: your team's shared wallet on Solana" }
  }
};
/** The page a route reads its help from, named like the prototype's pages. */
export function helpPage(routeId: string | null): string {
  const r = routeId ?? '/';
  if (r === '/') return 'index';
  if (r === '/t/[team]') return 'mandate';
  if (r.endsWith('/proposal')) return 'proposal';
  if (r.endsWith('/cases/[id]')) return 'case';
  return r.split('/').pop() ?? 'index';
}
