/**
 * Stage motion (docs/design/interaction-feel.md, after Feather Atlas; docs/design/wireframes/home.md section 5).
 * turnOut and turnIn: switching the subject on a stage turns it like a page, and the direction says which way you
 * went. dir is +1 when moving down or forward through the list, -1 back. The outgoing panel slides 24 px the way
 * you came from and fades over the first half of 420 ms; the incoming one arrives from the other side over 420 ms with
 * a slight back-overshoot, outBack(t) = 1 + 2.2(t - 1)^3 + 1.2(t - 1)^2. staggerIn: the panel's children arrive
 * one at a time, 45 ms apart, 480 ms each, rising 12 px, so the facts land in reading order. Reduced motion:
 * opacity only, 120 ms. Data never waits: the incoming content is in the DOM from the first frame.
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
      const u = Math.min(1, (1 - t) / 0.5); // elapsed over the first half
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
