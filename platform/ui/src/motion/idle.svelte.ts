/**
 * Idle life (docs/design/interaction-feel.md, after Feather Atlas): after 1.8 s without pointer, key, wheel or touch
 * input, :root[data-idle] is set so a stage can breathe (the case arc's tip, the live dot); any input clears it at
 * once. Under reduced motion it is never set.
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
