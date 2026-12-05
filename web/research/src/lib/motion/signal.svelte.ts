/* Pass-through (decision D23): the signal lives in platform/ui and takes the console's stream as a function; this
   module keeps the research path and feeds it the research event stream, so the layout's signal.start() is unchanged. */
import { signal as shared } from '@platform/ui/motion';
import { tape } from '#lib/events/store.svelte';

export const signal = {
  get state() { return shared.state; },
  get since() { return shared.since; },
  start() { shared.start(() => tape.status === 'open'); },
};
