<!--
  FlatPerson: a character for the flat editorial direction, feet at (x, y), 150 units tall at scale 1. Proportion
  about 6.5 heads (stylised, slightly long in the body, after Humaaans' mix-and-match construction), no outlines:
  every part is a fill, the side away from the light (top left) takes the ramp's shade, whichever way the figure
  faces (dir). Personality comes from hair, glasses, the brows and the mouth (mood), and the pose.
  Limbs are [knee or elbow x, y, foot or hand x, y], measured from the hip or shoulder line in the figure's own space.
  Snippets: hold (drawn in front of the near hand, in the figure's space), back (behind everything, e.g. a chair).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  type Limb = [number, number, number, number];
  type Mood = 'smile' | 'focus' | 'smirk' | 'calm' | 'wonder' | 'grin';
  let {
    x, y, dir = 1, scale = 1, shirt = 'sl', pants = 'ink', skin = 'sk2', hair = 'ink', hairStyle = 'crop', mood = 'smile',
    glasses = false, horns = false, sleeves = 'long', armN = [-14, -86, -12, -64], armF = [14, -86, 13, -64],
    legN = [-5, -34, -6, 0], legF = [6, -34, 8, 0], hold, back,
  }: {
    x: number; y: number; dir?: 1 | -1; scale?: number; shirt?: string; pants?: string; skin?: string; hair?: string;
    hairStyle?: 'crop' | 'bun' | 'long' | 'curly' | 'cap' | 'swoop'; mood?: Mood; glasses?: boolean; horns?: boolean;
    sleeves?: 'long' | 'short'; armN?: Limb; armF?: Limb; legN?: Limb; legF?: Limb; hold?: Snippet; back?: Snippet;
  } = $props();
  const pantsN = $derived(pants === 'ink' ? 'ink' : `${pants}2`);
  const pantsF = $derived(pants === 'ink' ? 'ink' : `${pants}3`);
  const m = (p: string) => (dir === 1 ? p : p.replace(/(-?\d+\.?\d*) (-?\d+\.?\d*)/g, (_, a, b) => `${-a} ${b}`));
  const shade = $derived(m('M4 -113 Q9 -112.6 12 -111.6 C15.4 -100 14.6 -80 11.4 -63 L3 -63 C7 -80 7.4 -100 4 -113Z'));
  const limb = (sx: number, sy: number, l: Limb) => `M${sx} ${sy} Q${l[0]} ${l[1]} ${l[2]} ${l[3]}`;
  const brows: Record<Mood, string> = {
    smile: 'M2 -140.6 q2.4 -1.6 4.6 -0.4 M9.4 -141 q2.4 -1.2 4.4 0.4',
    calm: 'M2 -140.4 h4.6 M9.4 -140.6 h4.4',
    focus: 'M2 -141.6 l4.6 1.4 M9.4 -140.2 l4.4 -1.4',
    smirk: 'M2 -141.8 q2.4 -1.8 4.6 -0.2 M9.4 -140 h4.4',
    wonder: 'M2 -142.4 q2.4 -2 4.6 -0.6 M9.4 -142.8 q2.4 -1.6 4.4 0.4',
    grin: 'M2 -141 q2.4 -1.6 4.6 -0.4 M9.4 -141.4 q2.4 -1.2 4.4 0.4',
  };
  const mouths: Record<Mood, string> = {
    smile: 'M5.4 -127.6 q3 2.4 6 0',
    calm: 'M6 -127 h4.4',
    focus: 'M6.2 -127.2 q2.2 -0.8 4.2 0',
    smirk: 'M5.6 -127 q3.4 1.2 6 -1.6',
    wonder: 'M8 -127.6 a1.8 2.2 0 1 0 0.1 0',
    grin: 'M5 -128.4 q3.4 4 7 0z',
  };
</script>

<g transform="translate({x} {y}) scale({dir * scale} {scale})">
  {#if back}{@render back()}{/if}
  <ellipse class="shd" opacity="0.16" cx={2 * dir} cy="1.5" rx="24" ry="4.5" />
  <!-- far arm and far leg, in the shade -->
  <path class="{shirt}3 ln" stroke-width="8.6" d={limb(9, -106, [armF[0], armF[1], armF[0], armF[1]])} />
  <path class="{sleeves === 'long' ? `${shirt}3` : skin} ln" stroke-width="7" d={limb(armF[0], armF[1], [(armF[0] + armF[2]) / 2, (armF[1] + armF[3]) / 2, armF[2], armF[3]])} />
  <circle class={skin} cx={armF[2]} cy={armF[3]} r="4.4" />
  <path class="{pantsF} ln" stroke-width="10.4" d={limb(5, -64, legF)} />
  <path class="ink" d="M{legF[2] - 4} {legF[3] - 4.6} h9.4 a4.6 4.6 0 0 1 0 9.2 h-9.4z" />
  <path class="{pantsN} ln" stroke-width="10.8" d={limb(-5, -64, legN)} />
  <path class="ink" d="M{legN[2] - 4.6} {legN[3] - 4.2} h10 a4.6 4.6 0 0 1 0 9.2 h-10z" />
  <path class={pantsN} d="M-11.4 -72 h22.8 v9 a4 4 0 0 1 -4 4 h-14.8 a4 4 0 0 1 -4 -4z" />
  <!-- torso -->
  <path class="{shirt}2" d="M-12 -111.6 Q0 -115.4 12 -111.6 C15.4 -100 14.6 -80 11.4 -63 L-11.4 -63 C-14.6 -80 -15.4 -100 -12 -111.6Z" />
  <path class="{shirt}3" d={shade} />
  <path class="{shirt}1" opacity="0.55" d={m('M-11 -108 C-13 -98 -12.8 -86 -11 -76 C-12 -88 -11.4 -100 -9 -110z')} />
  <!-- neck and head -->
  <rect class={skin} x="-3.6" y="-120" width="7.6" height="10" rx="2" />
  <path class="shd" opacity="0.14" d="M-3.6 -116 h7.6 v3 q-3.8 2 -7.6 0z" />
  <path class={skin} d="M-4.4 -113.4 L0.4 -106 L4.8 -113.4z" />
  <g class="head">
  <ellipse class={skin} cx="3" cy="-134" rx="11.2" ry="12.6" />
  <ellipse class="shd" opacity="0.13" cx="3" cy="-134" rx="11.2" ry="12.6" />
  <ellipse class={skin} cx={3 - 2.4 * dir} cy="-134.6" rx="10.2" ry="12" />
  <circle class={skin} cx="-7" cy="-132" r="3.2" />
  <path class="{skin} ln" stroke-width="2.2" d="M13.6 -135 l2.2 4.6 l-2.4 0.6" />
  {#if hairStyle === 'crop'}
    <path class={hair} d="M-8.6 -132 C-11 -144 -4 -150.6 4.4 -149.6 C11.8 -149 15.6 -144.4 14.4 -139.6 C9 -142.6 3 -142 -1.6 -139.4 L-4.4 -131 C-6.4 -130.4 -8 -130.8 -8.6 -132Z" />
  {:else if hairStyle === 'swoop'}
    <path class={hair} d="M-8.8 -130 C-12 -145 -2 -152.6 7 -150.6 C14 -149 17.8 -143 15 -137 C12 -141.4 6 -143.6 1.4 -141.8 C-1 -139 -3 -134 -4.6 -129.8 C-6.6 -129 -8.4 -129.2 -8.8 -130Z" />
  {:else if hairStyle === 'bun'}
    <circle class={hair} cx="-6" cy="-147" r="6.4" />
    <path class={hair} d="M-9 -130 C-11.4 -144 -3.6 -150.4 4.6 -149.6 C12 -148.8 15.6 -144 14.6 -139 C9.6 -142.6 3.4 -142.6 -1 -140 L-3.6 -130 C-5.6 -129 -8 -128.8 -9 -130Z" />
  {:else if hairStyle === 'long'}
    <path class={hair} d="M-9.6 -128 C-13 -146 -3 -151.8 5 -150.6 C12.6 -149.6 16.4 -144 14.6 -138.4 C9.2 -142.6 3.2 -142.2 -0.4 -139.6 C-1.4 -130 -0.4 -120 -2.6 -110 C-8 -109 -13 -113 -9.6 -128Z" />
  {:else if hairStyle === 'curly'}
    {#each [[-7, -140, 6], [-2, -146, 6.4], [5, -148, 6.4], [11, -144, 5.6], [-8, -132, 5]] as [cx, cy, r] (`${cx}${cy}`)}<circle class={hair} {cx} {cy} {r} />{/each}
  {:else}
    <path class={hair} d="M-9.2 -136 C-9.6 -147 -2 -152 5.2 -151.2 C12 -150.4 15.4 -146 15 -140.4 Z" />
    <path class={hair} d="M8 -141.6 h12.6 a2.6 2.6 0 0 1 0 5.2 h-13z" />
    <path class={hair} d="M-9 -137 C-10.4 -134 -9.6 -130.6 -7.6 -129.4 L-5.4 -136z" />
  {/if}
  {#if horns}<path class="rd3" d="M-5 -146 l-5 -11 l9.4 6.6z M8.6 -148.4 l6.4 -10 l2 11z" />{/if}
  <!-- face -->
  <circle class="rd1" opacity="0.5" cx="11.4" cy="-129.4" r="2.8" />
  <g class="eyes"><circle class="ink" cx="4.4" cy="-135.6" r="1.4" /><circle class="ink" cx="11.6" cy="-135.8" r="1.3" /></g>
  <path class="ink ln" stroke-width="1.4" d={brows[mood]} />
  <path class="ink {mood === 'grin' ? 'grin' : 'ln'}" stroke-width="1.4" d={mouths[mood]} />
  {#if glasses}<path class="ink ln" stroke-width="1.2" d="M1 -135.6 a3.6 3.6 0 1 0 7.2 0 a3.6 3.6 0 1 0 -7.2 0 M8.2 -135.6 h0.8 M9 -135.6 a3.4 3.4 0 1 0 6.8 0 a3.4 3.4 0 1 0 -6.8 0 M1 -135.6 l-7 -1" />{/if}
  </g>
  <!-- near arm -->
  <path class="{shirt}2 ln" stroke-width="8.8" d={limb(-9, -106, [armN[0], armN[1], armN[0], armN[1]])} />
  <path class="{sleeves === 'long' ? `${shirt}2` : skin} ln" stroke-width="7.2" d={limb(armN[0], armN[1], [(armN[0] + armN[2]) / 2, (armN[1] + armN[3]) / 2, armN[2], armN[3]])} />
  <circle class={skin} cx={armN[2]} cy={armN[3]} r="4.6" />
  {#if hold}{@render hold()}{/if}
</g>

<style>
  .grin { stroke: none; }
  .head { transform-box: view-box; transform-origin: 0 -116px; }
  .eyes { transform-box: fill-box; transform-origin: center; }
</style>
