<!--
  ActorBars: who wrote the log, as a ranked bar list (the score rule's form: a 2 px ink bar on a 1 px track, the
  count in mono right-aligned; monochrome, never coloured by value). Failed lines are a second, muted count.
  Props: rows ({ name, n, failed }[], already ranked), unit (caption after the count).
-->
<script lang="ts">
  let { rows }: { rows: { name: string; n: number; failed: number }[] } = $props();
  const max = $derived(Math.max(1, ...rows.map((r) => r.n)));
</script>

<ul class="bars" data-component="ActorBars">
  {#each rows as r (r.name)}
    <li>
      <span class="name">{r.name}</span>
      <span class="t-data n">{r.n}</span>
      <span class="track" aria-hidden="true"><i style:scale={`${r.n / max} 1`}></i></span>
      <span class="t-caption sub">{r.failed ? `${r.failed} failed` : ''}</span>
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
