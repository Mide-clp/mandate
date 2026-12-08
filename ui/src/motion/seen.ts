/**
 * The one first-view trigger for all scroll entrances (reveal.ts, rise.ts, screens/detail/rise.ts).
 * Content is visible by default. The entrance is only an enhancement.
 * A lower page can stay blank if the observer never fires. This can occur on a busy machine, in a background tab,
 * for a block that is taller than its threshold allows, in print and in find-in-page.
 * Thus nothing below the fold is hidden while it waits:
 *
 * - 'mount': a node that is already in view at mount enters at once, before the first paint.
 * - 'scroll': a node out of view stays fully drawn. Its entrance starts immediately before its first pixel arrives.
 *   The threshold is 0, with the root 10 percent larger downward. Thus a block of any height qualifies, and the
 *   entrance starts from its hidden keyframe while it is still off screen.
 * - 'jump': a node that is already well inside the viewport when the observer reports was seen drawn.
 *   Examples: an anchor link, the End key, an observer that ran late. Its entrance finishes at once, so it does not blink out.
 * - If the observer does not give its first report within FALLBACK_MS, the node stays as it is, drawn.
 * - Before print, each running entrance finishes.
 */
export const FALLBACK_MS = 1500;
export type Sight = 'mount' | 'scroll' | 'jump';

/** Finishes each CSS or script animation below node. An infinite loop cannot finish, so it continues to run. */
export const finishUnder = (node: Element) => {
  for (const a of node.getAnimations({ subtree: true })) { try { a.finish(); } catch { /* Infinite: cannot finish. */ } }
};

let printHooked = false;
const finishAll = () => { for (const el of document.querySelectorAll('[data-reveal], [data-rise], [data-seen]')) finishUnder(el); };

const visiblePx = (r: DOMRect) => Math.min(r.bottom, window.innerHeight) - Math.max(r.top, 0);
export const inView = (node: Element) => {
  const r = node.getBoundingClientRect();
  return (r.width > 0 || r.height > 0) && visiblePx(r) > 0;
};

/** Calls enter one time, when node is first seen, and returns the cleanup. It never hides anything itself. */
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
