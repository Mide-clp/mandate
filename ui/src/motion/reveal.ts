/**
 * Scroll reveal for the Home desk cards. The page arrives as you read it.
 * It is an attachment. When the node is first seen, it sets data-reveal="in" one time and then does nothing more.
 * "First seen" comes from seen.ts: at once if the node mounts in view, else when its first pixel scrolls in.
 * If the node was jumped into view, the entrance finishes at once.
 * The CSS of the card plays the entrance from that state, staggered by --i, with fill backwards.
 * Thus the entrance starts hidden.
 * Nothing sets "wait". A card that is not seen yet is drawn. Thus print, find-in-page and a stalled observer all show it.
 * With reduced motion, or with no IntersectionObserver, nothing is marked.
 */
import { motion } from './motion.svelte';
import { onFirstSight, finishUnder } from './seen';

export const reveal = (i = 0) => (node: HTMLElement) => {
  if (typeof IntersectionObserver === 'undefined' || motion.reduced) return;
  node.style.setProperty('--i', String(i));
  return onFirstSight(node, (how) => { node.dataset.reveal = 'in'; if (how === 'jump') finishUnder(node); });
};
