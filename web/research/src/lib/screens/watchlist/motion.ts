/**
 * Card motion for the Watchlists grid (component-list-motion, cards rather than rows): a card that stops being
 * watched fades and settles back 4 percent over 220 ms while the cards after it glide into the gap (animate:flip on
 * the grid, 260 ms). Data never waits: the card is already out of the cache when this starts. Reduced motion keeps
 * the fade and drops the movement. Both stay under the 300 ms cap.
 */
import { cubicIn } from 'svelte/easing';
import { motion } from '#lib/motion.svelte';

export function cardOut(_node: Element) {
  if (motion.reduced) return { duration: 150, css: (t: number) => `opacity: ${t};` };
  return { duration: 220, easing: cubicIn, css: (t: number) => `opacity: ${t}; scale: ${0.96 + 0.04 * t}; translate: 0 ${(1 - t) * 8}px;` };
}
/** The flip settle for the cards that move into a gap; none under reduced motion. */
export const flipMs = () => (motion.reduced ? 0 : 260);
