<!--
  SignalNote: the words that always go with the signal effect. This is an accessibility rule.
  Lost: a chip "Signal lost" and "Showing the last figures that arrived, 12 s ago."
  Back: nothing, because the resolve shows it.
  Offline (never connected): a quiet chip and one sentence.
  It has role="status", so screen readers announce the change without focus.
  It reads the state from props (the motion signal or a signal of the app).
  Props: signal ({ state: live | lost | back | offline, lostAt }), now (freshness clock, ms), connecting, words.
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
    <span data-mask>{words.lostLine ? words.lostLine(secs) : `Signal lost ${secs} s ago. Showing the last numbers that arrived; reconnecting.`}</span>
  {:else if signal.state === 'offline'}
    <Chip>{connecting ? (words.connecting ?? 'Connecting') : (words.offline ?? 'Offline')}</Chip>
    <span>{connecting ? (words.connectingLine ?? 'Opening the live feed.') : (words.offlineLine ?? 'Live updates are off; numbers refresh when you reload.')}</span>
  {:else}
    <Chip tone="live" dot>{words.live ?? 'Live'}</Chip>
    <span>{words.liveLine ?? 'New events arrive as they happen.'}</span>
  {/if}
</p>

<style>
  .note { display: flex; align-items: center; flex-wrap: wrap; gap: var(--size-2); margin: 0; color: var(--fg-muted); min-height: 24px; }
  [data-signal-note="lost"] { color: var(--fg-warning); }
</style>
