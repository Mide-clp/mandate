/**
 * Stage words: the one map from an asset's stage (the core's subjects.status) to the user's words
 * (component-plain-language). The lozenge, the tables, the detail pages and the Research desk all read it, so a
 * stage is called the same thing on every screen. The words are the desk's (18 Oct 2026): an idea, screened,
 * researched, on the watchlist, ready to buy, an open position (paper), closed; screened out by the rules, or passed by you.
 */
export const STAGES = ['candidate', 'scouted', 'researched', 'watchlist', 'promoted', 'position', 'exited'] as const;
export type Stage = (typeof STAGES)[number];

/** One asset's stage, as a lozenge or a group heading reads it. */
export const STAGE_WORD: Record<string, string> = {
  candidate: 'Idea', scouted: 'Screened', researched: 'Researched', watchlist: 'Watchlist', promoted: 'Ready to buy',
  position: 'Open position (paper)', exited: 'Closed', dropped: 'Screened out', vetoed: 'Passed',
};
/** Many assets at a stage, as the pipeline and the counts read it. */
export const STAGE_PLURAL: Record<string, string> = {
  candidate: 'Ideas', scouted: 'Screened', researched: 'Researched', watchlist: 'Watchlist', promoted: 'Ready to buy',
  position: 'Open positions', exited: 'Closed', dropped: 'Screened out', vetoed: 'Passed',
};
/** What each stage means, in one or two sentences (the Research desk's pipeline card). */
export const STAGE_HELP: Record<string, string> = {
  candidate: 'Spotted on a listing or a feed and passed the safety checks; waiting for its initial screen.',
  scouted: 'It passed its initial screen. The promising ones get a deep dive.',
  researched: 'A deep dive finished: the analysts argued the case and a final review rated its evidence strength.',
  watchlist: 'You added it to the watchlist. It stays until you pass on it or buy it on paper.',
  promoted: 'Ready to buy on paper once you say so.',
  position: 'Bought on paper as practice. No real money moves.',
  exited: 'Sold on paper; the gain or loss is banked.',
};

const cap = (s: string) => (s ? s[0].toUpperCase() + s.slice(1).replace(/_/g, ' ') : s);
export const stageWord = (s: string | null | undefined) => (s ? (STAGE_WORD[s] ?? cap(s)) : 'not known');
export const stagePlural = (s: string | null | undefined) => (s ? (STAGE_PLURAL[s] ?? cap(s)) : 'not known');
