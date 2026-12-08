<!--
  Coin: the coin of the Guide. It is generic on purpose: it has no mark of a real token.
  It has a milled edge, an inner ring and a plain five-point star.
  Views: stand (on its edge in the isometric kit; its face looks down-left, and its thickness goes back),
  lie (flat on a floor or a stack) and face (front-on, for the close-ups and icons).
  Tones: gold (the coin that we follow), pale (the noise that each source lists), bad (a pale coin with a red cross
  badge: it failed a check), paper (a dashed paper cut-out: practice money). sparkle adds the "new" glints.
  Props: x, y (centre on screen), r, view, tone, sparkle.
-->
<script lang="ts">
  import { star, sparkle as spark } from './shapes';
  let { x = 0, y = 0, r = 20, view = 'stand', tone = 'gold', sparkle = false }: {
    x?: number; y?: number; r?: number; view?: 'stand' | 'lie' | 'face'; tone?: 'gold' | 'pale' | 'bad' | 'paper'; sparkle?: boolean;
  } = $props();
  const ramp = $derived(tone === 'gold' ? 'sa' : 'sl');
  const t = $derived(Math.max(2, Math.round(r / 5)));
  const m = $derived(view === 'stand' ? 'matrix(1 0.5 0 1 0 0)' : view === 'lie' ? 'matrix(1 0.5 -1 0.5 0 0)' : '');
  // Thickness steps in face space: stand goes back (-y in the world), lie goes down, face goes right.
  const step = $derived(view === 'stand' ? [1, -1] : view === 'lie' ? [0.7, 0.7] : [0.55, 0.22]);
  const ticks = $derived(Array.from({ length: 24 }, (_, i) => { const a = (i / 24) * Math.PI * 2; return [Math.cos(a), Math.sin(a)]; }));
  const f = (n: number) => +n.toFixed(2);
</script>

<g transform="translate({x} {y})">
  <g transform={m}>
    {#if tone === 'paper'}
      <circle class="sl1" cx={step[0] * t} cy={step[1] * t} {r} />
      <circle class="ppr" {r} />
      <circle class="sl2 ln" r={r - 1} stroke-width={Math.max(1, r * 0.06)} stroke-dasharray="{f(r * 0.22)} {f(r * 0.16)}" />
      <path class="sl1" d={star(r * 0.42)} />
    {:else}
      {#each Array.from({ length: t }, (_, i) => t - i) as k (k)}
        <circle class="{ramp}3" cx={step[0] * k} cy={step[1] * k} {r} />
      {/each}
      <circle class="{ramp}2" {r} />
      <path class="{ramp}3 ln" stroke-width={Math.max(0.8, r * 0.07)} opacity="0.75"
        d={ticks.map(([c, s]) => `M${f(c * r * 0.8)} ${f(s * r * 0.8)} L${f(c * r * 0.93)} ${f(s * r * 0.93)}`).join(' ')} />
      <circle class="{ramp}1 ln" r={r * 0.66} stroke-width={Math.max(0.8, r * 0.07)} opacity="0.9" />
      <path class="{ramp}3" d={star(r * 0.4)} />
      <path class="{ramp}1" opacity="0.85" d="M0 {f(-r * 0.4)} L{f(-r * 0.12)} {f(-r * 0.13)} L0 0Z" />
      <path class="lit ln" opacity="0.8" stroke-width={Math.max(0.8, r * 0.08)} d="M{f(-r * 0.72)} {f(-r * 0.3)} A{r * 0.78} {r * 0.78} 0 0 1 {f(-r * 0.26)} {f(-r * 0.74)}" />
    {/if}
  </g>
  {#if tone === 'bad'}
    <g transform="translate({f(r * 0.62)} {f(-r * 0.7)})">
      <circle class="rd2" r={f(r * 0.38)} />
      <path class="ppr ln" stroke-width={f(Math.max(1.2, r * 0.1))} d="M{f(-r * 0.14)} {f(-r * 0.14)} L{f(r * 0.14)} {f(r * 0.14)} M{f(r * 0.14)} {f(-r * 0.14)} L{f(-r * 0.14)} {f(r * 0.14)}" />
    </g>
  {/if}
  {#if sparkle}
    <path class="sa2" d={spark(r * 0.32)} transform="translate({f(-r * 1.05)} {f(-r * 0.95)})" />
    <path class="lit" d={spark(r * 0.22)} transform="translate({f(r * 1.15)} {f(-r * 1.2)})" />
    <path class="sa1" d={spark(r * 0.18)} transform="translate({f(r * 1.3)} {f(-r * 0.2)})" />
  {/if}
</g>
