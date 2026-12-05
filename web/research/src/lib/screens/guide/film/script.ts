/**
 * The Guide film's script: seven chapters on one timeline in seconds, each with its caption beats. The engine draws
 * the scene from the time alone (engine.ts), the player shows the beat under the playhead as the caption, and the
 * transcript and the storyboard print the same words, so the film, its captions and its still version never differ.
 * Facts follow the mandate: core/internal/feeds, core/internal/gate, worker/worker/scout.py and pipeline.py,
 * core/internal/scoring, the Home queue, the paper portfolio, the budget tiers and core/internal/api/kill.go.
 */
export type Beat = { at: number; text: string };
export type Chapter = { id: string; n: number; title: string; start: number; end: number; beats: Beat[]; term: string };

export const chapters: Chapter[] = [
  { id: 'listed', n: 1, title: 'A coin is listed', start: 0, end: 10, term: 'data-source', beats: [
    { at: 0, text: 'Sites such as DexScreener, CoinGecko and GeckoTerminal list new coins, {feeds}.' },
    { at: 4.5, text: 'Most are noise. Each idea gets its labels and a line on why it was found. We follow this one.' },
  ] },
  { id: 'checks', n: 2, title: 'Safety checks and the initial screen', start: 10, end: 22, term: 'safety-checks', beats: [
    { at: 10, text: 'First, sixteen automatic safety checks. They cost nothing.' },
    { at: 13.5, text: 'Too little money in its pools, too few holders, a contract that can be rigged: it stops here.' },
    { at: 17.5, text: 'Survivors get an initial screen: one low cost AI rates each one and writes a line on why it could matter.' },
  ] },
  { id: 'deep', n: 3, title: 'Your approval, then the deep dive', start: 22, end: 35, term: 'deep-dive', beats: [
    { at: 22, text: 'An idea rated high waits at the approvals post for your yes. Then the deep dive: usually {typical}, never more than {cap}.' },
    { at: 25, text: 'Four AI analysts dig in at once, and every claim needs a source.' },
    { at: 29, text: 'A devil\'s advocate attacks their claims. Some hold up, some do not.' },
    { at: 32.5, text: 'A final review weighs everything and writes the report.' },
  ] },
  { id: 'rating', n: 4, title: 'The rating', start: 35, end: 45, term: 'evidence-strength', beats: [
    { at: 35, text: 'The evidence is scored out of 100. Low evidence strength means little evidence, not a bad coin.' },
    { at: 40, text: 'The report also gives its confidence that the call comes true: medium, 60% here.' },
  ] },
  { id: 'you', n: 5, title: 'Your action items', start: 45, end: 55, term: 'action-items', beats: [
    { at: 45, text: 'Then the report lands on your desk, on Home and on the Verdict page.' },
    { at: 49, text: 'Add to watchlist, Reject or Not now. The desk never makes this choice for you.' },
  ] },
  { id: 'kept', n: 6, title: 'Watching and the paper portfolio', start: 55, end: 66, term: 'paper-trading', beats: [
    { at: 55, text: 'Watched coins join your lists. A thesis is written for each, and checked every night.' },
    { at: 60, text: 'Practice trades go in the paper portfolio. No real money moves.' },
  ] },
  { id: 'rails', n: 7, title: 'The guard rails', start: 66, end: 80, term: 'stop-everything', beats: [
    { at: 66, text: 'Every AI call counts against a daily budget, each AI step has its own share, and the bill is checked.' },
    { at: 70.5, text: 'An AI service that keeps failing is paused on its own, and a backup takes over.' },
    { at: 75, text: 'And Stop everything halts the research at once. Nothing spent is lost.' },
  ] },
];

export const LENGTH = chapters[chapters.length - 1].end;
export const chapterAt = (t: number) => chapters.find((c) => t >= c.start && t < c.end) ?? chapters[chapters.length - 1];
export const beatAt = (t: number) => { const c = chapterAt(t); return [...c.beats].reverse().find((b) => t >= b.at) ?? c.beats[0]; };
export const clock = (s: number) => `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, '0')}`;
