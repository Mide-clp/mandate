<!--
  Hopper: the listing machine, a body with a porthole of coins, a funnel full of new listings and a side chute that lets the coin worth following out. Moving part: hatch.
  Drawn at its own origin (the point on the floor it stands on), so a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks the film animates.
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import Coin from '../Coin.svelte';
  import { P, pts } from '../iso';
  const fc = [-35, -10], z0 = 56, z1 = 82, r0 = 14, r1 = 26;
  const F = (dx: number, dy: number, z: number) => P(fc[0] + dx, fc[1] + dy, z);

</script>

<g transform="translate(25 22.5)">
    <!-- the hopper: a body with a porthole, a funnel on top, a side outlet and a front chute -->
    <Box x={-55} y={-30} w={40} d={40} h={z0} ramp="sa" shadow={34}>
      {#snippet onLeft()}
        <circle class="sa3" cx="20" cy="18" r="11" />
        <circle class="sl1" cx="20" cy="18" r="8.6" />
        <circle class="sa2" cx="17" cy="21" r="3.4" /><circle class="sa2" cx="23" cy="20" r="3" /><circle class="sl2" cx="20" cy="15" r="3" />
        <path class="lit ln" stroke-width="1.6" opacity="0.9" d="M14.4 14 a7 7 0 0 1 4 -3.4" />
        <rect class="ink" x="10" y="34" width="20" height="9" rx="3" />
        <rect class="sa3" x="10" y="34" width="20" height="3" rx="1.5" />
        <circle class="sg2" cx="6" cy="8" r="1.8" /><circle class="sa3" cx="34" cy="8" r="1.8" />
      {/snippet}
      {#snippet onRight()}
        <rect class="ink" x="14" y="16" width="16" height="12" rx="3" />
        <g data-k="hatch" style="transform-box: fill-box; transform-origin: 50% 0%"><rect class="sa3" x="14" y="14" width="16" height="5" rx="2" /></g>
        <path class="sa1 ln" stroke-width="1.2" opacity="0.7" d="M6 40 h28 M6 44 h28" />
      {/snippet}
    </Box>
    <polygon class="sa3" points={pts(F(r0, -r0, z0), F(r0, r0, z0), F(r1, r1, z1), F(r1, -r1, z1))} />
    <polygon class="sa2" points={pts(F(-r0, r0, z0), F(r0, r0, z0), F(r1, r1, z1), F(-r1, r1, z1))} />
    <polygon class="sa1" points={pts(F(-r1, -r1, z1), F(r1, -r1, z1), F(r1, r1, z1), F(-r1, r1, z1))} />
    <polygon class="sa3" points={pts(F(-r1 + 4, -r1 + 4, z1), F(r1 - 4, -r1 + 4, z1), F(r1 - 4, r1 - 4, z1), F(-r1 + 4, r1 - 4, z1))} />
    {#each [[-8, -6], [6, -10], [0, 6], [10, 4], [-10, 8]] as [cx, cy], i (i)}
      {@const c = F(cx, cy, z1 - 2)}<g transform="translate({c[0]} {c[1]})"><Coin r={5} view="lie" tone={i === 2 ? 'gold' : 'pale'} /></g>
    {/each}
    <polyline class="kl" stroke-width="1.2" opacity="0.8" points={pts(F(-r1, r1, z1), F(r1, r1, z1), F(r1, -r1, z1))} />

    <!-- the side chute onto the belt -->
    <polygon class="sa3" points={pts(P(-15, -12, 34), P(24, -12, 12), P(24, 0, 12), P(-15, 0, 34))} />
    <polygon class="sa2" points={pts(P(-15, 0, 34), P(24, 0, 12), P(24, 0, 7), P(-15, 0, 29))} />
    <polyline class="sa1 ln" stroke-width="2" points={pts(P(-15, 0, 35), P(24, 0, 13))} />
</g>
