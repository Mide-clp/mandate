<!--
  Specimen: the struck 3D medallion, with its nodes in orbit.
  Each subject gets a metal medal: a lathe rim, procedural faces with a guilloche rosette, the symbol struck deep,
  and an inscription ring. The hue of the subject tints it.
  Each node is one bead in orbit. Its size comes from its weight.
  Its colour: ink or success when for, danger when against, muted when neutral.
  Controls: drag to turn, with inertia. Wheel (after focus) or pinch to zoom. Double-click or 0 resets.
  On the focused stage, the arrow keys turn it, and + and - zoom.
  After 1.8 s with no input, it sways. A new subject arrives with the 780 ms switch that follows the direction.
  The lights follow Paper and Night.
  Hover on a bead calls onhover(id). hot lights a bead and shows its tooltip, so a list next to it can also control it.
  On mount, a dynamic import gets three 0.170.0. The canvas follows its box. The pixel ratio is 2 or less.
  The loop runs only on screen in a visible tab. On destroy, it disposes of everything, also the WebGL context.
  Fallback: in these cases, it shows the flat struck face with the beads drawn around it, with no motion:
    no WebGL;
    a software rasteriser (unless localStorage longtail_specimen is "force" or longtail.specimen is "on");
    a renderer that fails;
    reduced motion (of the system or of the app).
  It then calls onfail(), so a parent can show its own fallback.
  Props: subject (SpecimenSubject: id, name, symbol, hue, score, stage, inscription, nodes), dir (+1 or -1), hot (a
  node id or null), onhover(id), onfail(), focused, frame ([x, y, scale]: the position of the medal across and down
  the box, 0 to 1, and its size), still (force the flat face), label (the accessible name; if absent, it makes one).
  Hooks: [data-component="Specimen"][data-state="loading"|"ready"|"flat"][data-switching], .tip[role=tooltip].
-->
<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { motion } from '../motion/motion.svelte';
  import { loadFaceFonts, webglProbe, thumbnail, hueOf } from './face';
  import type { Engine } from './engine';
  import type { SpecimenSubject } from './types';

  let { subject, dir = 1, hot = null, onhover, onfail, focused = false, frame, still = false, label: labelProp }: {
    subject: SpecimenSubject; dir?: number; hot?: string | null; onhover?: (id: string | null) => void; onfail?: () => void;
    focused?: boolean; frame?: [number, number, number]; still?: boolean; label?: string;
  } = $props();

  let box = $state<HTMLDivElement>();
  let canvas = $state<HTMLCanvasElement>();
  let tipEl = $state<HTMLDivElement>();
  let engine = $state<Engine | null>(null);
  let failed = $state(false);
  let switching = $state(false);
  let grabbing = $state(false);
  const HINT_KEY = 'longtail.hint.specimen';
  let hinted = $state(true);

  const flat = $derived(still || failed || motion.reduced);
  const nodes = $derived(subject.nodes);
  const hotIndex = $derived(hot === null ? -1 : nodes.findIndex((n) => n.id === hot));
  const hotNode = $derived(hotIndex >= 0 ? nodes[hotIndex] : null);
  const label = $derived(labelProp ?? `${subject.name} medallion with ${nodes.length} ${nodes.length === 1 ? 'node' : 'nodes'} in orbit${flat ? '' : '. Drag or use the arrow keys to turn, plus and minus to zoom, double-click or 0 to reset'}.`);
  const stanceWord = { for: 'For', against: 'Against', neutral: 'Neutral' } as const;
  const face = () => ({ id: subject.id, name: subject.name, symbol: subject.symbol, score: subject.score ?? null, stage: subject.stage, hue: subject.hue, inscription: subject.inscription });
  const toEngine = () => nodes.map((n, i) => ({ id: i, weight: Math.max(0, Math.min(1, n.weight)), stance: n.stance }));

  const forced = () => {
    try { return localStorage.getItem('longtail_specimen') === 'force' || localStorage.getItem('longtail.specimen') === 'on'; } catch { return false; }
  };
  const fail = (why?: string) => { if (why) console.warn('Specimen shows the flat face:', why); failed = true; onfail?.(); };

  let started = false;
  let dead = false;
  async function start() {
    if (started || !canvas || !box) return;
    started = true;
    const gl = webglProbe();
    if (!gl.ok || (gl.soft && !forced())) { fail(); return; }
    try {
      const [THREE, env] = await Promise.all([
        import('three'), import('three/examples/jsm/environments/RoomEnvironment.js'),
        Promise.race([loadFaceFonts(), new Promise((r) => setTimeout(r, 1200))]),
      ]);
      if (dead || !canvas || !box) return;
      const eng = (await import('./engine')).createEngine(THREE, env.RoomEnvironment, canvas, box, tipEl ?? null, {
        onhover: (i) => { const id = i === null ? null : nodes[i]?.id ?? null; if (id !== hot) onhover?.(id); },
        onswitch: (on) => { switching = on; },
        ongrab: (on) => { grabbing = on; },
        onpoke: () => { if (!hinted) { hinted = true; try { localStorage.setItem(HINT_KEY, '1'); } catch { /* No storage: ignore. */ } } },
      }, { reduced: false, soft: gl.soft });
      if (dead) { eng.destroy(); return; }
      untrack(() => eng.setSubject(face(), toEngine(), dir));
      engine = eng;
      (box as HTMLElement & { __specimen?: Engine }).__specimen = eng;
    } catch (e) {
      if (!dead) fail((e as Error).message);
    }
  }
  function stop() {
    engine?.destroy();
    engine = null;
    started = false;
  }

  onMount(() => {
    try { hinted = localStorage.getItem(HINT_KEY) === '1'; } catch { hinted = false; }
    return () => { dead = true; stop(); };
  });
  // Start the engine when the 3D view is necessary and the canvas is in the page. Stop it when it is not.
  $effect(() => {
    if (flat) { untrack(stop); return; }
    if (canvas && box) untrack(start);
  });
  $effect(() => {
    const s = face(), ns = toEngine(), e = engine;
    if (!e) return;
    untrack(() => e.setSubject(s, ns, dir));
  });
  $effect(() => { engine?.setHot(hotIndex >= 0 ? hotIndex : null); });
  $effect(() => { const [x, y, k] = frame ?? (focused ? [0.7, 0.5, 0.62] : [0.77, 0.5, 0.52]); engine?.setFraming(x, y, k); });

  // The flat face: painted one time for each subject (after the fonts), with the beads drawn around it on the same frame.
  let flatSrc = $state('');
  $effect(() => {
    if (!flat) return;
    const s = face();
    const hue = s.hue ?? hueOf(s.name);
    let gone = false;
    loadFaceFonts().then(() => { if (!gone) flatSrc = thumbnail(s, hue, 320); });
    return () => { gone = true; };
  });
  const fx = $derived((frame ?? (focused ? [0.7, 0.5, 0.62] : [0.77, 0.5, 0.52]))[0] * 100);
  const beads = $derived(nodes.map((n, i) => {
    const a = (i / Math.max(1, nodes.length)) * Math.PI * 2 - Math.PI / 2;
    return { n, x: 50 + Math.cos(a) * 46, y: 50 + Math.sin(a) * 46, r: 1.6 + Math.max(0, Math.min(1, n.weight)) * 2.4 };
  }));

  const typing = (t: EventTarget | null) => { const el = t as HTMLElement | null; return !!el && (el.isContentEditable || /^(input|textarea|select)$/i.test(el.tagName)); };
</script>

<svelte:window onkeydown={(e) => { if (e.key === '0' && !e.metaKey && !e.ctrlKey && !e.altKey && !typing(e.target) && engine && box?.contains(document.activeElement)) { e.preventDefault(); engine.reset(); } }} />

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="specimen" class:focused class:grabbing data-component="Specimen" data-state={flat ? 'flat' : engine ? 'ready' : 'loading'} data-switching={switching ? '' : undefined}
  data-hot={hot ?? undefined} bind:this={box}
  role="img" aria-roledescription="3D medallion" aria-label={label} tabindex={flat ? undefined : 0}>
  {#if flat}
    <div class="flat" style:left={`${fx}%`} aria-hidden="true">
      {#if flatSrc}<img src={flatSrc} alt="" />{/if}
      <svg viewBox="0 0 100 100">
        <circle cx="50" cy="50" r="46" class="orbit" />
        {#each beads as b (b.n.id)}<circle cx={b.x} cy={b.y} r={b.r} class="bead" data-stance={b.n.stance} class:hot={b.n.id === hot} />{/each}
      </svg>
    </div>
  {:else}
    <canvas bind:this={canvas} aria-hidden="true"></canvas>
    {#if !engine}<span class="loading t-micro" aria-hidden="true"><i></i>Striking the medallion</span>{/if}
  {/if}
  <div class="tip" class:on={!!hotNode && !grabbing} class:flat-tip={flat} role={hotNode ? 'tooltip' : undefined} aria-hidden={hotNode ? undefined : 'true'} bind:this={tipEl}>
    {#if hotNode}<b class="t-label" class:against={hotNode.stance === 'against'}>{stanceWord[hotNode.stance]}{hotNode.source ? ` · ${hotNode.source}` : ''}</b><span>{hotNode.label}</span>{/if}
  </div>
  {#if engine && !hinted}<span class="hint t-micro" aria-hidden="true">Drag to turn · 0 resets</span>{/if}
</div>

<style>
  .specimen { position: relative; min-width: 0; height: 100%; min-height: 160px; outline: none; cursor: grab; touch-action: none; user-select: none; }
  .specimen[data-state="flat"] { cursor: default; touch-action: auto; }
  .specimen.grabbing { cursor: grabbing; }
  .specimen:focus-visible { box-shadow: inset 0 0 0 1px var(--border); border-radius: var(--radius-lg); }
  canvas { position: absolute; inset: 0; width: 100%; height: 100%; display: block; }
  @media (prefers-reduced-motion: no-preference) { .specimen[data-state="ready"] canvas { animation: specimen-in 600ms var(--ease-enter) both; } }
  @keyframes -global-specimen-in { from { opacity: 0; scale: 0.96; } }
  .loading { position: absolute; left: 77%; top: 50%; translate: -50% -50%; display: inline-flex; align-items: center; gap: var(--size-2); color: var(--fg-muted); white-space: nowrap; }
  .loading i { width: 12px; height: 12px; border-radius: var(--radius-pill); border: 1.5px solid var(--border-subtle); border-top-color: var(--fg); }
  @media (prefers-reduced-motion: no-preference) { .loading i { animation: spin 800ms linear infinite; } }
  .flat { position: absolute; top: 50%; height: 78%; aspect-ratio: 1; translate: -50% -50%; max-width: 100%; }
  .flat img { position: absolute; inset: 14%; width: 72%; height: 72%; border-radius: 50%; box-shadow: 0 6px 18px color-mix(in oklch, var(--fg) 22%, transparent); }
  .flat svg { position: absolute; inset: 0; width: 100%; height: 100%; overflow: visible; }
  .orbit { fill: none; stroke: var(--border-subtle); stroke-width: 0.4; }
  .bead { fill: var(--fg-muted); stroke: var(--bg-app); stroke-width: 0.6; }
  .bead[data-stance="for"] { fill: var(--fg-success); }
  .bead[data-stance="against"] { fill: var(--fg-danger); }
  .bead.hot { stroke: var(--fg); stroke-width: 0.9; }
  .tip { position: absolute; left: 0; top: 0; z-index: 2; display: grid; gap: 2px; width: max-content; max-width: 260px; padding: var(--size-2) var(--size-3); margin-top: var(--size-1);
    border: 1px solid var(--border-subtle); border-radius: var(--radius-md); background: var(--bg-popover); color: var(--fg); font-size: var(--text-secondary); line-height: var(--text-secondary-lh);
    box-shadow: var(--shadow-ambient); pointer-events: none; opacity: 0; transition: opacity var(--motion-fast) var(--ease-in-place); }
  .tip.flat-tip { top: auto; bottom: 0; left: 50%; translate: -50% 0; }
  .tip.on { opacity: 1; }
  .tip b { font-weight: 500; color: var(--fg-muted); }
  .tip b.against { color: var(--fg-danger); }
  .hint { position: absolute; right: var(--size-2); bottom: var(--size-1); color: var(--fg-muted); pointer-events: none; }
</style>
