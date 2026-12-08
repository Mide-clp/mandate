/**
 * Stage motion.
 * turnOut and turnIn: a change of subject on a stage turns it like a page. The direction shows which way you went.
 * dir is +1 when you move down or forward through the list, and -1 when you move back.
 * The outgoing panel slides 24 px toward the side you came from, and fades over the first half of 420 ms.
 * The incoming panel arrives from the other side over 420 ms, with a small back-overshoot:
 * outBack(t) = 1 + 2.2(t - 1)^3 + 1.2(t - 1)^2.
 * staggerIn: the children of the panel arrive one at a time, 45 ms apart, 480 ms each, and rise 12 px.
 * Thus the facts arrive in reading order.
 * Reduced motion: opacity only, 120 ms. Data does not wait: the incoming content is in the DOM from the first frame.
 */
import { motion } from './motion.svelte';

const outBack = (t: number) => 1 + 2.2 * Math.pow(t - 1, 3) + 1.2 * Math.pow(t - 1, 2);
const cubicIn = (t: number) => t * t * t;
const cubicOut = (t: number) => 1 - Math.pow(1 - t, 3);

export function turnOut(_node: Element, { dir = 1 }: { dir?: number } = {}) {
  if (motion.reduced) return { duration: 120, css: (t: number) => `opacity: ${t};` };
  return {
    duration: 420,
    css: (t: number) => {
      const u = Math.min(1, (1 - t) / 0.5); // Elapsed fraction of the first half.
      const e = cubicIn(u);
      return `opacity: ${1 - e}; translate: 0 ${-dir * 24 * e}px; transform-origin: 50% ${dir > 0 ? '0%' : '100%'}; transform: perspective(1400px) rotateX(${dir * 9 * e}deg) scale(${1 - 0.02 * e});`;
    },
  };
}

export function turnIn(_node: Element, { dir = 1 }: { dir?: number } = {}) {
  if (motion.reduced) return { duration: 120, css: (t: number) => `opacity: ${t};` };
  return {
    duration: 420,
    css: (t: number) => {
      const k = 1 - outBack(t);
      return `opacity: ${cubicOut(Math.min(1, t * 1.6))}; translate: 0 ${dir * 24 * k}px; transform-origin: 50% ${dir > 0 ? '100%' : '0%'}; transform: perspective(1400px) rotateX(${-dir * 11 * k}deg);`;
    },
  };
}

export function staggerIn(_node: Element, { i = 0 }: { i?: number } = {}) {
  if (motion.reduced) return { duration: 0, css: () => '' };
  return {
    delay: 60 + i * 45,
    duration: 480,
    css: (t: number) => { const e = cubicOut(t); return `opacity: ${e}; translate: 0 ${12 * (1 - e)}px;`; },
  };
}
