/**
 * Idle life. After 1.8 s with no pointer, key, wheel or touch input, it sets :root[data-idle].
 * Then a stage can pulse (the tip of the case arc, the live dot). Any input clears it at once.
 * With reduced motion, it is never set.
 */
import { motion } from './motion.svelte';

const IDLE_MS = 1800;
let started = false;

export function startIdle(): void {
  if (started || typeof window === 'undefined') return;
  started = true;
  let t: ReturnType<typeof setTimeout> | null = null;
  const root = document.documentElement;
  const arm = () => {
    if (t) clearTimeout(t);
    delete root.dataset.idle;
    t = setTimeout(() => { if (!motion.reduced) root.dataset.idle = ''; }, IDLE_MS);
  };
  for (const ev of ['pointermove', 'pointerdown', 'keydown', 'wheel', 'touchstart']) addEventListener(ev, arm, { passive: true, capture: true });
  arm();
}
