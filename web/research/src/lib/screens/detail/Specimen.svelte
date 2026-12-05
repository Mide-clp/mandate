<!--
  Specimen: the Subject page's stage (component-effects-studio, 3D specimen; interaction-feel, the stage). The
  medallion is struck from the asset's name, symbol, evidence score and stage; every claim of its latest report
  orbits it, bead size is the source's weight and colour is the stance. three@0.170.0 loads on mount by dynamic
  import, so the page's figures never wait for it; a ring shows "Striking the medallion" until the first frame, and
  without WebGL the flat struck face is shown. Drag turns it with inertia, pinch or ctrl-wheel zooms, double-click or 0
  resets, arrows turn it when the stage has focus. A new input with another id switches medallions with the
  direction-aware 780 ms choreography (dir from the parent). The frame's rail and pill call the exported methods.
  Props: input (id, name, sym, score, stage, hue, claims), dir (-1 or 1, the way the operator moved), hot (bindable
  claim index), inset (px of the stage covered at the bottom, the phone's sheet). The engine is the shared one
  (#lib/specimen/engine, through #lib/specimen/stage), the same that strikes Home's case medallion.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { motion } from '#lib/motion.svelte';
  import type { SpecimenInput, SpecimenHandle } from '#lib/specimen/stage';

  let { input, dir = 1, hot = $bindable(-1), inset = 0 }: { input: SpecimenInput & { id: string }; dir?: number; hot?: number; inset?: number } = $props();

  let stage: HTMLDivElement;
  let canvas: HTMLCanvasElement;
  let handle: SpecimenHandle | null = null;
  let phase = $state<'loading' | 'ready' | 'flat'>('loading');
  let flat = $state('');
  let tip = $state<{ x: number; y: number } | null>(null);
  let fromStage = false;
  let shownId = '';
  let zoomed = $state(false);

  export function zoomBy(f: number) { handle?.zoomBy(f); zoomed = false; }
  export function turn(r: number) { handle?.turn(r); }
  export function reset() { handle?.reset(); zoomed = false; }
  /** The close look: zoom to read the inscription ring, or back. */
  export function closeLook() { if (!handle) return; zoomed = !zoomed; handle.zoomBy(zoomed ? 2.6 : 1 / 2.6); }
  export const isZoomed = () => zoomed;

  const n = $derived(input.claims.length);
  const nFor = $derived(input.claims.filter((c) => c.stance === 'for').length);
  const label = $derived(`${input.name} medallion with ${n} ${n === 1 ? 'claim' : 'claims'} in orbit, ${nFor} for and ${n - nFor} against. Drag or use the arrow keys to turn, plus and minus to zoom, 0 to reset.`);
  const hotClaim = $derived(hot >= 0 ? input.claims[hot] : null);
  const snap = () => $state.snapshot(input) as SpecimenInput & { id: string };

  onMount(() => {
    let dead = false;
    shownId = input.id;
    import('#lib/specimen/stage').then(async (m) => {
      try {
        const h = await m.createSpecimen(stage, canvas, snap(), {
          inset: () => inset,
          reduce: () => motion.reduced,
          onHot: (k, at) => { fromStage = true; hot = k; tip = at; },
          onPoke: () => {},
        });
        if (dead) { h.destroy(); return; }
        handle = h; phase = 'ready';
        if (input.id !== shownId) { shownId = input.id; h.swap(snap(), 0); }
      } catch {
        if (dead) return;
        flat = m.thumbnail(snap()); phase = 'flat';
      }
    }).catch(() => { phase = 'flat'; });
    return () => { dead = true; handle?.destroy(); handle = null; };
  });

  // Another asset: switch medallions the way the operator moved. The same asset with new claims: rebuild the orbit.
  let claimSig = '';
  $effect(() => {
    const id = input.id;
    const sig = `${id}:${input.score}:${input.claims.map((c) => `${c.stance}${c.weight}${c.text.length}`).join('|')}`;
    if (handle && id !== shownId) { shownId = id; zoomed = false; tip = null; handle.swap(snap(), dir); }
    else if (handle && claimSig && sig !== claimSig) handle.setClaims(snap().claims);
    if (phase === 'flat' && id !== shownId) { shownId = id; import('#lib/specimen/stage').then((m) => { flat = m.thumbnail(snap()); }); }
    claimSig = sig;
  });
  $effect(() => { void inset; handle?.measure(); });
  $effect(() => { const r = motion.reduced; handle?.setReduced(r); });
  // A claim hovered in the panel or the evidence list lights its bead; the tooltip stays with hovers on the stage.
  $effect(() => { const k = hot; if (fromStage) { fromStage = false; return; } tip = null; handle?.setHot(k); });
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="specimen" bind:this={stage} tabindex="0" role="img" aria-roledescription="3D specimen" aria-label={label} data-phase={phase} data-component="Specimen">
  <canvas bind:this={canvas} class="gl" aria-hidden="true"></canvas>
  {#if phase === 'loading'}
    <div class="loader" aria-hidden="true" style:padding-bottom="{inset}px"><i></i><span class="t-caption">Striking the medallion</span></div>
  {:else if phase === 'flat'}
    <div class="flat" aria-hidden="true" style:padding-bottom="{inset}px">{#if flat}<img src={flat} alt="" />{/if}</div>
  {/if}
  <div class="ground" aria-hidden="true"></div>
  {#if hotClaim && tip}
    <div class="tip t-caption" role="tooltip" style:left="{tip.x}px" style:top="{tip.y}px">
      <b class="t-label">{hotClaim.stance === 'for' ? 'For' : 'Against'} · weight {Math.round(hotClaim.weight * 100)}</b>
      <span>{hotClaim.text}</span>
    </div>
  {/if}
</div>

<style>
  .specimen { position: absolute; inset: 0; touch-action: pan-y; cursor: grab; user-select: none; -webkit-user-select: none; outline-offset: -2px; }
  .specimen:global([data-grabbing]) { cursor: grabbing; touch-action: none; }
  .gl { position: absolute; inset: 0; width: 100%; height: 100%; display: block; z-index: 1; }
  .ground { position: absolute; left: 50%; bottom: 14%; width: min(44%, 360px); height: 36px; translate: -50% 0; pointer-events: none; background-image: radial-gradient(closest-side, color-mix(in oklch, var(--fg) 16%, transparent), transparent); opacity: 0.8; }
  .loader { position: absolute; inset: 0; z-index: 1; display: grid; place-content: center; justify-items: center; gap: var(--size-3); color: var(--fg-muted); pointer-events: none; }
  .loader i { width: 28px; height: 28px; border-radius: 50%; border: 1.5px solid var(--border); border-top-color: var(--fg); }
  @media (prefers-reduced-motion: no-preference) { .loader i { animation: spin var(--motion-spin) linear infinite; } }
  .flat { position: absolute; inset: 0; z-index: 1; display: grid; place-items: center; pointer-events: none; }
  .flat img { width: min(52%, 320px); border-radius: 50%; }
  .tip { position: absolute; z-index: 6; max-width: 260px; padding: var(--size-2) var(--size-3); border-radius: var(--radius-md); background: var(--tooltip-bg); color: var(--tooltip-fg); pointer-events: none; translate: -50% calc(-100% - 14px); display: grid; gap: 2px; }
  .tip b { color: var(--tooltip-fg-muted); }
  @media (width < 1024px) { .ground { bottom: calc(min(40dvh, 340px) + 8%); } }
</style>
