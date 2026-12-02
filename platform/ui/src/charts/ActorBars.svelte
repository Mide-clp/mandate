<!--
  ActorBars: who wrote the log, as a ranked bar list (the score rule's form: a 2 px ink bar on a 1 px track, the
  count in mono right-aligned; monochrome, never coloured by value). Failed lines are a second, muted count.
  Props: rows ({ name, n, failed }[], already ranked), unit (caption after the count).
Shared by platform/ui (decision D23): the failed word and the value formatter are props.
  Props also: fmt, failWord.
-->
<script lang="ts">
  let { rows, fmt = (n: number) => String(n), failWord = 'failed' }: { rows: { name: string; n: number; failed: number }[]; fmt?: (n: number) => string; failWord?: string } = $props();
  const max = $derived(Math.max(...rows.map((r) => r.n), 0) || 1);
</script>

<ul class="bars" data-component="ActorBars">
  {#each rows as r (r.name)}
    <li>
      <span class="name">{r.name}</span>
      <span class="t-data n">{fmt(r.n)}</span>
      <span class="track" aria-hidden="true"><i style:scale={`${r.n / max} 1`}></i></span>
      <span class="t-caption sub">{r.failed ? `${r.failed} ${failWord}` : ''}</span>
    </li>
  {/each}
</ul>

<style>
  .bars { margin: var(--size-3) 0 0; padding: 0; list-style: none; display: grid; gap: var(--size-3); }
  li { display: grid; grid-template-columns: minmax(0, 1fr) auto; row-gap: 4px; column-gap: var(--size-3); }
  .name { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .n { text-align: right; }
  .track { grid-column: 1 / -1; position: relative; height: 2px; background: var(--border-subtle); }
  .track i { position: absolute; inset: 0; background: var(--fg); transform-origin: left; }
  .sub { grid-column: 1 / -1; color: var(--fg-danger); }
  .sub:empty { display: none; }
</style>
