/**
 * The draw-once memory every trace shares (platform/ui; from the research Sparkline): a key draws its line the first
 * time it is asked for in a session and is formed on every later mount. Bookkeeping only, a plain Set on purpose.
 */
const drawn = new Set<string>();
/** True the first time a key asks in this session. */
export function drawnOnce(key: string): boolean { if (drawn.has(key)) return false; drawn.add(key); return true; }
/** Forget every key (stories and tests replay the draw). */
export function forgetDrawn(): void { drawn.clear(); }
