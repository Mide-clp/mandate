// Changes to the designer's help copy (help.ts, ported from prototype/help.js) that PRODUCT-VOICE.md and product
// review 1 require. help.ts stays as ported; these apply on top when the help is set up, and this file is the list
// of designer-copy changes to send back to the designer.

/** Whole entries replaced, keyed as in help.ts ("label" or "page:label"). An empty text removes the mark. */
export const HELP_REPLACED: Record<string, string> = {};

/** Words in the designer's copy that the screens now say differently, applied to every help sentence in order:
 *  the screens call the agent's claims "findings" (review 1, row 53: "What it found"), and "where it comes from"
 *  replaces "stored answer" (term list). */
export const HELP_WORDS: [RegExp, string][] = [
  [/\bstored answers?\b/g, 'what the source said'],
  [/\ba stored source\b/g, 'a source Mandate kept'],
  [/\bclaims\b/g, 'findings'],
  [/\bclaim\b/g, 'finding']
];

export function voiced(key: string, text: string): string {
  if (key in HELP_REPLACED) return HELP_REPLACED[key];
  return HELP_WORDS.reduce((t, [re, to]) => t.replace(re, to), text);
}
