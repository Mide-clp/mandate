/**
 * The cleared flag (empty states skill): set when the operator's own Promote, Veto, Release or Raise budget empties
 * the Needs you queue; cleared on navigation and when an SSE invalidation brings rows back. Module state only, never
 * persisted, so a reload always shows the first-use copy.
 */
export const cleared = $state({ at: null as string | null });
