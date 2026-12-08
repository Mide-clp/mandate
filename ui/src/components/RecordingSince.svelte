<!--
  RecordingSince: the one small line on each page that shows a record.
  It says "Recording since 4 Dec 2026", with the date as a <time>.
  verb changes the first words ("Watching since", "Written down since").
  after adds the counts that the page wants next to it ("61 notes; 20 a week old").
  When there is no start yet, it says notYet.
  It is not animated. The mark is a small filled square, drawn and not coloured.
  Thus it is readable in the two themes and without colour.
  Props: since ("2026-12-04", an ISO time or a Date, read in UTC; null for no record), verb (default
  "Recording"), after, notYet (default "Not recording yet.").
-->
<script lang="ts">
  import { dayWords } from './rate';
  let { since, verb = 'Recording', after, notYet = 'Not recording yet.' }: { since: string | Date | null | undefined; verb?: string; after?: string; notYet?: string } = $props();
  const iso = $derived(since ? (since instanceof Date ? since.toISOString().slice(0, 10) : since.slice(0, 10)) : '');
</script>

<p class="t-secondary since" data-component="RecordingSince" data-on={since ? 'true' : 'false'}>
  <span class="mark" aria-hidden="true"></span>
  {#if since}<span>{verb} since <time datetime={iso}>{dayWords(since)}</time>{#if after}<span class="after">; {after}</span>{/if}</span>
  {:else}<span>{notYet}</span>{/if}
</p>

<style>
  .since { display: inline-flex; align-items: baseline; gap: var(--size-2); margin: 0; color: var(--fg-muted); min-width: 0; max-width: 100%; }
  .since time { color: var(--fg); }
  .mark { flex: none; width: 7px; height: 7px; background: var(--fg); align-self: center; }
  .since[data-on="false"] .mark { background: none; border: 1px solid var(--fg-muted); }
</style>
