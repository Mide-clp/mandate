<!--
  SignalNote: the words that always pair with the signal effect (effects skill accessibility rule). Lost: a chip
  "Signal lost" and "Showing the last figures that arrived, 12 s ago." Back: nothing (the resolve says it). Offline
  (never connected): a quiet chip and one sentence. role="status" so the change is announced without focus.
  Props: signal (from useSignal), now (freshness clock, ms).
-->
<script lang="ts">
  import { tape } from '#lib/events/store.svelte';
  import Chip from '#lib/components/Chip.svelte';
  import type { SignalState } from './stream.svelte';
  let { signal, now }: { signal: { state: SignalState; lostAt: number | null }; now: number } = $props();
  const secs = $derived(signal.lostAt ? Math.max(0, Math.round((now - signal.lostAt) / 1000)) : 0);
</script>

<p class="note t-secondary" role="status" data-signal-note={signal.state} data-component="SignalNote">
  {#if signal.state === 'lost'}
    <Chip tone="warn" dot>Signal lost</Chip>
    <span data-mask>Signal lost {secs} s ago. Showing the last figures that arrived; reconnecting.</span>
  {:else if signal.state === 'offline'}
    <Chip>{tape.status === 'connecting' ? 'Connecting' : 'Offline'}</Chip>
    <span>{tape.status === 'connecting' ? 'Opening the live feed.' : 'Live updates are off; figures refresh when you reload.'}</span>
  {:else}
    <Chip tone="live" dot>Live</Chip>
    <span>New events arrive as they happen.</span>
  {/if}
</p>

<style>
  .note { display: flex; align-items: center; flex-wrap: wrap; gap: var(--size-2); margin: 0; color: var(--fg-muted); min-height: 24px; }
  [data-signal-note="lost"] { color: var(--fg-warning); }
</style>
