/**
 * Scroll rise for full page blocks (Research and Activity). It is an attachment, as reveal.ts is.
 * First view comes from seen.ts. The block is never hidden while it waits.
 * One difference is important for blocks that hold a stage:
 * the node goes to "in", then to "done" when its own rise ends. The CSS animates only while it is "in", with fill backwards.
 * Thus no transform stays on the block after the rise.
 * Thus a fixed child (the phone sheet, focus mode) is not trapped in its containing box.
 * With reduced motion, or with no IntersectionObserver, nothing is marked, and the block shows at once.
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
