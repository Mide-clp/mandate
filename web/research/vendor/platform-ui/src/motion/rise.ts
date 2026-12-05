/**
 * Scroll rise for whole page blocks (Research and Activity, after the Home desk's reveal). An attachment like
 * reveal.ts (first sight from seen.ts, never hidden while it waits), with one difference that matters for blocks
 * that hold a stage: the node goes in, then done when its own rise ends, and the CSS animates only while it is "in"
 * with fill backwards. So no transform is left on the block afterwards, and a fixed child (the phone sheet, focus
 * mode) is never trapped in its containing box. Under reduced motion, or with no IntersectionObserver, nothing is
 * marked and the block is simply there.
 */
import { motion } from './motion.svelte';
import { onFirstSight, finishUnder } from './seen';

export const rise = (i = 0) => (node: HTMLElement) => {
  if (typeof IntersectionObserver === 'undefined' || motion.reduced) return;
  node.style.setProperty('--i', String(i));
  const done = (e: AnimationEvent) => { if (e.target === node) node.dataset.rise = 'done'; };
  node.addEventListener('animationend', done);
  const off = onFirstSight(node, (how) => { node.dataset.rise = 'in'; if (how === 'jump') finishUnder(node); });
  return () => { off(); node.removeEventListener('animationend', done); };
};
