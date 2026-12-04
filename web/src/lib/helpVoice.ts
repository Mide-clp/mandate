// Changes to the designer's help copy (help.ts, ported from prototype/help.js) that PRODUCT-VOICE.md, product
// review 1 and the plain-words copy deck (4 Dec 2026) require. help.ts stays as ported; these apply on top when the help is set up, and this file is the list
// of designer-copy changes to send back to the designer.

/** Whole entries replaced, keyed as in help.ts ("label" or "page:label", * matching live figures). An empty text
 *  removes the mark. A key help.ts does not have adds a mark for a label the screens now show. */
export const HELP_REPLACED: Record<string, string> = {
  // plain words, everywhere: "posted" is "proposed"
  'Failed a check': '',
  'controls:* proposed today': 'How many fixes the agent has proposed since 00:00 UTC.',
  "controls:Agent's key": 'The key the agent uses to propose fixes in Squads.',
  // plain words 1, front door
  'index:Good': 'Nothing to change here.',
  'index:Needs work': 'This part is weaker than Mandate suggests. Open it to see why and what to do.',
  'index:Sample check-up: *': 'A finished check-up of the example team, so you can see the answer before pasting your own.',
  'index:After the check-up: have Mandate check every hour': 'Four steps to have Mandate check your treasury every hour. None of them moves money.',
  'index:What the agent can and cannot do': 'The agent can look at your treasury and suggest a fix. It can never sign, move money or change your rules.',
  'index:Can': '',
  'index:Never': 'Mandate is built so the agent cannot do this, whatever its AI writes.',
  // "today" is off the term list (and wrong on sample data): the spend and the timeline say since 00:00 UTC
  'mandate:What Mandate did': 'Everything the agent checked, wrote or proposed since 00:00 UTC, newest first.',
  'controls:Spent since 00:00 UTC': "What the agent's AI work has cost since 00:00 UTC, against your daily limit. It starts again from $0 at 00:00 UTC.",
  // operator rule (34dabb7): never claim the key is allowed to propose only; Mandate only ever proposes
  'Who can sign': 'The people who can approve fixes in your Squads treasury, and the agent. Mandate only ever proposes; a person approves.',
  'controls:May do': "What Squads lets the agent's key do. Whatever Squads allows, Mandate only ever proposes with it."
};

/** Words in the designer's copy that the screens now say differently, applied to every help sentence in order:
 *  the screens call the agent's claims "findings" (review 1, row 53: "What it found"), and "where it comes from"
 *  replaces "stored answer" (term list). */
export const HELP_WORDS: [RegExp, string][] = [
  [/\bstored answers?\b/g, 'what the source said'],
  [/\ba stored source\b/g, 'a source Mandate kept'],
  [/\bclaims\b/g, 'findings'],
  [/\bclaim\b/g, 'finding']
];

/** Glossary entries replaced, keyed by the term in help.ts. null removes the entry. */
export const GLOSSARY_REPLACED: Record<string, { term: string; def: string } | null> = {};

export function voiced(key: string, text: string): string {
  if (key in HELP_REPLACED) return HELP_REPLACED[key];
  return HELP_WORDS.reduce((t, [re, to]) => t.replace(re, to), text);
}
