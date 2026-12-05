/** The platform's motion modules (platform/ui, decision D23). Each one has its reduced-motion form built in. */
export { motion, reducedMotion } from './motion.svelte';
export { runEntrance, RESEARCH_HOME, type EntranceTargets } from './entrance';
export { armPress, pressScript, SAFETY_MS } from './press';
export { flashOnChange } from './flash';
export { swapOut, swapIn, viewOut, viewIn } from './choreo';
export { turnOut, turnIn, staggerIn } from './stage';
export { rowOut, rowIn } from './list';
export { tilt } from './pointer';
export { reveal } from './reveal';
export { rise } from './rise';
export { onFirstSight, finishUnder, inView, FALLBACK_MS, type Sight } from './seen';
export { signal, Signal, GRACE_MS, BACK_MS, type StreamState } from './signal.svelte';
export { startIdle } from './idle.svelte';
