<!--
  SwitchPanel: the AI services as two levers on a panel, each under its lamp; the first on, the second (the backup) off. Moving parts: ai1, ai1x (its warning), lev1, ai2, lev2.
  Props: paused (the first service shown paused: its lamp red, its lever down).
  Drawn at its own origin (the point on the floor it stands on), so a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks the film animates.
-->
<script lang="ts">
  import Box from '../Box.svelte';
  let { paused = false }: { paused?: boolean } = $props();
  const uid = $props.id();
</script>

<defs>
  <radialGradient id="{uid}-on"><stop offset="0" class="sg1" stop-opacity="1" /><stop offset="1" class="sg1" stop-opacity="0" /></radialGradient>
  <radialGradient id="{uid}-warn"><stop offset="0" class="rd1" stop-opacity="1" /><stop offset="1" class="rd1" stop-opacity="0" /></radialGradient>
</defs>
<g transform="translate(-127 11.5)">
    <!-- the AI services: two levers and their lamps -->
    <Box x={14} y={-84} w={76} d={18} h={52} ramp="ppr" shadow={22}>
      {#snippet onLeft()}
        <rect class="sl1" x="4" y="4" width="68" height="44" rx="3" />
        {#each [[20, 'ai1', 'lev1'], [54, 'ai2', 'lev2']] as [u, lamp, lev] (lamp)}
          <g transform="translate({u} 0)">
            <circle class="sl2" cx="0" cy="11" r="4" />
            <g data-k={lamp as string} opacity={lamp === 'ai1' ? (paused ? 0 : 1) : 0}><circle cx="0" cy="11" r="10" fill="url(#{uid}-on)" /><circle class="sg2" cx="0" cy="11" r="4" /></g>
            {#if lamp === 'ai1'}<g data-k="ai1x" opacity={paused ? 1 : 0}><circle cx="0" cy="11" r="10" fill="url(#{uid}-warn)" /><circle class="rd2" cx="0" cy="11" r="4" /></g>{/if}
            <rect class="sl3" x="-7" y="19" width="14" height="26" rx="7" />
            <g data-k={lev as string} style="transform-box: view-box; transform-origin: 0px 0px; translate: 0 {lamp === 'ai1' ? (paused ? 12 : 0) : 12}px">
              <circle class="shd" opacity="0.25" cx="0.8" cy="26.4" r="5.6" />
              <circle class="ppr" cx="0" cy="25.5" r="5.4" />
              <circle class="lit" cx="-1.6" cy="24" r="1.8" />
            </g>
          </g>
        {/each}
      {/snippet}
    </Box>
</g>
