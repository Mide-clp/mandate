/**
 * The draw-once memory that all traces share.
 * A key draws its line the first time it asks in a session. Each later mount shows it complete.
 * It is bookkeeping only, so a plain Set is correct.
 */
const drawn = new Set<string>();
/** True the first time a key asks in this session. */
export function drawnOnce(key: string): boolean { if (drawn.has(key)) return false; drawn.add(key); return true; }
/** Forgets all keys (stories and tests play the draw again). */
export function forgetDrawn(): void { drawn.clear(); }
