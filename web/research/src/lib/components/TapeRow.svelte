<!--
  TapeRow: one mandate event on the Tape. Props: event (MandateEvent), fresh (inks in with the rise motion).
  Hooks: data-tape-row, data-topic.
-->
<script lang="ts">
  import type { MandateEvent } from '#lib/events/types';
  import { describe } from '#lib/events/describe';
  let { event, fresh = false }: { event: MandateEvent; fresh?: boolean } = $props();
  const d = $derived(describe(event));
</script>

<a class="row mono" class:rise={fresh} data-tape-row data-topic={event.topic} href={d.href ?? '#'}>
  <span class="ts secondary">{new Date(event.ts).toISOString().slice(11, 19)}</span>
  <span class="topic {d.tone}">{d.glyph} {event.topic}</span>
  <span class="text">{d.text}</span>
</a>

<style>
  .row { display: grid; grid-template-columns: 8ch 19ch 1fr; gap: var(--space-cell); padding-block: 3px; border-bottom: 1px solid var(--line-hair); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .row:hover { background: var(--bg-inset); }
  .text { overflow: hidden; text-overflow: ellipsis; }
  .muted { color: var(--fg-muted); }
  .topic, .text { overflow: hidden; text-overflow: ellipsis; }
  @media (max-width: 640px) { .row { grid-template-columns: 8ch 1fr; } .topic { display: none; } }
</style>
