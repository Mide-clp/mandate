/**
 * What changed since your last visit (the asset page redesign, motion idea 8). The page keeps, per asset and in this
 * browser only, a fingerprint of what the note said (the verdict, the thesis state, the rating box figures, the newest
 * research) and when you last looked. On the next visit each part whose fingerprint moved is "new": it gets the
 * highlighter sweep (the --color-mark yellow drawn left to right, held, then faded to a margin dot), and the timeline
 * marks the entries newer than your last look. The memory is a convenience: storage that throws or is empty simply
 * means nothing is marked. The fingerprint is written a moment after the page settles, so a quick reload still shows
 * what was new.
 */
import { motion } from '#lib/motion.svelte';
import { onFirstSight } from '#lib/motion/seen';

const KEY = (id: string) => `mandate.asset.seen.${id}`;
export type Seen = { at: string; parts: Record<string, string> };

export function readSeen(id: string): Seen | null {
  try { const raw = localStorage.getItem(KEY(id)); return raw ? (JSON.parse(raw) as Seen) : null; } catch { return null; }
}
export function writeSeen(id: string, parts: Record<string, string>) {
  try { localStorage.setItem(KEY(id), JSON.stringify({ at: new Date().toISOString(), parts })); } catch { /* storage off: nothing is remembered */ }
}
/** The keys whose fingerprint differs from the last visit; none on a first visit (nothing to compare with). */
export function changedKeys(before: Seen | null, now: Record<string, string>): string[] {
  if (!before) return [];
  return Object.keys(now).filter((k) => now[k] && before.parts[k] !== undefined && before.parts[k] !== now[k]);
}

/**
 * The highlighter sweep on an element that is new since the last visit: once it is first seen, a yellow mark (its
 * ::before, styled with [data-new] in AssetHeader) draws under it from the left, holds, then fades, 1.6 s in all,
 * leaving the element's margin dot (its ::after). Under reduced motion only the dot shows.
 */
export const sweep = (on: boolean) => (node: HTMLElement) => {
  if (!on || motion.reduced || typeof IntersectionObserver === 'undefined') return;
  return onFirstSight(node, () => {
    node.animate([
      { transform: 'scaleX(0)', opacity: 1 },
      { transform: 'scaleX(1)', opacity: 1, offset: 0.4 },
      { transform: 'scaleX(1)', opacity: 1, offset: 0.75 },
      { transform: 'scaleX(1)', opacity: 0 },
    ], { duration: 1600, delay: 400, easing: 'cubic-bezier(0.22, 1, 0.36, 1)', pseudoElement: '::before' });
  });
};
