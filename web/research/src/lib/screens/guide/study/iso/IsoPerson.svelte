<!--
  IsoPerson: a small three-quarter figure for the isometric direction, about 58 units tall, feet at (x, y). Built from
  the iso kit's proportion: 4.5 heads, legs 40 percent, a single eye dot and an ear for direction, no outline. The
  shirt is shaded on the side away from the light whichever way the figure faces (dir), so a mirrored figure is
  still lit from the top left. Arms: near and far are [elbow x, elbow y, hand x, hand y] from the shoulder line;
  the hold snippet draws what the near hand carries, in the figure's own space (before mirroring).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  type Arm = [number, number, number, number];
  let { x, y, dir = 1, shirt = 'sl', pants = 'ink', skin = 'sk1', hair = 'ink', hairStyle = 'short', horns = false, scale = 1.12, near = [-8, -30, -7, -22], far = [8, -30, 8, -22], hold, holdFar }: {
    x: number; y: number; dir?: 1 | -1; shirt?: string; pants?: string; skin?: string; hair?: string; hairStyle?: 'short' | 'bun' | 'long' | 'cap'; horns?: boolean;
    scale?: number; near?: Arm; far?: Arm; hold?: Snippet; holdFar?: Snippet;
  } = $props();
  const shade = $derived(dir === 1 ? 'M3.5 -41 L6 -41 C9.5 -38 9 -32 8 -24 L2.5 -24 C4.8 -30 5 -36 3.5 -41Z' : 'M-3.5 -41 L-6 -41 C-9.5 -38 -9 -32 -8 -24 L-2.5 -24 C-4.8 -30 -5 -36 -3.5 -41Z');
  const arm = (s: number, a: Arm) => `M${s} -38 Q${a[0]} ${a[1]} ${a[2]} ${a[3]}`;
  const pantsFar = $derived(pants === 'ink' ? 'ink' : `${pants}3`);
  const pantsNear = $derived(pants === 'ink' ? 'ink' : `${pants}2`);
</script>

<g transform="translate({x} {y}) scale({dir * scale} {scale})">
  <ellipse class="shd" opacity="0.18" cx={4 * dir} cy="0.5" rx="13" ry="4.2" />
  <path class="{shirt}3 ln" stroke-width="4.6" d={arm(5.5, far)} />
  <circle class={skin} cx={far[2]} cy={far[3]} r="2.3" />
  {#if holdFar}{@render holdFar()}{/if}
  <rect class={pantsFar} x="0.8" y="-25" width="5.6" height="24" rx="2.6" />
  <path class="ink" d="M1 -2.6 h7.6 a2.4 2.4 0 0 1 0 4.8 h-7.6z" />
  <rect class={pantsNear} x="-5.6" y="-25" width="5.8" height="25" rx="2.6" />
  <path class="ink" d="M-5.6 -1 h8 a2.4 2.4 0 0 1 0 4.8 h-8z" />
  <path class="{shirt}2" d="M-8 -24 C-9 -32 -9.5 -38 -6 -41 L6 -41 C9.5 -38 9 -32 8 -24 Z" />
  <path class="{shirt}3" d={shade} />
  <path class="{shirt}1 ln" stroke-width="1.6" opacity="0.8" d={dir === 1 ? "M-6.2 -39 C-7.8 -35 -8 -30.5 -7.3 -26.5" : "M6.2 -39 C7.8 -35 8 -30.5 7.3 -26.5"} />
  <rect class={skin} x="-1.7" y="-45" width="3.4" height="5" />
  <circle class={skin} cx="0.4" cy="-49.5" r="6.2" />
  <path class="shd" opacity="0.12" d="M-1.7 -43.8 h3.4 v1.4 c-1 .6 -2.4 .6 -3.4 0z" />
  {#if hairStyle === 'short'}
    <path class={hair} d="M-6 -48.5 C-6.8 -55 -2 -57.4 1.6 -56.4 C5.2 -55.6 7.2 -53 6.6 -50.6 C3.4 -52.4 0.4 -52.2 -1.6 -50.4 L-2.6 -46.2 C-4.6 -45.8 -5.8 -47 -6 -48.5Z" />
  {:else if hairStyle === 'bun'}
    <circle class={hair} cx="-5.4" cy="-55.6" r="3.4" />
    <path class={hair} d="M-6.2 -48 C-7 -55 -2 -57.4 1.6 -56.4 C5.4 -55.4 7.2 -52.8 6.6 -50.2 C3 -52.6 0.2 -52.4 -1.4 -50.6 L-2.4 -45.8 C-4.6 -45 -6 -46.4 -6.2 -48Z" />
  {:else if hairStyle === 'long'}
    <path class={hair} d="M-6.4 -48 C-7.6 -55.6 -2 -57.6 1.8 -56.6 C5.6 -55.6 7.4 -52.8 6.6 -50 C3 -52.6 0.4 -52.2 -1.2 -50.4 C-1.6 -46 -1 -42.4 -2.2 -39.6 C-5.6 -39.4 -7.6 -42 -6.4 -48Z" />
  {:else}
    <path class={hair} d="M-6.8 -49.4 C-7 -55.4 -2.6 -58 1.4 -57.4 C5 -56.8 6.8 -54.6 6.8 -52 Z" />
    <path class={hair} d="M4 -52.6 h6.4 a1.6 1.6 0 0 1 0 3.2 h-6.8z" />
  {/if}
  {#if horns}<path class="rd3" d="M-4.6 -54.2 l-2.2 -6.4 l5.4 4.2z M2.6 -55.8 l3.4 -5.6 l1.4 5.8z" />{/if}
  <circle class={skin} cx="-2.6" cy="-48.6" r="1.5" />
  <circle class="ink" cx="3.6" cy="-49.4" r="0.95" />
  <path class="{shirt}2 ln" stroke-width="4.6" d={arm(-5.5, near)} />
  <circle class={skin} cx={near[2]} cy={near[3]} r="2.3" />
  {#if hold}{@render hold()}{/if}
</g>
