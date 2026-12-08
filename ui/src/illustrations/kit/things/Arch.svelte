<!--
  Arch: the safety checks. A plum security arch over the belt.
  Its scanning curtain sweeps the items that go through it.
  The lintel has three lamps (money in the pools, holders, the contract) next to a shield.
  A lamp is green when a check passes and red when it fails.
  It is drawn at its own origin (the middle of the floor below it).
  It has two parts, so the coin can go between them: the back pillar, and the curtain, front pillar and lintel.
  Moving parts (data-k): scan, chk1-3-g, chk1-3-r.
  Props: part ('back', 'front' or 'all').
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import { P, pts } from '../iso';
  let { part = 'all' }: { part?: 'back' | 'front' | 'all' } = $props();
  const uid = $props.id();
</script>

{#if part !== 'front'}
  <Box x={-6} y={-36} w={12} d={12} h={74} ramp="pl" shadow={26} />
{/if}
{#if part !== 'back'}
  <defs><linearGradient id="{uid}-curtain" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="sg1" stop-opacity="0.08" /><stop offset="1" class="sg2" stop-opacity="0.42" /></linearGradient></defs>
  <polygon fill="url(#{uid}-curtain)" points={pts(P(0, -24, 12), P(0, 24, 12), P(0, 24, 74), P(0, -24, 74))} />
  <g data-k="scan" style="transform-box: view-box; transform-origin: 0px 0px">
    <polyline class="sg1 ln" stroke-width="2.4" points={pts(P(0, -24, 70), P(0, 24, 70))} />
    <polyline class="lit ln" stroke-width="1" opacity="0.9" points={pts(P(0, -24, 70), P(0, 24, 70))} />
  </g>
  <Box x={-6} y={24} w={12} d={12} h={74} ramp="pl" shadow={26}>
    {#snippet onLeft()}<rect class="pl3" x="3" y="12" width="6" height="26" rx="3" /><circle class="sg2" cx="6" cy="18" r="1.8" /><circle class="pl1" cx="6" cy="26" r="1.8" />{/snippet}
  </Box>
  <Box x={-8} y={-38} z={74} w={16} d={76} h={18} ramp="pl">
    {#snippet onRight()}
      {#each [14, 27, 40] as u, i (u)}
        <circle class="pl3" cx={u} cy="9" r="4.6" />
        <circle class="ink" cx={u} cy="9" r="3.6" opacity="0.55" />
        <circle data-k="chk{i + 1}-g" class="sg1" cx={u} cy="9" r="3.8" opacity="0" />
        <circle data-k="chk{i + 1}-r" class="rd2" cx={u} cy="9" r="3.8" opacity="0" />
      {/each}
      <path class="ppr" d="M60 2.6 l6.4 2 v4 c0 3.6 -3 5.4 -6.4 6.6 c-3.4 -1.2 -6.4 -3 -6.4 -6.6 v-4z" />
      <path class="sg3 ln" stroke-width="1.5" d="M57.4 8.6 l2 2 l3.6 -4" />
    {/snippet}
  </Box>
{/if}
