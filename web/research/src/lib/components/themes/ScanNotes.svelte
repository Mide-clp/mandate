<!--
  ScanNotes: what the newest theme scan of each market could not do, in the core's own notes (theme_scan_runs): an
  allowance reached, a source that did not answer (GDELT news is read one theme a night and tried again later the same
  day), a scan that stopped. Before 20 Oct 2026 these were only in the core's log. One line per market: when it ran and
  how many notes, the notes under it; a market whose scan left none says it ran clean. Nothing at all before the first.
  Props: scans (the core's rows).
  Hooks: [data-component="ScanNotes"], [data-scan=<market>][data-ok], [data-scan-note].
-->
<script lang="ts">
  import RelativeTime from '../RelativeTime.svelte';
  import type { ScanRun } from '#lib/screens/themes/api';
  let { scans = [] }: { scans?: ScanRun[] } = $props();
  const word = (m: string) => (m === 'stocks' ? 'Stock scan' : 'Crypto scan');
</script>

{#if scans.length}
  <ul class="sn" data-component="ScanNotes" aria-label="The newest theme scans">
    {#each scans as s (s.market)}
      <li data-scan={s.market} data-ok={s.ok ? 'true' : 'false'}>
        <span class="t-label w">{word(s.market)}</span>
        <span class="t-caption m"><RelativeTime at={s.finished_at} />{s.notes.length ? ` · ${s.notes.length} ${s.notes.length === 1 ? 'note' : 'notes'}` : ' · ran clean'}</span>
        {#if s.notes.length}
          <ul class="notes">{#each s.notes as n, i (i)}<li class="t-secondary" data-scan-note>{n}</li>{/each}</ul>
        {/if}
      </li>
    {/each}
  </ul>
{/if}

<style>
  .sn { display: grid; gap: var(--size-2); margin: 0; padding: 0; list-style: none; }
  .sn > li { display: grid; gap: 2px; }
  .w { color: var(--fg); }
  .m { color: var(--fg-muted); }
  .notes { margin: 2px 0 0; padding-left: var(--size-4); display: grid; gap: 2px; }
  .notes li { overflow-wrap: anywhere; color: var(--fg-muted); }
</style>
