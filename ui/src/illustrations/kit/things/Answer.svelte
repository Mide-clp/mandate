<!--
  Answer: the three answers to a finished deep dive, as big domed buttons.
  Watch (an eye, slate), Reject (a cross, the one red) and Not now (a clock, sand).
  The three are in a row on a small sand app. One answer alone is on its own round pedestal.
  It is drawn at its own origin. Props: kind ('watch', 'reject', 'later' or 'all').
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import Prism from '../Prism.svelte';
  import { P, ngon } from '../iso';
  let { kind = 'all' }: { kind?: 'watch' | 'reject' | 'later' | 'all' } = $props();
  const all = [['watch', 'sl'], ['reject', 'rd'], ['later', 'sa']] as const;
  const one = $derived(all.find(([k]) => k === kind));
  const top = P(0, 0, 22);
</script>

{#snippet face(r: string, s: number)}
  {#if r === 'sl'}<path class="ppr" d="M{-6 * s} -1 c{3 * s} {-4.4 * s} {9 * s} {-4.4 * s} {12 * s} 0 c{-3 * s} {4.4 * s} {-9 * s} {4.4 * s} {-12 * s} 0z" /><circle class="sl3" cy="-1" r={2.2 * s} />
  {:else if r === 'rd'}<path class="ppr ln" stroke-width={2.8 * s} d="M{-3.6 * s} {-4.6 * s} l{7.2 * s} {7.2 * s} M{3.6 * s} {-4.6 * s} l{-7.2 * s} {7.2 * s}" />
  {:else}<circle class="sa3 ln" cy="-1" r={5 * s} stroke-width={1.7 * s} /><path class="sa3 ln" stroke-width={1.7 * s} d="M0 {-1 - 3 * s} V-1 l{2.2 * s} {1.6 * s}" />{/if}
{/snippet}

{#if one}
  <Prism shape={ngon(0, 0, 22, 36)} z={0} h={20} ramp="sa" top="sa1" band={3} bandClass="sa2" />
  <g transform="translate({top[0]} {top[1]})">
    <ellipse class="ink" cx="2" cy="2" rx="17" ry="8.6" opacity="0.18" />
    <path class="{one[1]}3" d="M-15 0 v-7 a15 7.5 0 0 1 30 0 v7 a15 7.5 0 0 1 -30 0z" />
    <ellipse class="{one[1]}{one[1] === 'sa' ? 1 : 2}" cx="0" cy="-7" rx="15" ry="7.5" />
    <g transform="translate(0 -20)"><circle class="{one[1]}{one[1] === 'sa' ? 1 : 2}" r="11" /><circle class="{one[1]}3 ln" r="11" stroke-width="1.4" />{@render face(one[1], 1.1)}</g>
  </g>
{:else}
  <Box x={-49} y={-14} w={98} d={28} h={26} ramp="sa" shadow={18}>
    {#snippet onLeft()}
      {#each all as [k, r], i (k)}
        <g transform="translate({19 + i * 30} 13)">
          <ellipse class="ink" cx="1" cy="1.6" rx="10.6" ry="6" opacity="0.2" />
          <circle class="{r}3" r="11" />
          <circle class="{r}{r === 'sa' ? 1 : 2}" cy="-1" r="9.4" />
          {@render face(r, 1)}
        </g>
      {/each}
    {/snippet}
  </Box>
{/if}
