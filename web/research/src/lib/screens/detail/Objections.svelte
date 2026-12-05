<!--
  Objections: the devil's advocate's case against the researchers' claims, one row each: the outcome word (Claim
  disproved, Claim weakened, Could not check), which claim it targets, the objection, and the fact that would settle
  it. Disproved reads in the danger ink, weakened in the warning ink, could not check in muted ink, always with the word.
  Props: attacks.
-->
<script lang="ts">
  import { Glyph } from '#lib/components';
  import { verdictWord, claimName } from './bundle';
  import type { Attack } from './api';
  let { attacks }: { attacks: Attack[] } = $props();
  const glyph = (v: string) => (v === 'refuted' ? 'circle-x' : v === 'weakened' ? 'triangle-alert' : 'circle-help') as 'circle-x' | 'triangle-alert' | 'circle-help';
</script>

<ol class="rows" data-rows data-component="Objections">
  {#each attacks as a, i (i)}
    <li class="row" data-row data-verdict={a.verdict}>
      <span class="verdict t-label" data-col="kind"><Glyph name={glyph(a.verdict)} />{verdictWord(a.verdict)}</span>
      <span class="body">
        <span class="target t-secondary">On {claimName(a.target_claim_id)}</span>
        <span class="text">{a.attack}</span>
        {#if a.resolving_fact}<span class="fact t-secondary">Settled by: {a.resolving_fact}</span>{/if}
      </span>
    </li>
  {/each}
</ol>

<style>
  .rows { display: grid; margin: 0; }
  .row { display: grid; grid-template-columns: 148px minmax(0, 1fr); gap: var(--size-4); align-items: baseline; padding: var(--size-3) 0; border-bottom: 1px solid var(--border-subtle); }
  .verdict { display: inline-flex; align-items: center; gap: var(--size-1); color: var(--fg-muted); }
  [data-verdict="refuted"] .verdict { color: var(--fg-danger); }
  [data-verdict="weakened"] .verdict { color: var(--fg-warning); }
  .body { display: grid; gap: 2px; min-width: 0; }
  .target, .fact { color: var(--fg-muted); }
  .text { text-wrap: pretty; }
  @media (width < 640px) { .row { grid-template-columns: minmax(0, 1fr); gap: var(--size-1); } }
</style>
