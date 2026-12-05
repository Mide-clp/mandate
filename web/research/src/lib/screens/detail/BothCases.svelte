<!--
  BothCases: the Subject page's "both cases" block (component-effects-studio, spotlight reveal, ported from
  console/prototypes/studio/spotlight.html). Each topic cell stacks what the research found (on paper) and what argues
  against it (in ink) in one grid area; one radial lens follows the pointer across the sheet and shows the ink layer
  inside it, the paper layer outside it, with the same thin feather so the two texts never print over each other.
  The lens eases at 10 percent a frame and its loop stops once settled; coordinates are converted from rendered to
  layout pixels so a scaled ancestor never moves it off the cursor. "Show the case against" (or holding Space over
  the sheet) grows the lens from the button corner over the whole sheet, then drops the masks. The case against is
  mirrored into a labelled visually hidden region, so nobody depends on the lens. Reduced motion snaps the lens.
  Props: topics ({ title, found, against }, each side { text, source }).
-->
<script lang="ts">
  import type { Topic } from './types';
  import { onMount } from 'svelte';
  import { motion } from '#lib/motion.svelte';
  let { topics }: { topics: Topic[] } = $props();

  const uid = $props.id();
  let sheet: HTMLDivElement;
  let full = $state(false);
  let settledFull = $state(false);
  let lens = $state({ x: -9999, y: -9999, r: 0 });
  const R = 170;
  const target = { x: -9999, y: -9999, r: 0 };
  const cur = { x: -9999, y: -9999, r: 0 };
  let raf = 0;
  let cells: { left: number; top: number }[] = $state([]);

  function measureCells() { cells = [...sheet.querySelectorAll<HTMLElement>('[data-topic]')].map((c) => ({ left: c.offsetLeft, top: c.offsetTop })); }
  onMount(() => { measureCells(); const ro = new ResizeObserver(measureCells); ro.observe(sheet); return () => { ro.disconnect(); cancelAnimationFrame(raf); }; });

  function toSheet(e: PointerEvent) {
    const r = sheet.getBoundingClientRect();
    return { x: (e.clientX - r.left) * (sheet.offsetWidth / r.width), y: (e.clientY - r.top) * (sheet.offsetHeight / r.height) };
  }
  function step() {
    raf = 0;
    const k = motion.reduced ? 1 : 0.1, kr = motion.reduced ? 1 : 0.16;
    cur.x += (target.x - cur.x) * k; cur.y += (target.y - cur.y) * k; cur.r += (target.r - cur.r) * kr;
    lens = { x: cur.x, y: cur.y, r: Math.max(0, cur.r) };
    const settled = Math.abs(target.x - cur.x) < 0.3 && Math.abs(target.y - cur.y) < 0.3 && Math.abs(target.r - cur.r) < 0.3;
    if (!settled) raf = requestAnimationFrame(step);
  }
  const kick = () => { if (!raf) raf = requestAnimationFrame(step); };
  function onmove(e: PointerEvent) {
    if (full) return;
    const p = toSheet(e); target.x = p.x; target.y = p.y; target.r = R;
    if (cur.x < -1000) { cur.x = p.x; cur.y = p.y; }
    kick();
  }
  function ondown(e: PointerEvent) { if (full) return; const p = toSheet(e); target.x = cur.x = p.x; target.y = cur.y = p.y; target.r = R; kick(); }
  function onleave() { if (full) return; target.r = 0; kick(); }
  function onup(e: PointerEvent) { if (e.pointerType !== 'mouse' && !full) { target.r = 0; kick(); } }

  let fullTimer: ReturnType<typeof setTimeout> | undefined;
  function setFull(on: boolean) {
    full = on; clearTimeout(fullTimer);
    if (!on) { settledFull = false; target.r = 0; cur.r = 0; lens = { ...lens, r: 0 }; return; }
    if (motion.reduced) { settledFull = true; return; }
    settledFull = false;
    const r = sheet.getBoundingClientRect();
    target.x = cur.x = sheet.offsetWidth - 40; target.y = cur.y = 20; cur.r = 0; target.r = Math.hypot(r.width, r.height) * 1.1; kick();
    fullTimer = setTimeout(() => { if (full) settledFull = true; }, 420);
  }
  let overSheet = false;
  function onkey(e: KeyboardEvent, down: boolean) {
    if (e.code !== 'Space' || e.repeat) return;
    const t = e.target as HTMLElement;
    if (t.closest('input, textarea, button, [contenteditable]')) return;
    if (!overSheet && !sheet.contains(t)) return;
    e.preventDefault(); setFull(down);
  }
  const lensOn = $derived(!full && lens.r > R * 0.6 && lens.r < R * 1.5);
</script>

<svelte:window onkeydown={(e) => onkey(e, true)} onkeyup={(e) => onkey(e, false)} />

<div class="both" data-component="BothCases">
  <div class="controls">
    <p class="t-secondary help">What the research found is on the paper. Move over it to read what argues against it underneath, or hold <kbd>Space</kbd>.</p>
    <button type="button" class="toggle" aria-pressed={full} aria-controls="sheet-{uid}" onclick={() => setFull(!full)}>
      <i aria-hidden="true"></i>{full ? 'Show what it found' : 'Show the case against'}
    </button>
  </div>
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="sheet" id="sheet-{uid}" bind:this={sheet} class:full={settledFull} class:growing={full && !settledFull}
    onpointermove={onmove} onpointerdown={ondown} onpointerleave={() => { overSheet = false; onleave(); }} onpointerenter={() => (overSheet = true)} onpointerup={onup}
    aria-describedby="sheet-help-{uid}">
    {#each topics as t, i (t.title)}
      <section class="topic" data-topic style:--mx="{lens.x - (cells[i]?.left ?? 0)}px" style:--my="{lens.y - (cells[i]?.top ?? 0)}px" style:--r="{full && settledFull ? 4000 : lens.r}px" aria-label={t.title}>
        <div class="found">
          <h3 class="t-label head">{t.title}<span class="word for">Found</span></h3>
          <p class="text">{t.found.text}</p>
          <p class="src t-caption" data-mono>{t.found.source}</p>
        </div>
        <div class="ag" aria-hidden={!full}>
          <h3 class="t-label head">{t.title}<span class="word against">Against</span></h3>
          <p class="text">{t.against.text}</p>
          <p class="src t-caption" data-mono>{t.against.source}</p>
        </div>
      </section>
    {/each}
    <span class="loupe" class:on={lensOn} aria-hidden="true" style:left="{lens.x}px" style:top="{lens.y}px" style:width="{Math.max(0, lens.r * 2 - 10)}px" style:height="{Math.max(0, lens.r * 2 - 10)}px"></span>
    <span class="lens-label t-label" class:on={lensOn} aria-hidden="true" style:left="{lens.x}px" style:top="{Math.max(4, lens.y - lens.r - 22)}px">The case against</span>
  </div>
  <p class="sr-only" id="sheet-help-{uid}">Each topic has what the research found and what argues against it. Use the Show the case against button to read the case against.</p>
  <section class="sr-only" aria-label="The case against">
    {#each topics as t (t.title)}<p>{t.title}: {t.against.text} {t.against.source}</p>{/each}
  </section>
</div>

<style>
  .both { display: grid; gap: var(--size-3); }
  .controls { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--size-3); }
  .help { margin: 0; color: var(--fg-muted); max-width: 68ch; }
  .toggle { display: inline-flex; align-items: center; gap: var(--size-2); height: 32px; padding: 0 var(--size-3); border-radius: var(--radius-md); border: 1px solid var(--border-strong); font-size: var(--text-secondary); font-weight: 500; cursor: pointer; }
  .toggle[aria-pressed="true"] { background: var(--fg); color: var(--bg-app); }
  .toggle i { width: 10px; height: 10px; border-radius: 50%; border: 1.5px solid currentColor; }
  .toggle[aria-pressed="true"] i { background: currentColor; }
  .sheet { position: relative; display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); border-top: 2px solid var(--fg); border-left: 1px solid var(--border-subtle); user-select: none; -webkit-user-select: none; cursor: crosshair; overflow: hidden; touch-action: pan-y; }
  .topic { display: grid; border-right: 1px solid var(--border-subtle); border-bottom: 1px solid var(--border-subtle); min-width: 0; }
  .topic > * { grid-area: 1 / 1; padding: var(--size-4) var(--size-5) var(--size-5); min-width: 0; }
  .head { margin: 0 0 var(--size-2); display: flex; justify-content: space-between; gap: var(--size-2); }
  .word.for { color: var(--fg-success); }
  .word.against { padding: 0 var(--size-1); border-radius: 2px; background: var(--solid-danger); color: var(--solid-danger-contrast); }
  .text { margin: 0; font-size: var(--text-body); line-height: var(--text-body-lh); text-wrap: pretty; hyphens: auto; }
  .src { margin: var(--size-3) 0 0; color: var(--fg-muted); white-space: normal; overflow-wrap: anywhere; }
  /* One lens, two masks: the ink layer shows inside it, the paper layer outside it, one 10 px feather for both. */
  .ag { background: var(--fg); color: var(--bg-app); pointer-events: none;
    -webkit-mask-image: radial-gradient(circle var(--r) at var(--mx, -999px) var(--my, -999px), #000 calc(100% - 10px), transparent 100%);
    mask-image: radial-gradient(circle var(--r) at var(--mx, -999px) var(--my, -999px), #000 calc(100% - 10px), transparent 100%); }
  .ag .src { color: var(--bg-app); opacity: 0.72; }
  .found { -webkit-mask-image: radial-gradient(circle var(--r) at var(--mx, -999px) var(--my, -999px), transparent calc(100% - 10px), #000 100%);
    mask-image: radial-gradient(circle var(--r) at var(--mx, -999px) var(--my, -999px), transparent calc(100% - 10px), #000 100%); }
  .full .ag { -webkit-mask-image: none; mask-image: none; }
  .full .found { visibility: hidden; }
  .loupe { position: absolute; z-index: 2; pointer-events: none; border-radius: 50%; border: 1px solid var(--border-danger); box-shadow: 0 0 0 4px var(--bg-app); translate: -50% -50%; opacity: 0; transition: opacity var(--motion-enter) var(--ease-enter); }
  .lens-label { position: absolute; z-index: 3; pointer-events: none; padding: 2px var(--size-2); background: var(--solid-danger); color: var(--solid-danger-contrast); translate: -50% 0; opacity: 0; transition: opacity var(--motion-enter) var(--ease-enter); white-space: nowrap; }
  .loupe.on, .lens-label.on { opacity: 1; }
  @media (width < 1024px) { .sheet { grid-template-columns: minmax(0, 1fr); } .topic > * { padding: var(--size-4); } }
</style>
