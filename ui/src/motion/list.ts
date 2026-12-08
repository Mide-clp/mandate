/**
 * List motion for rows that the operator decides on.
 * The app must answer an action. Thus a decided row leaves, and the rows below close the gap and do not jump.
 * This is the one place where Svelte transitions are allowed. All other surfaces use CSS keyed by data-state.
 * Data does not wait: the row is already out of the list data when rowOut starts.
 * The transition only decorates the node as it leaves.
 *
 * rowOut, 220 ms: the row fades over the first half.
 * From 25 percent, its height, padding and border collapse with an in-out curve.
 * Thus the rows below start slowly, glide up and settle. No FLIP is necessary.
 * rowIn, 180 ms (undo, a failed Later that comes back, a new row from the server):
 * the space opens with an ease-out, then the row fades in over the second half.
 * Reduced motion: opacity only, and the height changes at once. The two stay below the 300 ms limit.
 * Svelte gives css() the linear progress here (there is no easing option).
 * Thus each curve is applied manually, so the fade and the collapse can overlap.
 */
import { cubicInOut, cubicOut } from 'svelte/easing';
import { motion } from './motion.svelte';

type Box = { h: number; pt: number; pb: number; bb: number };
const box = (node: Element): Box => {
  const s = getComputedStyle(node);
  return { h: parseFloat(s.height), pt: parseFloat(s.paddingTop), pb: parseFloat(s.paddingBottom), bb: parseFloat(s.borderBottomWidth) };
};
const collapse = (b: Box, k: number) =>
  `overflow: hidden; height: ${b.h * k}px; padding-top: ${b.pt * k}px; padding-bottom: ${b.pb * k}px; border-bottom-width: ${b.bb * k}px;`;

export function rowOut(node: Element) {
  const b = box(node);
  if (motion.reduced) return { duration: 150, css: (t: number) => `opacity: ${t};` };
  return {
    duration: 220,
    css: (t: number) => {
      const u = 1 - t; // Elapsed fraction.
      const fade = 1 - Math.min(1, u / 0.5);
      const k = 1 - cubicInOut(Math.max(0, (u - 0.25) / 0.75));
      return `opacity: ${fade}; ${collapse(b, k)}`;
    },
  };
}

export function rowIn(node: Element) {
  const b = box(node);
  if (motion.reduced) return { duration: 150, css: (t: number) => `opacity: ${t};` };
  return {
    duration: 180,
    css: (t: number) => `opacity: ${Math.max(0, (t - 0.5) / 0.5)}; ${collapse(b, cubicOut(Math.min(1, t / 0.7)))}`,
  };
}
