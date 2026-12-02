/**
 * Shared since 11 Oct 2026 (Watchlists, Portfolio): moved here from screens/money when Money moved to lib/motion/stage.ts.
 * Stage choreography (interaction-feel, Feather Atlas): the detail panel swaps out together in 200 ms and in one
 * child at a time 45 ms apart; the stage view switches direction-aware with a slight overshoot over 780 ms. Svelte
 * transitions run as Web Animations at runtime; under reduced motion each keeps the state change as a short fade.
 */
import { cubicIn, cubicOut } from 'svelte/easing';
import { motion } from './motion.svelte';

/** outBack(t) = 1 + 2.2(t-1)^3 + 1.2(t-1)^2: the Feather Atlas tab overshoot. */
const outBack = (t: number) => 1 + 2.2 * (t - 1) ** 3 + 1.2 * (t - 1) ** 2;

export function swapOut(_node: Element) {
  return { duration: motion.reduced ? 80 : 200, easing: cubicIn, css: (t: number) => `opacity: ${t}; translate: 0 ${motion.reduced ? 0 : (1 - t) * -6}px` };
}
export function swapIn(_node: Element, { i = 0 }: { i?: number } = {}) {
  if (motion.reduced) return { duration: 120, delay: 80, css: (t: number) => `opacity: ${t}` };
  return { duration: 420, delay: 200 + Math.min(i, 5) * 45, easing: cubicOut, css: (t: number) => `opacity: ${t}; translate: 0 ${(1 - t) * 12}px` };
}
/** dir 1 means the new view is to the right: the old one leaves left and the new one arrives from the right. */
export function viewOut(_node: Element, { dir = 1 }: { dir?: number } = {}) {
  if (motion.reduced) return { duration: 120, css: (t: number) => `opacity: ${t}` };
  return { duration: 360, easing: cubicIn, css: (t: number) => `opacity: ${t}; translate: ${-dir * (1 - t) * 32}px 0; scale: ${1 - (1 - t) * 0.04}` };
}
export function viewIn(_node: Element, { dir = 1 }: { dir?: number } = {}) {
  if (motion.reduced) return { duration: 160, delay: 60, css: (t: number) => `opacity: ${t}` };
  return { duration: 780, delay: 120, easing: (t: number) => t, css: (t: number) => { const e = outBack(t); return `opacity: ${Math.min(1, t * 2.5)}; translate: ${dir * (1 - e) * 40}px 0; scale: ${0.96 + 0.04 * e}`; } };
}
