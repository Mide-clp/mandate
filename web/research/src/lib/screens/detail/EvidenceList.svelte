<!--
  EvidenceList: the claims behind the latest report, strongest source first (component-composition list row: stance,
  claim over its why line, weight figure, score rule). Stance is a word and a glyph, never colour alone. The weight is
  the scorer's trust in the source out of 100, drawn as the score rule. Pointing at a row lights its bead on the
  specimen (hot, bindable); the bead's own hover lights the row back. Twelve rows, then a counted disclosure.
  Props: rows ({ k, stance, claim, component, reliability, weight, url, excerpt }), hot (bindable), total.
-->
<script lang="ts">
  import type { ClaimRow } from './types';
  import { Glyph } from '#lib/components';
  import { componentWord, reliabilityWord, host } from './copy';
  let { rows, hot = $bindable(-1) }: { rows: ClaimRow[]; hot?: number } = $props();
  let all = $state(false);
  const shown = $derived(all ? rows : rows.slice(0, 12));
</script>

<ol class="rows" data-rows data-component="EvidenceList">
  {#each shown as r (r.k)}
    <li class="row" data-row data-stance={r.stance} class:hot={hot === r.k} onpointerenter={() => (hot = r.k)} onpointerleave={() => (hot = -1)}>
      <span class="stance t-label" data-col="kind"><Glyph name={r.stance === 'for' ? 'arrow-up-right' : 'arrow-down-right'} />{r.stance === 'for' ? 'For' : 'Against'}</span>
      <span class="body" data-col="name">
        <span class="claim">{r.claim}</span>
        <span class="why t-secondary" data-col="why">
          {#if r.component}{componentWord(r.component)} · {/if}{reliabilityWord(r.reliability)} ·
          {#if r.url}<a class="src" href={r.url} target="_blank" rel="noreferrer" onfocus={() => (hot = r.k)} onblur={() => (hot = -1)}>{host(r.url)}</a>{:else}no source link{/if}
        </span>
      </span>
      <span class="weight t-data" data-col="figure" aria-label="weight {r.weight} of 100">{r.weight}</span>
      <span class="rule" data-col="rule" aria-hidden="true"><i style:scale="{r.weight / 100} 1"></i></span>
    </li>
  {/each}
</ol>
{#if rows.length > 12}
  <button type="button" class="more t-secondary" aria-expanded={all} onclick={() => (all = !all)}>{all ? 'Show the strongest 12' : `Show ${rows.length - 12} more`}</button>
{/if}

<style>
  .rows { display: grid; margin: 0; }
  .row { display: grid; grid-template-columns: 88px minmax(0, 1fr) 40px 56px; gap: var(--size-3); align-items: baseline; padding: var(--size-2) var(--size-2); margin: 0 calc(-1 * var(--size-2)); border-bottom: 1px solid var(--border-subtle); border-radius: var(--radius-md); }
  .row.hot { background: var(--layer-hover); }
  .stance { display: inline-flex; align-items: center; gap: var(--size-1); }
  [data-stance="for"] .stance { color: var(--fg-success); }
  [data-stance="against"] .stance { color: var(--fg-danger); }
  .body { display: grid; gap: 2px; min-width: 0; }
  .claim { text-wrap: pretty; }
  .why { color: var(--fg-muted); }
  .src { text-decoration: underline; text-decoration-thickness: 1px; text-underline-offset: 2px; text-decoration-color: var(--border); }
  .src:hover { text-decoration-color: currentColor; }
  .weight { text-align: right; }
  .rule { position: relative; width: 48px; height: 2px; align-self: center; }
  .rule::before { content: ""; position: absolute; inset: 0.5px 0; background: var(--border-subtle); }
  .rule i { position: absolute; inset: 0; background: var(--fg); transform-origin: left; }
  .more { justify-self: start; margin-top: var(--size-2); text-decoration: underline; text-underline-offset: 2px; cursor: pointer; }
  @media (width < 640px) { .row { grid-template-columns: minmax(0, 1fr) 32px; } .stance { grid-column: 1 / -1; } .rule { display: none; } }
</style>
