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
  largest_position_share: 'No token too big',
  runway_months: 'Runway',
  stable_share: 'Enough in stablecoins',
  days_to_exit: 'Can sell within a week',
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
    .replace(/\bVault\b/g, 'Treasury')
    // written where the web cannot reach (core/internal/filing, the worker's recorded gaps): the term list's words
    .replace(/^Proposal \d+ was not filed: Filing is off\.?/, 'The fix was not proposed: proposing is switched off in Controls.')
    .replace(/^Not filed\. Filing is off\.?/, 'Not proposed. Proposing is switched off in Controls.')
    .replace(/\b[Ff]iling is off\.?/g, 'proposing is switched off in Controls.')
    .replace(/^Proposal \d+ was not filed:\s*/, 'The fix was not proposed: ')
    .replace(/^The agent filed proposal \d+ in Squads\.?/, 'The agent proposed the fix in Squads.')
    .replace(/^Proposal \d+ passed its checks but was not filed:\s*/, 'The fix passed its safety checks but was not proposed: ')
    .replace(/^Proposal \d+ is filed in Squads as transaction \d+ and waits for the signers\./, 'The agent proposed the fix in Squads. It waits for the signers.')
    .replace(/^Proposal \d+ is approved by (\d+) signers and waits to be executed\./, 'The fix is approved by $1 signers and waits to be carried out.')
    .replace(/^Proposal \d+ was executed by the signers\./, 'The signers carried out the fix.')
    .replace(/^Proposal \d+ was (\w+) by the signers in Squads\./, 'The signers $1 the fix in Squads.')
    .replace(/^Proposal \d+ expired without enough votes; Mandate stopped tracking it\./, 'The fix expired without enough signatures.')
    .replace(/^After proposal \d+ was executed the policy was checked again\./, 'After the fix was carried out, Mandate checked your rules again.')
    .replace(/^Proposal \d+ was cancelled in Mandate by ([^.]+)\. Nothing was sent to Squads; it stays there until the signers act on it\./, 'The fix was cancelled in Mandate by $1. It stays in Squads until the signers act on it.')
    .replace(/\bThe market analyst\b/g, 'The Market checker')
    .replace(/\bThe token analyst\b/g, 'The Token checker')
    .replace(/\bThe memo writer\b/g, 'The Note writer')
    .replace(/\bThe challenger did not finish, so no claim was tested\./g, 'The Doubter did not finish, so no finding was tested.');

/** The eleven steps a problem passes through (the core's stations), in plain words. */
export const STEPS: { id: string; name: string; mark?: string; says: string; could: string[]; couldnt: string[]; see: 'home' | 'case' | 'proposal' }[] = [
  { id: 'written', name: 'Rules in force', says: 'The team put its rules in force. From then on Mandate checks each one every hour.', could: ['Read the treasury and prices'], couldnt: ['Change a rule'], see: 'home' },
  { id: 'checked', name: 'Checked', says: 'Mandate read the treasury and prices and tested every rule against its limit.', could: ['Read the treasury and prices'], couldnt: ['Act on one check'], see: 'home' },
  { id: 'tripping', name: 'Outside its limit', mark: 'Found', says: 'A check found the rule outside its limit. One check is not enough. It takes 3 in a row to count as broken.', could: ['Count the checks'], couldnt: ['Act on one check'], see: 'home' },
  { id: 'breached', name: 'Broken 3 checks in a row', says: 'The rule was outside its limit on 3 checks in a row. It is now marked broken, and every member gets a message.', could: ['Mark the rule broken', 'Tell every member'], couldnt: ['Change the limit'], see: 'home' },
  { id: 'investigated', name: 'Looked into', mark: 'Looked into', says: "Mandate looked at the token's price, how easily it can be sold and who holds it. It also tested whether doing nothing would be better.", could: ['Read CoinGecko and Solana'], couldnt: ['Use a figure it did not keep'], see: 'case' },
  { id: 'sized', name: 'Fix worked out', says: 'Mandate worked out the possible sales. The agent picked one, or doing nothing, within the limits you set in Controls.', could: ['Pick a size, or propose nothing'], couldnt: ['Sell more than its limits allow'], see: 'case' },
  { id: 'guarded', name: 'Safety checks', says: 'Just before proposing, Mandate checked four things again. The rule is still broken. The two prices agree. The sale is within your limits. The sale does only what it says.', could: ['Run the 4 safety checks'], couldnt: ['Propose with a check failing'], see: 'proposal' },
  { id: 'proposed', name: 'The agent proposes the fix', mark: 'Fix waiting', says: 'The agent put the fix in Squads. Mandate only ever proposes; a person approves in Squads.', could: ['Propose one fix in Squads'], couldnt: ['Sign it', 'Move any money'], see: 'proposal' },
  { id: 'signed', name: 'Signed', mark: 'Signed', says: 'Enough signers approved in Squads, each with their own wallet.', could: ['Read the signatures from Solana'], couldnt: ['Sign', 'Hurry a signer'], see: 'proposal' },
  { id: 'executed', name: 'Carried out', says: 'A signer carried out the fix in Squads. The sale went through.', could: ['Read the result from Solana'], couldnt: ['Carry it out itself'], see: 'proposal' },
  { id: 'checked_again', name: 'Back within limit', mark: 'Back within limit', says: 'The next check tested the rule again. It is inside its limit, so the problem is closed.', could: ['Check the rule again'], couldnt: ['Judge its own fix'], see: 'home' }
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
  line: 'This part of Mandate opens here next. The line above is read from your team now.'
};

/** A signature slot (cross-check finding 7): an approval is a wallet signature, written as words, never drawn. */
export const SIG = {
  approved: 'Approved in Squads',
  at: (hhmm: string) => `at ${hhmm} UTC`,
  signedIn: 'Message signed, nothing moved',
  signedInLabel: 'Signed message',
  agent: 'Proposed. Cannot approve.',
  rejected: 'Rejected',
  waiting: 'Waiting for your signature in Squads',
  notYet: 'Not yet signed'
};

/** The phone's one sort control on Home's rules (cross-check finding 8). */
export const SORT_BY = 'Sort by';
