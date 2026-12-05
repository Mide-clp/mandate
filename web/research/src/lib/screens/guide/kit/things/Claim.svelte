<!--
  Claim: one claim the research recorded, a card with its source pinned on, standing on a small block, and its verdict
  as a badge: a tick when it holds up against its source, a red cross when the devil's advocate struck it out (with
  the strike line through it). Drawn at its own origin. Props: verdict ('held', 'struck' or 'none').
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import { LEFT, P } from '../iso';
  let { verdict = 'held' }: { verdict?: 'held' | 'struck' | 'none' } = $props();
  const b = P(0, 4, 74);
</script>

<Box x={-24} y={-4} w={48} d={10} h={6} ramp="sl" shadow={16} />
<g transform={LEFT(-22, 4, 62)}>
  <rect class="shd" opacity="0.15" x="2" y="2" width="44" height="56" rx="3" />
  <rect class="ppr" width="44" height="56" rx="3" />
  <rect class="sa1" x="6" y="7" width="20" height="6" rx="3" />
  <path class="sl2 ln" stroke-width="2" d="M6 22 h30 M6 29 h24 M6 36 h28" />
  <path class="sl1" d="M6 50 l7 -5 l6 3 l8 -8 l7 4 V52 H6z" />
  <circle class="rd2" cx="22" cy="2" r="2.4" />
  {#if verdict === 'struck'}<path class="rd2 ln" stroke-width="4" d="M4 46 L40 14" />{/if}
</g>
{#if verdict !== 'none'}
  <g transform="translate({b[0] + 2} {b[1] - 2})">
    <circle class={verdict === 'held' ? 'sg2' : 'rd2'} r="11" />
    {#if verdict === 'held'}<path class="ppr ln" stroke-width="3" d="M-5 0.5 l3.4 3.4 l7 -7.2" />{:else}<path class="ppr ln" stroke-width="3" d="M-4.4 -4.4 l8.8 8.8 M4.4 -4.4 l-8.8 8.8" />{/if}
  </g>
{/if}
