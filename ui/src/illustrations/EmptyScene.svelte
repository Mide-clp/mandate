<!--
  EmptyScene: the cleared Needs you state (component-effects-studio "Engraved full-bleed scene"; the operator's
  Meridian prompt). A pen-and-ink engraving of a train crossing a stone viaduct, drawn in currentColor and printed
  onto the paper (multiply in paper, screen in night), with a caption naming what happens next. The train crosses
  every 16 s, wheels turn, smoke puffs; everything pauses while the scene is off screen and under reduced motion the
  train stands mid-bridge. Only shown when nothing waits on the operator.
  Shared by platform/ui (decision D23): the caption is optional so the scene can sit in Empty's scene slot (which
  prints the copy itself), the pattern ids are unique per instance, and the console's own Motion setting
  (data-motion reduced or none) stands the train mid-bridge too.
  Props: heading, line (the empty state's copy, composed elsewhere; leave both out inside Empty).
-->
<script lang="ts">
  import { onMount } from 'svelte';
  let { heading = '', line = '' }: { heading?: string; line?: string } = $props();
  const uid = $props.id();
  const h = `${uid}-hatch`, h2 = `${uid}-hatch2`, course = `${uid}-course`, water = `${uid}-water`;
  const deck = 172, base = 262, n = 9, span = 1200 / n, pw = 16, spring = 214, r = (span - pw * 2) / 2;
  const bays = Array.from({ length: n }, (_, i) => {
    const x0 = i * span, x1 = x0 + span, cx = (x0 + x1) / 2;
    const vous = Array.from({ length: 11 }, (_, j) => {
      const a = Math.PI - (Math.PI * (j + 1)) / 12;
      const ix = cx + Math.cos(a) * r, iy = spring - Math.sin(a) * r * 0.78;
      const ox = cx + Math.cos(a) * (r + 8), oy = spring - Math.sin(a) * (r * 0.78 + 8);
      return `M${ix.toFixed(1)} ${iy.toFixed(1)}L${ox.toFixed(1)} ${oy.toFixed(1)}`;
    }).join('');
    return { x0, x1, vous };
  });
  const wheels = [44, 64, 90, 106, -44, -12, -134, -102, -224, -192].map((x) => ({ x, big: x > 40 && x < 70 }));
  const cars = [-58, -148, -238];
  let fig = $state<HTMLElement>();
  let visible = $state(true);
  onMount(() => {
    if (!fig || !('IntersectionObserver' in window)) return;
    const io = new IntersectionObserver(([e]) => { visible = e.isIntersecting; }, { threshold: 0.15 });
    io.observe(fig);
    return () => io.disconnect();
  });
</script>

<figure class="scene" class:paused={!visible} bind:this={fig} data-component="EmptyScene">
  <svg viewBox="0 0 1200 300" role="img" aria-label="An engraving of a train crossing a stone viaduct">
    <defs>
      <pattern id={h} width="5" height="5" patternUnits="userSpaceOnUse" patternTransform="rotate(38)"><path d="M0 0v5" stroke="currentColor" stroke-width=".7" /></pattern>
      <pattern id={h2} width="4" height="4" patternUnits="userSpaceOnUse" patternTransform="rotate(-50)"><path d="M0 0v4" stroke="currentColor" stroke-width=".55" /></pattern>
      <pattern id={course} width="22" height="9" patternUnits="userSpaceOnUse"><path d="M0 8.5h22M11 0v8.5" stroke="currentColor" stroke-width=".6" fill="none" /></pattern>
      <pattern id={water} width="40" height="7" patternUnits="userSpaceOnUse"><path d="M0 4c5-3 10-3 15 0s10 3 15 0 7-2 10-1" stroke="currentColor" stroke-width=".7" fill="none" /></pattern>
    </defs>
    <g fill="none" stroke="currentColor" stroke-linecap="round">
      <path d="M0 150c90-40 170-52 250-30s150 18 240-10 190-50 300-24 190 34 270 10 90-20 140-14" stroke-width="1" />
      <path d="M0 150c90-40 170-52 250-30s150 18 240-10 190-50 300-24 190 34 270 10 90-20 140-14V200H0Z" fill={`url(#${h2})`} stroke="none" opacity=".55" />
      <path d="M720 96c30-14 60-12 90 0" stroke-width=".8" opacity=".7" />
      <path d="M120 70c12-6 26-6 38 0M140 62c8-4 16-4 24 0" stroke-width=".8" opacity=".6" />
    </g>
    <g fill="none" stroke="currentColor">
      <rect x="0" y={deck + 4} width="1200" height="28" fill={`url(#${course})`} opacity=".7" />
      {#each bays as b (b.x0)}
        <path d={`M${b.x0} ${deck}V${base}M${b.x0 + pw} ${spring}V${base}M${b.x1 - pw} ${spring}V${base}`} stroke-width="1" />
        <rect x={b.x0} y={spring} width={pw} height={base - spring} fill={`url(#${course})`} stroke="none" opacity=".8" />
        <rect x={b.x1 - pw} y={spring} width={pw} height={base - spring} fill={`url(#${course})`} stroke="none" opacity=".8" />
        <path d={`M${b.x0 + pw} ${spring + 8}A${r} ${r * 0.78} 0 0 1 ${b.x1 - pw} ${spring + 8}V${base}H${b.x0 + pw}Z`} fill={`url(#${h})`} stroke="none" opacity=".4" />
        <path d={`M${b.x0 + pw} ${spring}A${r} ${r * 0.78} 0 0 1 ${b.x1 - pw} ${spring}`} stroke-width="1.2" />
        <path d={b.vous} stroke-width=".7" />
      {/each}
      <path d={`M0 ${deck + 4}h1200M0 ${deck + 32}h1200`} stroke-width="1" />
    </g>
    <rect x="0" y="262" width="1200" height="38" fill={`url(#${water})`} opacity=".75" />
    <g class="train" fill="none" stroke="currentColor" stroke-width="1.1" stroke-linejoin="round">
      <g>
        {#each [0, 800, 1600] as d (d)}<circle class="puff" cx="62" cy="122" r="9" fill={`url(#${h})`} style:animation-delay={`-${d}ms`} />{/each}
      </g>
      <path class="paper" d="M30 168h86v-22h-8v-14h-14v14H62v-12h-8v12H40v8h-10z" />
      <path d="M54 134v-8h10v8" />
      <path d="M30 168h86" stroke-width="1.6" />
      <rect x="40" y="150" width="20" height="10" fill={`url(#${h})`} />
      {#each cars as x (x)}
        <rect class="paper" x={x} y="140" width="80" height="26" />
        <path d={`M${x} 147h80M${x + 8} 151h12v8h-12zM${x + 26} 151h12v8h-12zM${x + 44} 151h12v8h-12zM${x + 62} 151h12v8h-12z`} stroke-width=".8" />
      {/each}
      {#each wheels as w (w.x)}
        <g class="wheel"><circle class="paper" cx={w.x} cy="168" r={w.big ? 7 : 5} /><path d={`M${w.x - 5} 168h10M${w.x} 163v10`} stroke-width=".7" /></g>
      {/each}
    </g>
    <path d="M0 172h1200" stroke="currentColor" stroke-width="1.6" />
    <path d="M0 176h1200" stroke="currentColor" stroke-width=".6" />
  </svg>
  {#if heading || line}<figcaption class="t-secondary"><b>{heading}</b> {line}</figcaption>{/if}
</figure>

<style>
  .scene { margin: var(--size-2) 0 0; }
  svg { display: block; width: 100%; height: auto; color: var(--fg); mix-blend-mode: multiply; }
  :global(:root[data-theme="night"]) svg { mix-blend-mode: screen; }
  .paper { fill: var(--bg-app); }
  figcaption { margin-top: var(--size-2); color: var(--fg-muted); }
  figcaption b { color: var(--fg); font-weight: 500; }
  .puff { opacity: 0; transform-box: fill-box; transform-origin: center; }
  .wheel { transform-box: fill-box; transform-origin: center; }
  @media (prefers-reduced-motion: no-preference) {
    .train { animation: scene-cross 16s linear infinite; }
    .wheel { animation: scene-wheel 900ms linear infinite; }
    .puff { animation: scene-puff 2400ms ease-out infinite; }
    .paused * { animation-play-state: paused; }
  }
  @media (prefers-reduced-motion: reduce) { .train { translate: 520px 0; } .puff:first-child { opacity: 0.8; } }
  :global(:root:is([data-motion="reduced"], [data-motion="none"])) .train { translate: 520px 0; }
  @keyframes -global-scene-cross { from { translate: -420px 0; } to { translate: 1300px 0; } }
  @keyframes -global-scene-wheel { to { rotate: 360deg; } }
  @keyframes -global-scene-puff { 0% { opacity: 0.9; translate: 0 0; scale: 0.5; } 100% { opacity: 0; translate: -60px -46px; scale: 1.9; } }
</style>
