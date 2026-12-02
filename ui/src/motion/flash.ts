/**
 * The highlighter pass (component-signature-motion): a figure that changed gets a highlighter stroke drawn under it
 * from the left, held, and gone by 300 ms (keyframe `flash` on [data-flash="true"]::before in base.css).
 * Fires only when the rendered value differs from the last one, the element has been on screen for 1 s, it did not
 * flash in the last 1 s (coalesce: swap only), the tab is visible, and reduced motion is off. The operator's own
 * actions and a console's catch-up refetch never flash (ui.quietUntil): a caller passes `false` as the value's owner flag, or simply does not use the action there.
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
      void node.offsetWidth; // restart the keyframe if a previous pass is still on the node
      node.setAttribute('data-flash', 'true');
    },
    destroy() { node.removeEventListener('animationend', end); },
  };
}
