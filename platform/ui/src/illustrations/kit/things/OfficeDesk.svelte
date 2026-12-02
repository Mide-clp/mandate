<!--
  OfficeDesk: your desk, its front carrying the three answers as buttons (Watch, Reject, Not now), with the tray the case lands in, a mug and the desk lamp. Moving parts: b-watch, b-reject, b-later, lampOn.
  Drawn at its own origin (the point on the floor it stands on), so a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks the film animates.
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import { P, pts, at } from '../iso';
  const uid = $props.id();
</script>

<defs>
  <linearGradient id="{uid}-cone" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="sa1" stop-opacity="0.95" /><stop offset="1" class="sa1" stop-opacity="0.1" /></linearGradient>
</defs>
<g transform="translate(25 13.5)">
    <!-- the desk, its three answers on the front -->
    <Box x={-66} y={-22} w={80} d={42} h={30} ramp="sa" shadow={24}>
      {#snippet onLeft()}
        <rect class="sa2" x="5" y="5" width="70" height="21" rx="4" opacity="0.6" />
        {#each [[17, 'sl', 'b-watch'], [40, 'rd', 'b-reject'], [63, 'sa', 'b-later']] as [u, r, k] (k)}
          <g transform="translate({u} 15.5)">
            <ellipse class="ink" cx="1" cy="1.8" rx="9.6" ry="9.6" opacity="0.2" />
            <circle class="{r}3" r="9" />
            <g data-k={k as string} style="transform-box: view-box; transform-origin: 0px 0px">
              <circle class="{r}{r === 'sa' ? 1 : 2}" cy="-1" r="7.6" />
              {#if r === 'sl'}<path class="ppr" d="M-5 -1 c2.4 -3.6 7.6 -3.6 10 0 c-2.4 3.6 -7.6 3.6 -10 0z" /><circle class="sl3" cy="-1" r="1.8" />
              {:else if r === 'rd'}<path class="ppr ln" stroke-width="2.4" d="M-3 -4 l6 6 M3 -4 l-6 6" />
              {:else}<circle class="sa3 ln" cy="-1" r="4.2" stroke-width="1.5" /><path class="sa3 ln" stroke-width="1.5" d="M0 -3.4 V-1 l1.8 1.3" />{/if}
            </g>
          </g>
        {/each}
      {/snippet}
    </Box>
    <!-- on the desk: the tray the tube drops into, a mug, the lamp -->
    <Box x={-12} y={-12} z={30} w={22} d={24} h={4} ramp="ppr" />
    <g transform="translate({at(-34, 8, 30)})">
      <path class="ppr" d="M-5 0 v-9 h10 v9 a5 2.5 0 0 1 -10 0z" />
      <ellipse class="gnd" cx="0" cy="-9" rx="5" ry="2.5" /><ellipse class="sa3" cx="0" cy="-9" rx="3.6" ry="1.6" />
      <path class="ppr ln" stroke-width="1.6" d="M5 -7 c3 0 3 4 0 4" />
    </g>
    <g transform="translate({at(-56, -12, 30)})">
      <ellipse class="ink" cx="0" cy="0" rx="9" ry="4.5" />
      <ellipse class="sl3" cx="0" cy="-1.4" rx="8" ry="4" />
      <path class="ink ln" stroke-width="3" d="M0 -2 L6 -34 L26 -40" />
      <circle class="sl3" cx="6" cy="-34" r="2.6" />
      <g transform="translate(26 -40) rotate(-24)">
        <path class="sl3" d="M-5 -5 L7 -5 L14 10 L-10 10Z" />
        <path class="sl2" d="M-5 -5 L1 -5 L-1 10 L-10 10Z" />
        <ellipse class="sa1" cx="2" cy="10" rx="12" ry="3.4" />
      </g>
    </g>
    <g data-k="lampOn" class="beam">
      <polygon fill="url(#{uid}-cone)" points={pts(P(-42, -20, 64), P(-32, -28, 64), P(12, -14, 31), P(10, 12, 31), P(-24, 12, 31))} />
    </g>
</g>
