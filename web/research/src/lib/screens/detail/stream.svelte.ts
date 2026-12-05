/**
 * The event stream as a live session sees it: 'live' while the EventSource is open, 'lost' once it drops after having
 * been open (with the seconds since), 'back' for 260 ms after it returns so the resolve can run, then 'live' again.
 * A page that never connected (a fixture answering 204) never reads as lost: there was no signal to lose.
 */
import { tape } from '#lib/events/store.svelte';

export function streamWatch() {
  let state = $state<'live' | 'lost' | 'back'>('live');
  let since = $state(0);
  let now = $state(Date.now());
  let everOpen = false;
  let backTimer: ReturnType<typeof setTimeout> | undefined;
  $effect(() => {
    const open = tape.status === 'open';
    if (open) {
      if (state === 'lost') { state = 'back'; clearTimeout(backTimer); backTimer = setTimeout(() => { if (state === 'back') state = 'live'; }, 260); }
      everOpen = true;
    } else if (everOpen && state !== 'lost') { state = 'lost'; since = Date.now(); }
  });
  $effect(() => {
    if (state !== 'lost') return;
    const t = setInterval(() => { now = Date.now(); }, 1000);
    return () => clearInterval(t);
  });
  $effect(() => () => clearTimeout(backTimer));
  return {
    get state() { return state; },
    get lostFor() { return state === 'lost' ? Math.max(0, Math.round((now - since) / 1000)) : 0; },
  };
}
