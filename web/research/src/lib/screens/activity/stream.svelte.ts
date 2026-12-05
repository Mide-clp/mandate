/**
 * The stream's signal for Activity's live figures (component-effects-studio, "Glitch, scanlines, chromatic split").
 * live: the event stream is open. lost: it was open and dropped (fresh for the first 300 ms, which plays the 260 ms
 * glitch-in once). back: it reopened; the 220 ms resolve plays, then live. offline: it never opened (a fixture that
 * answers 204, a core that is down at load), which is said in words only, never glitched: nothing was lost.
 * Call useSignal() from a component; it reads the one EventSource in lib/events/store.
 */
import { untrack } from 'svelte';
import { tape } from '#lib/events/store.svelte';

export type SignalState = 'live' | 'lost' | 'back' | 'offline';

export function useSignal() {
  const s = $state({ state: (tape.status === 'open' ? 'live' : 'offline') as SignalState, fresh: false, lostAt: null as number | null, everOpen: tape.status === 'open' });
  let backTimer: ReturnType<typeof setTimeout> | null = null;
  let freshTimer: ReturnType<typeof setTimeout> | null = null;
  $effect(() => {
    const open = tape.status === 'open';
    untrack(() => step(open));
  });
  function step(open: boolean) {
    if (open) {
      if (s.state === 'lost') {
        s.state = 'back';
        s.lostAt = null;
        if (backTimer) clearTimeout(backTimer);
        backTimer = setTimeout(() => { if (s.state === 'back') s.state = 'live'; }, 260);
      } else if (s.state !== 'back') s.state = 'live';
      s.everOpen = true;
      return;
    }
    if (!s.everOpen) { s.state = 'offline'; return; }
    if (s.state === 'lost') return;
    s.state = 'lost';
    s.lostAt = Date.now();
    s.fresh = true;
    if (freshTimer) clearTimeout(freshTimer);
    freshTimer = setTimeout(() => { s.fresh = false; }, 300);
  }
  $effect(() => () => { if (backTimer) clearTimeout(backTimer); if (freshTimer) clearTimeout(freshTimer); });
  return s;
}
