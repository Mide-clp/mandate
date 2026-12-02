<!--
  WatchBoard: the coins you follow, pinned as cards on a board, one slot waiting, each card ready for its nightly check. Moving parts: nchk1-5, stars.
  Drawn at its own origin (the point on the floor it stands on), so a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks the film animates.
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import Coin from '../Coin.svelte';
  import { P, LEFT } from '../iso';
  import { sparkle } from '../shapes';

  const BX = -112, BY = -100;
  const slots = [[10, 10], [42, 10], [74, 10], [10, 38], [42, 38], [74, 38]];
</script>

<g transform="translate(-43 78.5)">
    <!-- the watch board, with the coins you follow -->
    {#each [BX + 8, BX + 100] as lx (lx)}<Box x={lx} y={BY - 3} w={4} d={4} h={98} ramp="sl" rim={false} />{/each}
    <g transform={LEFT(BX, BY, 98)}>
      <rect class="sl3" x="-3" y="-3" width="116" height="72" rx="4" />
      <rect class="sl1" x="1" y="1" width="108" height="64" rx="3" />
      {#each slots as [u, v], i (i)}
        {#if i !== 1}
          <rect class="shd" opacity="0.14" x={u + 1.5} y={v + 1.5} width="26" height="22" rx="2" />
          <rect class="ppr" x={u} y={v} width="26" height="22" rx="2" />
          <Coin x={u + 9} y={v + 11} r={6} view="face" tone={i % 2 ? 'gold' : 'pale'} />
          <path class="sl2 ln" stroke-width="1.2" d="M{u + 17} {v + 8} h6 M{u + 17} {v + 12} h4 M{u + 17} {v + 16} h5" />
          <circle class="rd2" cx={u + 13} cy={v + 1} r="1.6" />
          <g data-k="nchk{i > 1 ? i : i + 1}" opacity="0"><circle class="sg2" cx={u + 24} cy={v + 20} r="4.4" /><path class="ppr ln" stroke-width="1.4" d="M{u + 22} {v + 20} l1.4 1.4 l2.6 -2.8" /></g>
        {:else}
          <rect class="sl2" opacity="0.5" x={u} y={v} width="26" height="22" rx="2" stroke-dasharray="3 2" />
        {/if}
      {/each}
    </g>
    <g data-k="stars" opacity="0">
      {#each [[-90, -110, 128, 5], [-40, -112, 140, 4], [-10, -108, 120, 3.4], [-70, -114, 150, 3]] as [sx, sy, sz, r], i (i)}
        {@const p = P(sx, sy, sz)}<path class="sa1" d={sparkle(r)} transform="translate({p[0]} {p[1]})" />
      {/each}
    </g>
</g>
