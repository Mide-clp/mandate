<!--
  Jar: the daily budget, a glass jar of coins with a red limit line it may not pass and a sun tag for the day. Moving parts: fill (the coins' level), drop1-3.
  Drawn at its own origin (the point on the floor it stands on), so a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks the film animates.
-->
<script lang="ts">
  import Coin from '../Coin.svelte';
  import { at } from '../iso';
  const uid = $props.id();
</script>

<defs>
  <linearGradient id="{uid}-glass" x1="0" x2="1"><stop offset="0" class="sl1" stop-opacity="0.75" /><stop offset="0.3" class="lit" stop-opacity="0.45" /><stop offset="1" class="sl2" stop-opacity="0.45" /></linearGradient>
</defs>
<g transform="translate(46 49.0)">
    <!-- the daily budget jar, its feed and the bill check -->
    <g transform="translate({at(-72, -26, 0)})">
      <ellipse class="shd" opacity="0.16" cx="14" cy="4" rx="38" ry="14" />
      <ellipse class="sl3" cx="0" cy="0" rx="30" ry="15" opacity="0.5" />
      <clipPath id="{uid}-jar"><path d="M-30 0 V-58 a30 15 0 0 0 60 0 V0 a30 15 0 0 1 -60 0z" /></clipPath>
      <g clip-path="url(#{uid}-jar)">
        <g data-k="fill" style="transform-box: view-box; transform-origin: 0px 0px; translate: 0 6px">
          {#each [0, 6, 12, 18, 24, 30] as k (k)}
            <path class="sa3" d="M-26 {-k} v-4 a26 13 0 0 0 52 0 v4 a26 13 0 0 1 -52 0z" />
            <ellipse class="sa2" cx="0" cy={-k - 4} rx="26" ry="13" />
          {/each}
          <ellipse class="sa1 ln" cx="0" cy="-34" rx="18" ry="9" stroke-width="1.4" />
        </g>
      </g>
      <path d="M-30 0 V-58 a30 15 0 0 0 60 0 V0 a30 15 0 0 1 -60 0z" fill="url(#{uid}-glass)" />
      <path class="rd2 ln" stroke-width="2.2" stroke-dasharray="5 4" d="M-30 -48 a30 15 0 0 0 60 0" />
      <ellipse class="sl1 ln" cx="0" cy="-58" rx="30" ry="15" stroke-width="2.4" />
      <path class="lit ln" stroke-width="3" opacity="0.8" d="M-22 -8 V-46" />
      {#each [1, 2, 3] as i (i)}
        <g data-k="drop{i}" opacity="0"><Coin x={-6 + i * 5} y={-100} r={10} view="face" /></g>
      {/each}
      <path class="ink ln" stroke-width="1.4" d="M30 -50 l12 -6" />
      <g transform="translate(52 -60) rotate(-8)"><rect class="ppr" x="-12" y="-9" width="24" height="18" rx="3" /><circle class="sa2" cx="0" cy="0" r="4" /><path class="sa3 ln" stroke-width="1.4" d="M0 -7 v1.6 M0 5.4 v1.6 M-7 0 h1.6 M5.4 0 h1.6" /></g>
    </g>
</g>
