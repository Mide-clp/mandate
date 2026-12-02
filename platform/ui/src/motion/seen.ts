/**
 * The one first-sight trigger behind every scroll entrance (reveal.ts, rise.ts, screens/detail/rise.ts). Content is
 * visible by default and the entrance is only an enhancement (13 Oct 2026: a lower page stayed blank when the observer
 * never fired, on a busy machine, in a background tab, for a block taller than its threshold allowed, in print and in
 * find-in-page). So nothing below the fold is ever hidden while it waits:
 *
 * - 'mount': a node already in view when it mounts enters at once, before the first paint;
 * - 'scroll': a node out of view stays fully drawn, and its entrance starts just before its first pixel arrives
 *   (threshold 0 with the root grown 10 percent downward, so a block of any height qualifies and the entrance begins
 *   from its hidden keyframe while still off screen);
 * - 'jump': a node that is already well inside the viewport when the observer reports (an anchor link, the End key,
 *   an observer that ran late) was seen drawn, so its entrance is finished at once rather than blinking it out;
 * - if the observer has not delivered its first report within FALLBACK_MS the node is left as it is, drawn;
 * - before printing every running entrance is finished.
 */
export const FALLBACK_MS = 1500;
export type Sight = 'mount' | 'scroll' | 'jump';

/** Finish every CSS or script animation under node (an infinite loop cannot finish and is left running). */
export const finishUnder = (node: Element) => {
  for (const a of node.getAnimations({ subtree: true })) { try { a.finish(); } catch { /* infinite */ } }
};

let printHooked = false;
const finishAll = () => { for (const el of document.querySelectorAll('[data-reveal], [data-rise], [data-seen]')) finishUnder(el); };

const visiblePx = (r: DOMRect) => Math.min(r.bottom, window.innerHeight) - Math.max(r.top, 0);
export const inView = (node: Element) => {
  const r = node.getBoundingClientRect();
  return (r.width > 0 || r.height > 0) && visiblePx(r) > 0;
};

/** Calls enter once, when node is first seen; returns the cleanup. Never hides anything itself. */
export function onFirstSight(node: HTMLElement, enter: (how: Sight) => void): () => void {
  if (!printHooked) { printHooked = true; window.addEventListener('beforeprint', finishAll); }
  if (inView(node)) { enter('mount'); return () => {}; }
  let reported = false;
  const io = new IntersectionObserver((entries) => {
    reported = true;
    const hit = entries.find((e) => e.isIntersecting);
    if (!hit) return;
    io.disconnect();
    clearTimeout(t);
    enter(visiblePx(hit.boundingClientRect) > Math.min(96, window.innerHeight * 0.15) ? 'jump' : 'scroll');
  }, { threshold: 0, rootMargin: '0px 0px 10% 0px' });
  const t = setTimeout(() => { if (!reported && document.visibilityState === 'visible') io.disconnect(); }, FALLBACK_MS);
  io.observe(node);
  return () => { io.disconnect(); clearTimeout(t); };
}
