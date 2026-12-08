/**
 * The highlighter pass. A figure that changed gets a highlighter stroke below it.
 * The stroke draws from the left, holds, and is gone by 300 ms (keyframe `flash` on [data-flash="true"]::before in base.css).
 * It fires only when all these conditions are true:
 *   the rendered value is different from the last value;
 *   the element was on screen for 1 s;
 *   it did not flash in the last 1 s (coalesce: change only);
 *   the tab is visible;
 *   reduced motion is off.
 * The actions of the operator and the catch-up refetch of an app do not flash (ui.quietUntil).
 * For these, a caller gives `false` as the owner flag of the value, or does not use the action.
 * Usage: <span use:flashOnChange={value}>.
 */
import { motion } from './motion.svelte';
import { ui } from '../context/ui.svelte';

export function flashOnChange(node: HTMLElement, value: unknown) {
  const mounted = performance.now();
  let prev = JSON.stringify(value ?? null);
  let last = -Infinity;
  const end = (e: AnimationEvent) => { if (e.target === node && e.animationName === 'flash') node.removeAttribute('data-flash'); };
  node.addEventListener('animationend', end);
  return {
    update(next: unknown) {
      const s = JSON.stringify(next ?? null);
      if (s === prev) return;
      prev = s;
      const now = performance.now();
      if (Date.now() < ui.quietUntil || motion.reduced || document.visibilityState !== 'visible' || now - mounted < 1000 || now - last < 1000) return;
      last = now;
      node.removeAttribute('data-flash');
      void node.offsetWidth; // Restarts the keyframe if a previous pass is still on the node.
      node.setAttribute('data-flash', 'true');
    },
    destroy() { node.removeEventListener('animationend', end); },
  };
}
