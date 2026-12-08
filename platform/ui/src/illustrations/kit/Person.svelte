<!--
  Person: one character of the cast of the Guide. The feet are at (x, y). It is 150 units tall at scale 1.
  It uses the parts of the Storybook kit, with mix-and-match construction.
  Thus the same person can stand in the isometric scenes (three-quarter, small scale) and in the front-on
  close-ups (large scale).
  It has no outlines. Each part is a fill.
  The side away from the light (top left) gets the shade of the ramp, in each direction that the figure faces (dir).
  The face has a shade crescent.
  Hair, clothing layer, glasses, brows and mouth (mood) give the personality. The items in the hands give the role.
  Limbs are [knee or elbow x, y, foot or hand x, y], in the space of the figure, from the hip or shoulder line.
  Animation hooks (for the film timeline): when k is set, the groups have data-k = `${k}-body`, `${k}-head`,
  `${k}-eyes`, `${k}-armN`, `${k}-armF`, `${k}-m1` and `${k}-m2` (the brows and mouth of the second mood, hidden at rest).
  Nothing here moves by itself.
  Snippets: hold (in front of the near hand), holdF (behind, with the far hand), back (behind everything).
  hideN (hideF) omits the near (far) arm, for a scene that draws its own jointed arm (Arm.svelte).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  type Limb = [number, number, number, number];
  export type Mood = 'smile' | 'focus' | 'smirk' | 'calm' | 'wonder' | 'grin' | 'worried' | 'surprised' | 'stern';
  export type Hair = 'crop' | 'bun' | 'long' | 'curly' | 'cap' | 'swoop' | 'wrap' | 'locs' | 'bob';
  let {
    x = 0, y = 0, dir = 1, scale = 1, shirt = 'sl', pants = 'sl', skin = 'sk2', hair = 'ink', hairStyle = 'crop', hairTone,
    mood = 'smile', mood2, glasses = false, horns = false, beard = false, layer, layerTone = 'sa', lower = 'pants', collar = false,
    armN = [-14, -86, -12, -64], armF = [14, -86, 13, -64], legN = [-5, -34, -6, 0], legF = [6, -34, 8, 0],
    k, hideN = false, hideF = false, hold, holdF, back,
  }: {
    x?: number; y?: number; dir?: 1 | -1; scale?: number; shirt?: string; pants?: string; skin?: string; hair?: string; hairStyle?: Hair; hairTone?: string;
    mood?: Mood; mood2?: Mood; glasses?: boolean; horns?: boolean; beard?: boolean; layer?: 'jacket' | 'vest' | 'cardigan'; layerTone?: string;
    lower?: 'pants' | 'skirt'; collar?: boolean; armN?: Limb; armF?: Limb; legN?: Limb; legF?: Limb;
    k?: string; hideN?: boolean; hideF?: boolean; hold?: Snippet; holdF?: Snippet; back?: Snippet;
  } = $props();
  const pN = $derived(pants === 'ink' ? 'ink' : `${pants}2`);
  const pF = $derived(pants === 'ink' ? 'ink' : `${pants}3`);
  // Sleeves use the jacket or cardigan colour. A vest keeps the shirt colour.
  const sleeve = $derived(layer && layer !== 'vest' ? layerTone : shirt);
  const wrapTone = $derived(hairTone ?? 'pl');
  const m = (p: string) => (dir === 1 ? p : p.replace(/(-?\d+\.?\d*) (-?\d+\.?\d*)/g, (_, a, b) => `${-a} ${b}`));
  const torso = 'M-12 -111.6 Q0 -115.4 12 -111.6 C15.4 -100 14.6 -80 11.4 -63 L-11.4 -63 C-14.6 -80 -15.4 -100 -12 -111.6Z';
  const shade = $derived(m('M4 -113 Q9 -112.6 12 -111.6 C15.4 -100 14.6 -80 11.4 -63 L3 -63 C7 -80 7.4 -100 4 -113Z'));
  const seg = (a: number, b: number, c: number, d: number) => `M${a} ${b} L${c} ${d}`;
  const ang = (l: Limb) => (Math.atan2(l[3] - l[1], l[2] - l[0]) * 180) / Math.PI;
  const id = (s: string) => (k ? `${k}-${s}` : undefined);
  const brows: Record<Mood, string> = {
    smile: 'M2 -141 q2.4 -1.6 4.6 -0.4 M9.4 -141.4 q2.4 -1.2 4.4 0.4',
    calm: 'M2 -140.6 h4.6 M9.4 -140.8 h4.4',
    focus: 'M2 -141.8 l4.6 1.4 M9.4 -140.4 l4.4 -1.4',
    smirk: 'M2 -142 q2.4 -1.8 4.6 -0.2 M9.4 -140.2 h4.4',
    wonder: 'M2 -142.6 q2.4 -2 4.6 -0.6 M9.4 -143 q2.4 -1.6 4.4 0.4',
    grin: 'M2 -141.2 q2.4 -1.6 4.6 -0.4 M9.4 -141.6 q2.4 -1.2 4.4 0.4',
    worried: 'M2 -140.4 l4.6 -1.6 M9.4 -142 l4.4 1.4',
    surprised: 'M2 -143.4 q2.4 -2.2 4.6 -0.8 M9.4 -143.8 q2.4 -1.8 4.4 0.6',
    stern: 'M2 -142.2 l4.8 1.8 M9.2 -140.4 l4.6 -1.8',
  };
  const mouths: Record<Mood, string> = {
    smile: 'M5.4 -127.6 q3 2.6 6 0',
    calm: 'M6 -127 h4.4',
    focus: 'M6.2 -127.2 q2.2 -0.8 4.2 0',
    smirk: 'M5.6 -127 q3.4 1.2 6 -1.8',
    wonder: 'M8 -128.4 a1.8 2.2 0 1 0 0.1 0',
    grin: 'M5 -128.4 q3.4 4.4 7 0z',
    worried: 'M5.8 -126.4 q2.6 -1.6 5 0.2',
    surprised: 'M8.2 -129 a2.2 2.8 0 1 0 0.1 0',
    stern: 'M6 -126.8 h4.6',
  };
  const filled = (md: Mood) => md === 'grin' || md === 'wonder' || md === 'surprised';
</script>

{#snippet face(md: Mood)}
  <path class="ink ln" stroke-width="1.5" d={brows[md]} />
  <path class={filled(md) ? 'ink' : 'ink ln'} stroke-width="1.5" d={mouths[md]} />
{/snippet}

{#snippet arm(l: Limb, sx: number, tone: string, near: boolean)}
  <path class="{tone}{near ? 2 : 3} ln" stroke-width={near ? 9 : 8.6} d={seg(sx, -106, l[0], l[1])} />
  <path class="{tone}{near ? 2 : 3} ln" stroke-width={near ? 7.6 : 7.2} d={seg(l[0], l[1], l[2], l[3])} />
  <g transform="translate({l[2]} {l[3]}) rotate({ang(l).toFixed(1)})">
    <ellipse class={skin} cx="1.6" cy="0" rx="5" ry="4.1" />
    <ellipse class={skin} cx="0.8" cy="-3.2" rx="2.2" ry="1.7" />
    {#if !near}<ellipse class="shd" opacity="0.14" cx="1.6" cy="0" rx="5" ry="4.1" />{/if}
  </g>
{/snippet}

<g transform="translate({x} {y}) scale({dir * scale} {scale})">
  <g data-k={id('body')}>
    {#if back}{@render back()}{/if}
    <ellipse class="shd" opacity="0.16" cx={3 * dir} cy="1.5" rx="22" ry="4.4" />
    <!-- The far arm and the far leg, in the shade. -->
    {#if !hideF}
      <g data-k={id('armF')} style="transform-box: view-box; transform-origin: 9px -106px">
        {@render arm(armF, 9, sleeve, false)}
        {#if holdF}{@render holdF()}{/if}
      </g>
    {/if}
    {#if lower === 'skirt'}
      <path class="sk3 ln" stroke-width="6.4" d={seg(5, -40, legF[2], legF[3] - 3)} />
      <path class="{skin} ln" stroke-width="6.6" d={seg(-5, -40, legN[2], legN[3] - 3)} />
    {:else}
      <path class="{pF} ln" stroke-width="10.4" d="M5 -64 Q{legF[0]} {legF[1]} {legF[2]} {legF[3]}" />
      <path class="{pN} ln" stroke-width="10.8" d="M-5 -64 Q{legN[0]} {legN[1]} {legN[2]} {legN[3]}" />
    {/if}
    <path class="ink" d="M{legF[2] - 4} {legF[3] - 4.6} h9.4 a4.6 4.6 0 0 1 0 9.2 h-9.4z" />
    <path class="ink" d="M{legN[2] - 4.6} {legN[3] - 4.2} h10 a4.6 4.6 0 0 1 0 9.2 h-10z" />
    {#if lower === 'skirt'}
      <path class={pN} d="M-11.6 -70 h23.2 l6 34 q-17.6 4 -35.2 0z" />
      <path class={pF} d={m('M3 -70 h8.6 l6 34 q-5 1.2 -10 1.4z')} />
    {:else}
      <path class={pN} d="M-11.4 -72 h22.8 v9 a4 4 0 0 1 -4 4 h-14.8 a4 4 0 0 1 -4 -4z" />
    {/if}
    <!-- The torso and the clothing layer. -->
    {#if layer}
      <path class="{layerTone}2" d={torso} />
      <path class="{layerTone}3" d={shade} />
      {#if layer === 'vest'}
        <path class="{shirt}2" d={m('M-2 -113.6 L5 -113.6 L5 -92 L1.5 -88 L-2 -92Z')} />
      {:else}
        <path class="{shirt}2" d={m('M-2.4 -113.6 L5.6 -113.6 L3.8 -96 L1.6 -92 L-0.6 -96Z')} />
        <path class="{layerTone}3" opacity="0.8" d={m('M-2.4 -113.6 L1.4 -104 L-1.2 -100 L-3.6 -112.6Z')} />
        <path class="{layerTone}1" opacity="0.7" d={m('M5.6 -113.6 L2.2 -104 L4.6 -100 L7 -112.4Z')} />
        {#if layer === 'cardigan'}{#each [-96, -86, -76] as by (by)}<circle class="{layerTone}1" cx={dir === 1 ? 4.2 : -4.2} cy={by} r="1.2" />{/each}{/if}
      {/if}
      <path class="{layerTone}1" opacity="0.5" d={m('M-11 -108 C-13 -98 -12.8 -86 -11 -76 C-12 -88 -11.4 -100 -9 -110z')} />
    {:else}
      <path class="{shirt}2" d={torso} />
      <path class="{shirt}3" d={shade} />
      <path class="{shirt}1" opacity="0.55" d={m('M-11 -108 C-13 -98 -12.8 -86 -11 -76 C-12 -88 -11.4 -100 -9 -110z')} />
    {/if}
    <!-- The neck. -->
    <rect class={skin} x="-3.6" y="-120" width="7.6" height="10" rx="2" />
    <path class="shd" opacity="0.15" d="M-3.6 -116 h7.6 v3 q-3.8 2 -7.6 0z" />
    <path class={skin} d="M-4.4 -113.4 L0.4 -107 L4.8 -113.4z" />
    {#if collar}<path class="ppr" d={m('M-5 -114 L0.4 -108.6 L-1.4 -106 L-6.6 -111.6Z M5.6 -114 L0.8 -108.6 L3 -106 L7.6 -111.4Z')} />{/if}
    <!-- The head. It is a little large, so that it looks friendly. -->
    <g transform="translate(0 -116) scale(1.12) translate(0 116)">
      <g data-k={id('head')} style="transform-box: view-box; transform-origin: 0px -116px">
        {#if hairStyle === 'long' || hairStyle === 'locs'}
          <path class={hair} d="M-10 -136 C-13 -124 -12 -112 -9 -104 C-4 -103 1 -105 2 -110 L2 -128z" />
        {/if}
        {#if hairStyle === 'locs'}
          {#each [[-9, -104], [-5, -102], [-1, -104]] as [lx, ly] (lx)}<rect class={hair} x={lx - 1.8} y={ly - 26} width="3.6" height="26" rx="1.8" />{/each}
        {/if}
        <ellipse class={skin} cx="3" cy="-134" rx="11.2" ry="12.6" />
        <ellipse class="shd" opacity="0.14" cx="3" cy="-134" rx="11.2" ry="12.6" />
        <ellipse class={skin} cx={3 - 2.4 * dir} cy="-134.6" rx="10.2" ry="12" />
        <circle class={skin} cx="-7" cy="-132" r="3.2" />
        <path class="shd" opacity="0.12" d="M-8 -133 a2 2 0 0 0 2 3" />
        <path class="{skin} ln" stroke-width="2.2" d="M13.6 -135 l2.2 4.6 l-2.4 0.6" />
        {#if beard}<path class={hair} d="M-6.4 -131 C-6 -122 -1 -120.6 4 -120.8 C9 -121 13 -123.4 13.6 -128 C11 -125.6 9.6 -124.6 8 -125 L5 -125.4 C2.6 -126 -1.4 -127 -6.4 -131Z" />{/if}
        {#if hairStyle === 'crop'}
          <path class={hair} d="M-8.6 -132 C-11 -144 -4 -150.6 4.4 -149.6 C11.8 -149 15.6 -144.4 14.4 -139.6 C9 -142.6 3 -142 -1.6 -139.4 L-4.4 -131 C-6.4 -130.4 -8 -130.8 -8.6 -132Z" />
        {:else if hairStyle === 'swoop'}
          <path class={hair} d="M-8.8 -130 C-12 -145 -2 -152.6 7 -150.6 C14 -149 17.8 -143 15 -137 C12 -141.4 6 -143.6 1.4 -141.8 C-1 -139 -3 -134 -4.6 -129.8 C-6.6 -129 -8.4 -129.2 -8.8 -130Z" />
        {:else if hairStyle === 'bun'}
          <circle class={hair} cx="-6" cy="-147" r="6.4" />
          <path class={hair} d="M-9 -130 C-11.4 -144 -3.6 -150.4 4.6 -149.6 C12 -148.8 15.6 -144 14.6 -139 C9.6 -142.6 3.4 -142.6 -1 -140 L-3.6 -130 C-5.6 -129 -8 -128.8 -9 -130Z" />
        {:else if hairStyle === 'long' || hairStyle === 'locs'}
          <path class={hair} d="M-9.6 -128 C-13 -146 -3 -151.8 5 -150.6 C12.6 -149.6 16.4 -144 14.6 -138.4 C9.2 -142.6 3.2 -142.2 -0.4 -139.6 C-1.4 -134 -2 -130 -3.6 -127 C-6 -126 -8.6 -126.4 -9.6 -128Z" />
        {:else if hairStyle === 'bob'}
          <path class={hair} d="M-10.4 -124 C-14 -146 -3 -152 5 -150.8 C13 -149.6 17 -143.6 15 -137.4 C9 -142.4 3 -142 -0.6 -139.6 C-1 -133 -1.6 -127 -3.4 -122.6 C-6.4 -121.4 -9.4 -122 -10.4 -124Z" />
        {:else if hairStyle === 'curly'}
          {#each [[-7, -140, 6], [-2, -146, 6.4], [5, -148, 6.4], [11, -144, 5.6], [-8, -132, 5], [14, -139, 3.6]] as [cx, cy, r] (`${cx}${cy}`)}<circle class={hair} {cx} {cy} {r} />{/each}
        {:else if hairStyle === 'wrap'}
          <path class="{wrapTone}2" d="M-10.4 -128 C-13 -147 -3 -154 6 -152.4 C13.4 -151 17 -145.6 15.4 -139.6 C10 -141.4 4 -141.6 -0.6 -140 C-2 -136 -3 -132 -4 -126 C-6.6 -124.6 -9.6 -125.4 -10.4 -128Z" />
          <path class="{wrapTone}3" d="M-10 -130 C-10.6 -142 -6 -148 -1 -150 C-4 -145 -5.4 -137 -4 -126 C-6.6 -124.6 -9.6 -125.4 -10 -130Z" />
          <path class="{wrapTone}1" opacity="0.7" d="M-2 -148.6 C3 -151 10 -149.4 13 -145 C8 -147 3 -147.4 -2 -145.6Z" />
          <ellipse class="{wrapTone}2" cx="-9.6" cy="-150" rx="5.4" ry="4.4" />
          <ellipse class="{wrapTone}3" cx="-10.6" cy="-149" rx="3" ry="2.4" />
        {:else}
          <path class={hair} d="M-9.2 -136 C-9.6 -147 -2 -152 5.2 -151.2 C12 -150.4 15.4 -146 15 -140.4 Z" />
          <path class={hair} d="M8 -141.6 h12.6 a2.6 2.6 0 0 1 0 5.2 h-13z" />
          <path class={hair} d="M-9 -137 C-10.4 -134 -9.6 -130.6 -7.6 -129.4 L-5.4 -136z" />
        {/if}
        {#if horns}<path class="rd3" d="M-5 -146 C-8 -150 -9.4 -154 -9 -158.6 C-6 -156 -3 -152.6 -1 -149.4z M8.4 -148.4 C10.6 -152 13 -155 16.6 -157 C16.6 -152.4 15.4 -149 13.6 -146.4z" />{/if}
        <!-- The face. -->
        <circle class="rd1" opacity="0.55" cx="11.6" cy="-129.6" r="2.8" />
        <g data-k={id('eyes')} style="transform-box: fill-box; transform-origin: center">
          <ellipse class="ink" cx="4.6" cy="-135.6" rx="1.45" ry="1.7" /><ellipse class="ink" cx="11.8" cy="-135.8" rx="1.35" ry="1.6" />
          <circle class="lit" cx="5.1" cy="-136.2" r="0.45" /><circle class="lit" cx="12.2" cy="-136.4" r="0.42" />
        </g>
        <g data-k={id('m1')}>{@render face(mood)}</g>
        {#if mood2}<g data-k={id('m2')} opacity="0">{@render face(mood2)}</g>{/if}
        {#if glasses}<path class="ink ln" stroke-width="1.2" d="M1 -135.6 a3.6 3.6 0 1 0 7.2 0 a3.6 3.6 0 1 0 -7.2 0 M8.2 -135.6 h0.8 M9 -135.6 a3.4 3.4 0 1 0 6.8 0 a3.4 3.4 0 1 0 -6.8 0 M1 -135.6 l-7 -1" />{/if}
      </g>
    </g>
    <!-- The near arm and what it holds. -->
    {#if !hideN}
      <g data-k={id('armN')} style="transform-box: view-box; transform-origin: -9px -106px">
        {@render arm(armN, -9, sleeve, true)}
        {#if hold}{@render hold()}{/if}
      </g>
    {/if}
  </g>
</g>
