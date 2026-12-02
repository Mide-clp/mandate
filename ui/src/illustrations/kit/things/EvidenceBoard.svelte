<!--
  EvidenceBoard: the claims, a cork board on legs with four claim cards pinned and joined by red string. Moving parts: card1-4.
  Drawn at its own origin (the point on the floor it stands on), so a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks the film animates.
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import { P, pts, LEFT } from '../iso';

  import { HUB_BOARD } from '../world';
  const BY = HUB_BOARD.y, BX = HUB_BOARD.x;
  const slots = HUB_BOARD.slots;
</script>

<g transform="translate(-56 98.0)">
    <!-- the evidence board -->
    {#each [BX + 6, BX + 84] as lx (lx)}<Box x={lx} y={BY - 2} w={4} d={4} h={86} ramp="sa" rim={false} />{/each}
    <polygon class="shd" opacity="0.12" points={pts(P(BX, BY, 0), P(BX + 96, BY, 0), P(BX + 130, BY + 8, 0), P(BX + 30, BY + 8, 0))} />
    <g transform={LEFT(BX, BY, 92)}>
      <rect class="sa3" x="-2" y="-2" width="98" height="62" rx="3" />
      <rect class="pl1" x="2" y="2" width="90" height="54" rx="2" />
      <path class="rd2 ln" stroke-width="1" opacity="0.8" d="M17 14 L45 10 L71 16 M29 40 L45 10" />
    </g>
    {#each slots as [u, v], i (i)}
      <g data-k="card{i + 1}" style="transform-box: view-box; transform-origin: 0px 0px">
        <g transform={LEFT(BX + u, BY, HUB_BOARD.top - v)}>
          <rect class="shd" opacity="0.15" x="1.4" y="1.4" width="18" height="14" rx="1.4" />
          <rect class={['ppr', 'sa1', 'sg1', 'sl1'][i]} width="18" height="14" rx="1.4" />
          <path class={['sl2', 'sa3', 'sg3', 'sl3'][i] + ' ln'} stroke-width="1.4" d="M3 5 h11 M3 9 h7" />
          <circle class="rd2" cx="9" cy="1" r="1.6" />
        </g>
      </g>
    {/each}
</g>
