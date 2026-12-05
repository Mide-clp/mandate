/**
 * Scroll rise for the detail pages' blocks (the Home desk's card rise, carried to the reading sections below the
 * stage): when a block's first pixel scrolls into view it rises 28 px out of a 6 degree lean back into place, 560 ms,
 * staggered by i. Played with the Web Animations API on transform and opacity only, so it needs no stylesheet and
 * never touches layout. The block is drawn from the first frame and is never hidden while it waits (seen.ts): the
 * fade lives only inside the animation, which starts as the block arrives; once it has risen the animation is
 * cancelled and the block is left fully static. A block already on screen at load, or jumped into view, is simply there. Under reduced
 * motion, or with no IntersectionObserver, nothing moves. Usage: <section {@attach rise(1)}>.
 */
import { motion } from '#lib/motion.svelte';
import { onFirstSight } from '#lib/motion/seen';

const EASE = 'cubic-bezier(0.22, 1, 0.36, 1)';

export const rise = (i = 0) => (node: HTMLElement) => {
  if (typeof IntersectionObserver === 'undefined' || motion.reduced) return;
  let anim: Animation | null = null;
  node.dataset.seen = 'wait';
  const off = onFirstSight(node, (how) => {
    node.dataset.seen = 'in';
    if (how !== 'scroll') return;
    anim = node.animate(
      [{ opacity: 0, transform: 'perspective(1200px) translateY(28px) rotateX(6deg)' }, { opacity: 1, transform: 'none' }],
      { duration: 560, delay: Math.min(i, 6) * 70, easing: EASE, fill: 'backwards' },
    );
    anim.finished.then(() => anim?.cancel(), () => undefined);
  });
  return () => { off(); anim?.cancel(); };
};
