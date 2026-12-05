/**
 * The detail panel swap (interaction-feel: facts arrive in reading order). When `key` changes, the node's children
 * come in one at a time, 45 ms apart, over 600 ms from 12 px below and a few pixels toward the side the operator moved
 * to, with a slight overshoot; WAAPI on opacity and translate only, so input stays live and a second swap cancels the
 * first. The new values are already in the DOM on the first frame: data never waits for the motion (the prototype's
 * 200 ms out phase is dropped for that reason). Reduced motion: nothing moves.
 */
import { motion } from '#lib/motion.svelte';

export function swapIn(node: HTMLElement, p: { key: string; dir: number }) {
  let key = p.key;
  let running: Animation[] = [];
  return {
    update(n: { key: string; dir: number }) {
      if (n.key === key) return;
      key = n.key;
      running.forEach((a) => a.cancel()); running = [];
      if (motion.reduced) return;
      const kids = [...node.children] as HTMLElement[];
      const dx = n.dir * 10;
      running = kids.slice(0, 14).map((el, i) => el.animate(
        [{ opacity: 0, translate: `${dx}px 12px` }, { opacity: 1, translate: '0 0' }],
        { duration: 600, delay: i * 45, easing: 'cubic-bezier(.22, 1.2, .36, 1)', fill: 'backwards' },
      ));
    },
    destroy() { running.forEach((a) => a.cancel()); },
  };
}
