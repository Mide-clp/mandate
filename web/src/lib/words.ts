// Plain words for the core's code names: rule, treasury, problem, fix to sign.
import type { Line } from '$lib/types';

/** A rule's name. It is never a number or a section sign. */
export const ruleNames: Record<string, string> = {
  largest_position_share: 'No token too big',
  runway_months: 'Runway',
  stable_share: 'Enough in stablecoins',
  days_to_exit: 'Can sell within a week',
  authority_live: 'No one can mint or freeze',
  stable_peg_gap: 'Stablecoins hold their dollar'
};
export const ruleName = (l: Pick<Line, 'metric'> & { name?: string }) => l.name ?? ruleNames[l.metric] ?? 'This rule';

/** Some core sentences say "vault" and use section signs. The interface says "treasury" and uses rule names.
    Give the team's rules, so "§2" becomes that rule's name in quotes. */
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
    .replace(/^Not checked yet\.?$/, 'First check within the hour')
    .replace(/\bThe market analyst\b/g, 'The Market checker')
    .replace(/\bThe token analyst\b/g, 'The Token checker')
    .replace(/\bThe memo writer\b/g, 'The Note writer')
    .replace(/\bThe challenger did not finish, so no claim was tested\./g, 'The case against was not finished, so no finding was tested.');
