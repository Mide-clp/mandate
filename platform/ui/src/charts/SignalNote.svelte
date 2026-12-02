<!--
  SignalNote: the words that always pair with the signal effect (effects skill accessibility rule). Lost: a chip
  "Signal lost" and "Showing the last figures that arrived, 12 s ago." Back: nothing (the resolve says it). Offline
  (never connected): a quiet chip and one sentence. role="status" so the change is announced without focus.
  Props: signal (from useSignal), now (freshness clock, ms).
Shared by platform/ui (decision D23): reads the state from props (the motion signal or a console's own) and its words are props.
  Props: signal ({ state: live | lost | back | offline, lostAt }), now, connecting, words.
-->
<script lang="ts">
  import Chip from '../components/Chip.svelte';
  type SignalState = 'live' | 'lost' | 'back' | 'offline';
  let { signal, now, connecting = false, words = {} }: {
    signal: { state: SignalState; lostAt: number | null }; now: number; connecting?: boolean;
    words?: { lost?: string; lostLine?: (s: number) => string; offline?: string; offlineLine?: string; connecting?: string; connectingLine?: string; live?: string; liveLine?: string };
  } = $props();
  const secs = $derived(signal.lostAt ? Math.max(0, Math.round((now - signal.lostAt) / 1000)) : 0);
</script>

<p class="note t-secondary" role="status" data-signal-note={signal.state} data-component="SignalNote">
  {#if signal.state === 'lost'}
    <Chip tone="warn" dot>{words.lost ?? 'Signal lost'}</Chip>
    <span data-mask>{words.lostLine ? words.lostLine(secs) : `Signal lost ${secs} s ago. Showing the last figures that arrived; reconnecting.`}</span>
  {:else if signal.state === 'offline'}
    <Chip>{connecting ? (words.connecting ?? 'Connecting') : (words.offline ?? 'Offline')}</Chip>
    <span>{connecting ? (words.connectingLine ?? 'Opening the live feed.') : (words.offlineLine ?? 'Live updates are off; figures refresh when you reload.')}</span>
  {:else}
    <Chip tone="live" dot>{words.live ?? 'Live'}</Chip>
    <span>{words.liveLine ?? 'New events arrive as they happen.'}</span>
  {/if}
</p>

<style>
  .note { display: flex; align-items: center; flex-wrap: wrap; gap: var(--size-2); margin: 0; color: var(--fg-muted); min-height: 24px; }
  [data-signal-note="lost"] { color: var(--fg-warning); }
</style>
