/**
 * List motion for rows the operator decides on (operator decision 11 Oct 2026: the console should answer an action,
 * so a decided row leaves and the rows below close the gap instead of jumping). The one place Svelte transitions are
 * allowed; every other surface stays CSS keyed by data-state. Data never waits: the row is already out of the list
 * data when rowOut starts, and the transition only decorates the node on its way out.
 *
 * rowOut, 220 ms: the row fades over the first half; from 25 percent its height, padding and border collapse with an
 * in-out curve, so the rows below start gently, glide up and settle (no FLIP needed). rowIn (undo, a failed Later
 * coming back, a new row from the server), 180 ms: the space opens with an ease-out, then the row fades in over the
 * second half. Reduced motion: opacity only, the height snaps. Both stay under the 300 ms cap. Svelte hands css()
 * the linear progress here (no easing option), and each curve is applied by hand so fade and collapse can overlap.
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
      const u = 1 - t; // elapsed fraction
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
