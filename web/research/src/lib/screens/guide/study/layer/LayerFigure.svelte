<!--
  LayerFigure: a cut-paper figure for the layered direction, base at (x, y), about 92 units tall at scale 1. A bell
  of a body and a round head, each cut from one gradient sheet (lit top left), a hair cut on top, a single eye and a
  nose notch for direction, no outline; the soft drop shadow comes from the layer it sits on. Arms are paper strips:
  [elbow x, y, hand x, y] from the shoulder. Snippet hold draws what the near hand carries.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  type Arm = [number, number, number, number];
  let { x, y, uid, dir = 1, scale = 1, body = 'sl', skin = 'sk2', hair = 'ink', cut = 'crop', horns = false, armN, armF, hold }: {
    x: number; y: number; uid: string; dir?: 1 | -1; scale?: number; body?: string; skin?: string; hair?: string;
    cut?: 'crop' | 'bun' | 'long' | 'curly' | 'cap'; horns?: boolean; armN?: Arm; armF?: Arm; hold?: Snippet;
  } = $props();
  const arm = (sx: number, a: Arm) => `M${sx} -58 Q${a[0]} ${a[1]} ${a[2]} ${a[3]}`;
</script>

<g transform="translate({x} {y}) scale({dir * scale} {scale})">
  {#if armF}<path class="{body}3 ln" stroke-width="11" d={arm(10, armF)} /><circle class={skin} cx={armF[2]} cy={armF[3]} r="5.4" />{/if}
  <path fill="url(#{uid}-{dir === 1 ? 'g' : 'm'}-{body})" d="M-24 0 C-24 -28 -22 -52 -12 -62 Q0 -68 12 -62 C22 -52 24 -28 24 0Z" />
  <path class="{body}3" opacity="0.55" d={dir === 1 ? 'M8 -63 C20 -52 22 -28 22 0 H12 C14 -24 14 -46 8 -63Z' : 'M-8 -63 C-20 -52 -22 -28 -22 0 H-12 C-14 -24 -14 -46 -8 -63Z'} />
  <rect class={skin} x="-4" y="-72" width="8" height="10" rx="3" />
  <circle class={skin} cx="2" cy="-82" r="13" />
  <path class="shd" opacity="0.1" d={dir === 1 ? "M8 -94 a13 13 0 0 1 -2 24 a15 15 0 0 0 2 -24z" : "M-4 -94 a13 13 0 0 0 2 24 a15 15 0 0 1 -2 -24z"} />
  {#if cut === 'crop'}<path class={hair} d="M-11 -80 C-13 -94 -4 -98 4 -97 C12 -96 16 -91 15 -86 C9 -89 2 -89 -2 -86 L-5 -78 C-8 -77 -10 -78 -11 -80Z" />
  {:else if cut === 'bun'}<circle class={hair} cx="-8" cy="-96" r="6" /><path class={hair} d="M-11 -79 C-13 -94 -4 -98 4 -97 C12 -96 16 -91 15 -86 C9 -89 2 -89 -2 -86 L-4 -76 C-7 -75 -10 -76 -11 -79Z" />
  {:else if cut === 'long'}<path class={hair} d="M-12 -76 C-15 -95 -4 -99 5 -97.6 C13 -96.4 17 -91 15 -85 C9 -89 2 -88.6 -1 -86 C-2 -78 -1 -70 -4 -62 C-10 -62 -14 -66 -12 -76Z" />
  {:else if cut === 'curly'}{#each [[-8, -88, 6], [-3, -94, 6.4], [5, -96, 6.4], [12, -91, 5.6], [-10, -80, 5]] as [cx, cy, r] (`${cx}${cy}`)}<circle class={hair} {cx} {cy} {r} />{/each}
  {:else}<path class={hair} d="M-11 -84 C-11 -95 -3 -99 4 -98.6 C11 -98 15 -94 15 -88Z" /><path class={hair} d="M8 -89 h12 a2.6 2.6 0 0 1 0 5.2 h-12.4z" />{/if}
  {#if horns}<path class="rd3" d="M-6 -93 l-5 -11 l9.4 6.6z M8 -95.4 l6.4 -10 l2 11z" />{/if}
  <circle class="ink" cx="9" cy="-83" r="1.6" />
  <path class={skin} d="M14.4 -84 l3 4 l-3 1z" />
  {#if armN}<path class="{body}2 ln" stroke-width="11.4" d={arm(-10, armN)} /><circle class={skin} cx={armN[2]} cy={armN[3]} r="5.6" />{/if}
  {#if hold}{@render hold()}{/if}
</g>
