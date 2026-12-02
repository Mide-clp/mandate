/**
 * Scroll reveal for the Home desk cards (after Feather Atlas: the page arrives as you read it). An attachment: when
 * the node is first seen (seen.ts: at once if it mounts in view, else as its first pixel scrolls in) it turns to
 * data-reveal="in" once (finished at once when it was jumped into view) and is left alone; the card's own CSS plays the entrance from that state, staggered by --i,
 * with fill backwards so the entrance starts hidden. Nothing ever sets "wait": a card that has not been seen yet is
 * simply drawn, so print, find-in-page and a stalled observer all show it. Under reduced motion, or with no
 * IntersectionObserver, nothing is marked.
 */
import { motion } from './motion.svelte';
import { onFirstSight, finishUnder } from './seen';

export const reveal = (i = 0) => (node: HTMLElement) => {
  if (typeof IntersectionObserver === 'undefined' || motion.reduced) return;
  node.style.setProperty('--i', String(i));
  return onFirstSight(node, (how) => { node.dataset.reveal = 'in'; if (how === 'jump') finishUnder(node); });
};
