<!--
  Specimen: the case stage's 3D object (docs/design/wireframes/home-stage-3d.md; component-effects-studio; ported
  from console/prototypes/studio/specimen.html). A medallion struck from the find's name and score, its evidence
  orbiting as nodes (size by reliability, ink when it supports, danger when it argues against, muted when neutral).
  Drag to turn with inertia; wheel (once focused) or pinch to zoom within 0.55 to 3.4; double-click or 0 resets;
  arrow keys turn and + and - zoom on the focused stage. Idle sway after 1.8 s still. A new subject arrives with the
  780 ms direction-aware switch. Lights follow paper and night. Hovering a node calls onhover(id); the hot prop
  lights a node and shows its tooltip, so the claim list and the dots can drive it too.
  three is fetched with a dynamic import when this mounts; the canvas is sized to its box (ResizeObserver), the
  pixel ratio capped at 2, the loop paused off screen or in a hidden tab, and everything disposed on destroy.
  When WebGL is unavailable, is a software rasteriser (unless localStorage['mandate.specimen'] is 'on'), or the
  renderer fails, onfail() is called and the parent shows the ScoreArc header.
  Props: subject ({ id, name, symbol, score }), nodes ({ id, claim, weight 0 to 1, stance, source }[]), dir (+1
  or -1), hot (an evidence id or null), onhover(id), onfail(), focused (the stage grows and re-frames), label, frame
  ([x, y, scale]: where the medal sits across and down the box, 0 to 1, and its size; the default frames it at
  three quarters across, and a little larger in focus).
  Hooks: [data-component="Specimen"][data-state="loading"|"ready"][data-switching], .tip[role=tooltip].
-->
<script lang="ts" module>
  export type SpecimenNode = { id: number; claim: string; weight: number; stance: 'for' | 'against' | 'neutral'; source?: string };
</script>

<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { motion } from '#lib/motion.svelte';
  import { loadFaceFonts, webglProbe } from '#lib/specimen/face';
  import type { Engine } from '#lib/specimen/engine';

  let { subject, nodes, dir = 1, hot = null, onhover, onfail, focused = false, frame }: {
    subject: { id: string; name: string; symbol: string; score: number | null }; nodes: SpecimenNode[]; dir?: number;
    hot?: number | null; onhover: (id: number | null) => void; onfail: () => void; focused?: boolean; frame?: [number, number, number];
  } = $props();

  let box = $state<HTMLDivElement>();
  let canvas = $state<HTMLCanvasElement>();
  let tipEl = $state<HTMLDivElement>();
  let engine = $state<Engine | null>(null);
  let switching = $state(false);
  let grabbing = $state(false);
  const HINT_KEY = 'mandate.hint.specimen';
  let hinted = $state(true);
  const hotNode = $derived(hot === null ? null : nodes.find((n) => n.id === hot) ?? null);
  const label = $derived(`${subject.name} medallion with ${nodes.length} ${nodes.length === 1 ? 'piece' : 'pieces'} of evidence in orbit. Drag or use the arrow keys to turn, plus and minus to zoom, double-click or 0 to reset.`);
  const stanceWord = { for: 'For', against: 'Against', neutral: 'Neutral' } as const;

  const toEngine = (ns: SpecimenNode[]) => ns.map((n) => ({ id: n.id, weight: n.weight, stance: n.stance }));
  const face = () => ({ id: subject.id, name: subject.name, symbol: subject.symbol, score: subject.score });

  onMount(() => {
    try { hinted = localStorage.getItem(HINT_KEY) === '1'; } catch { hinted = false; }
    const gl = webglProbe();
    // A software rasteriser (no GPU) keeps the plain header unless the operator opts in with
    // localStorage['mandate.specimen'] = 'on'; it would spend a CPU core drawing the medallion.
    let optIn = false;
    try { optIn = localStorage.getItem('mandate.specimen') === 'on'; } catch { /* ignore */ }
    if (!gl.ok || (gl.soft && !optIn)) { onfail(); return; }
    let dead = false, eng: Engine | null = null;
    (async () => {
      try {
        const [THREE, env] = await Promise.all([import('three'), import('three/addons/environments/RoomEnvironment.js'), loadFaceFonts()]);
        if (dead || !canvas || !box) return;
        eng = (await import('#lib/specimen/engine')).createEngine(THREE, env.RoomEnvironment, canvas, box, tipEl ?? null, {
          onhover: (id) => { if (id !== hot) onhover(id); },
          onswitch: (on) => { switching = on; },
          ongrab: (on) => { grabbing = on; },
          onpoke: () => { if (!hinted) { hinted = true; try { localStorage.setItem(HINT_KEY, '1'); } catch { /* ignore */ } } },
        }, { reduced: motion.reduced, soft: gl.soft });
        if (dead) { eng.destroy(); return; }
        untrack(() => eng!.setSubject(face(), toEngine(nodes), dir));
        engine = eng;
        (box as HTMLElement & { __specimen?: Engine }).__specimen = eng;
      } catch (e) {
        console.warn('Specimen fell back to the score arc:', (e as Error).message);
        if (!dead) onfail();
      }
    })();
    return () => { dead = true; eng?.destroy(); engine = null; };
  });

  // A new find (or its evidence arriving) goes to the engine; the direction comes with it.
  $effect(() => {
    const s = face(), ns = toEngine(nodes);
    const e = engine;
    if (!e) return;
    untrack(() => e.setSubject(s, ns, dir));
  });
  $effect(() => { engine?.setHot(hot); });
  $effect(() => { engine?.setReduced(motion.reduced); });
  $effect(() => { const [x, y, k] = frame ?? (focused ? [0.7, 0.5, 0.62] : [0.77, 0.5, 0.52]); engine?.setFraming(x, y, k); });

  const typing = (t: EventTarget | null) => { const el = t as HTMLElement | null; return !!el && (el.isContentEditable || /^(input|textarea|select)$/i.test(el.tagName)); };
</script>

<svelte:window onkeydown={(e) => { if (e.key === '0' && !e.metaKey && !e.ctrlKey && !e.altKey && !typing(e.target) && engine) { e.preventDefault(); engine.reset(); } }} />

<!-- The stage takes focus for its keys (arrows turn, + and - zoom, 0 resets), as the studio specimen does. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="specimen" class:focused class:grabbing data-component="Specimen" data-state={engine ? 'ready' : 'loading'} data-switching={switching ? '' : undefined}
  data-hot={hot ?? undefined} bind:this={box}
  role="img" aria-roledescription="3D specimen" aria-label={label} tabindex="0">
  <canvas bind:this={canvas} aria-hidden="true"></canvas>
  {#if !engine}<span class="loading t-micro" aria-hidden="true"><i></i>Striking the medallion</span>{/if}
  <div class="tip" class:on={!!hotNode && !grabbing} role="tooltip" bind:this={tipEl}>
    {#if hotNode}<b class="t-label" class:against={hotNode.stance === 'against'}>{stanceWord[hotNode.stance]} · {hotNode.source ?? 'source'}</b><span>{hotNode.claim}</span>{/if}
  </div>
  {#if engine && !hinted}<span class="hint t-micro" aria-hidden="true">Drag to turn · 0 resets</span>{/if}
</div>

<style>
  .specimen { position: relative; min-width: 0; height: 100%; outline: none; cursor: grab; touch-action: none; user-select: none; }
  .specimen.grabbing { cursor: grabbing; }
  .specimen:focus-visible { box-shadow: inset 0 0 0 1px var(--border); border-radius: var(--radius-lg); }
  canvas { position: absolute; inset: 0; width: 100%; height: 100%; display: block; }
  @media (prefers-reduced-motion: no-preference) { .specimen[data-state="ready"] canvas { animation: specimen-in 600ms var(--ease-enter) both; } }
  @keyframes -global-specimen-in { from { opacity: 0; scale: 0.96; } }
  .loading { position: absolute; left: 77%; top: 50%; translate: -50% -50%; display: inline-flex; align-items: center; gap: var(--size-2); color: var(--fg-muted); white-space: nowrap; }
  .loading i { width: 12px; height: 12px; border-radius: var(--radius-pill); border: 1.5px solid var(--border-subtle); border-top-color: var(--fg); }
  @media (prefers-reduced-motion: no-preference) { .loading i { animation: spin 800ms linear infinite; } }
  .tip { position: absolute; left: 0; top: 0; z-index: 2; display: grid; gap: 2px; width: max-content; max-width: 260px; padding: var(--size-2) var(--size-3); margin-top: var(--size-1);
    border: 1px solid var(--border-subtle); border-radius: var(--radius-md); background: var(--bg-popover); color: var(--fg); font-size: var(--text-secondary); line-height: var(--text-secondary-lh);
    box-shadow: var(--shadow-ambient); pointer-events: none; opacity: 0; transition: opacity var(--motion-fast) var(--ease-in-place); }
  .tip.on { opacity: 1; }
  .tip b { font-weight: 500; color: var(--fg-muted); }
  .tip b.against { color: var(--fg-danger); }
  .hint { position: absolute; right: var(--size-2); bottom: var(--size-1); color: var(--fg-muted); pointer-events: none; }
</style>
