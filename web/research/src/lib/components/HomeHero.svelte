<!--
  HomeHero: Home's front page (operator, 11 Oct 2026: "revamp everything ... with the inspirational prompt"; after the
  Mainframe agency hero). Top left, a blurred greeting that sharpens under the pointer, the lede's detail typed once
  per session with a caret, then the count as a display headline. A row of pill actions: the first ink-filled with an
  arrow orb, the rest paper pills that fill with ink from the left on hover, and an outline pill that copies this
  morning's summary to the clipboard. Across the bottom, the last 24 hours as an engraved wave: moving the pointer
  anywhere over the hero scrubs through the hours (Mainframe's mouse-scrub, carrying data instead of video) and the
  readout names what the mandate did in that hour; at rest the cursor sits on now and breathes. Keyboard: the wave is
  a slider (Left, Right, Home, End). The wave traces itself in on the first visit of a session; reduced motion draws
  everything at once and keeps every state.
  Props: greeting, count, head, detail, hours (PulseHour[], oldest first), actions ({ label, href?, onclick?, kind }),
  summary (the text the copy pill writes).
-->
<script lang="ts">
  import Termed from './Termed.svelte';
  import { onMount } from 'svelte';
  import { toast } from 'svelte-sonner';
  import type { PulseHour } from '#lib/api';
  import { motion } from '#lib/motion.svelte';
  import Glyph from './Glyph.svelte';

  export type HeroAction = { label: string; href?: string; onclick?: () => void; kind?: 'primary' | 'paper' };
  let { greeting, count, head, detail, hours, actions, summary }: {
    greeting: string; count: number; head: string; detail: string; hours: PulseHour[]; actions: HeroAction[]; summary: string;
  } = $props();

  const once = (key: string) => { try { const seen = sessionStorage.getItem(key) === '1'; sessionStorage.setItem(key, '1'); return !seen; } catch { return false; } };
  const firstTrace = once('mandate.hero-trace');
  const firstType = once('mandate.typed');

  // Typed detail, once per session.
  let typed = $state<number | null>(null);
  onMount(() => {
    if (!firstType || motion.reduced || !detail) return;
    typed = 0;
    let iv: ReturnType<typeof setInterval> | undefined;
    const t0 = setTimeout(() => { iv = setInterval(() => { typed = (typed ?? 0) + 1; if (typed >= detail.length) { clearInterval(iv); typed = null; } }, 26); }, 450);
    return () => { clearTimeout(t0); if (iv) clearInterval(iv); };
  });

  // The wave: square-root scaled work per hour, smoothed into a path across a 1000 x 120 box.
  const W = 1000, H = 120, base = 104;
  const work = (h: PulseHour) => h.found + h.screened + h.researched;
  const max = $derived(Math.max(1, ...hours.map((h) => Math.sqrt(work(h)))));
  const pts = $derived(hours.map((h, i) => ({ x: hours.length > 1 ? (i / (hours.length - 1)) * W : W / 2, y: base - (Math.sqrt(work(h)) / max) * 84 })));
  const line = $derived.by(() => {
    if (pts.length < 2) return '';
    let d = `M${pts[0].x.toFixed(1)} ${pts[0].y.toFixed(1)}`;
    for (let i = 1; i < pts.length; i++) {
      const a = pts[i - 1], b = pts[i], mx = (a.x + b.x) / 2;
      d += ` C${mx.toFixed(1)} ${a.y.toFixed(1)} ${mx.toFixed(1)} ${b.y.toFixed(1)} ${b.x.toFixed(1)} ${b.y.toFixed(1)}`;
    }
    return d;
  });
  const area = $derived(line ? `${line} L${W} ${base} L0 ${base} Z` : '');

  // Scrub: pointer anywhere over the hero picks the nearest hour; at rest the cursor sits on now.
  let hot = $state<number | null>(null);
  const at = $derived(hot ?? Math.max(0, hours.length - 1));
  const pad = (n: number) => String(n).padStart(2, '0');
  const readout = $derived.by(() => {
    const h = hours[at];
    if (!h) return { time: 'Now', line: 'No activity recorded yet.' };
    const d = new Date(h.at);
    const parts = [h.found && `${h.found} ideas checked`, h.screened && `${h.screened} screened`, h.researched && `${h.researched} researched`, h.errors && `${h.errors} errors`].filter(Boolean);
    return { time: hot === null ? `Now, ${pad(d.getUTCHours())}:00 UTC` : `${pad(d.getUTCHours())}:00 UTC`, line: parts.length ? parts.join(' · ') : 'Quiet hour.' };
  });
  let hero = $state<HTMLElement>();
  const scrub = (e: PointerEvent) => {
    if (!hero || hours.length < 2 || e.pointerType === 'touch') return;
    const r = hero.getBoundingClientRect();
    const f = Math.min(1, Math.max(0, (e.clientX - r.left) / r.width));
    hot = Math.round(f * (hours.length - 1));
  };
  const onKey = (e: KeyboardEvent) => {
    const n = hours.length - 1;
    const k: Record<string, number> = { ArrowLeft: at - 1, ArrowRight: at + 1, Home: 0, End: n };
    if (e.key in k) { e.preventDefault(); hot = Math.max(0, Math.min(n, k[e.key])); }
  };

  async function copy() {
    try { await navigator.clipboard.writeText(summary); toast('Summary copied.'); }
    catch { toast('Could not copy; the summary is in the lede above.'); }
  }
</script>

<section class="hero" class:trace={firstTrace} {@attach (el) => { hero = el; return () => { hero = undefined; }; }} onpointermove={scrub} onpointerleave={() => (hot = null)} aria-label="Front page" data-component="HomeHero" data-enter>
  <div class="copy">
    <p class="greet"><span class="blur" aria-hidden="true">{greeting}</span><span class="sharp">{greeting}</span></p>
    <p class="typed">
      {#if typed !== null}<span aria-hidden="true">{detail.slice(0, typed)}<i class="caret"></i></span><span class="sr-only">{detail}</span>
      {:else}<Termed text={detail} />{/if}
    </p>
    <h2 class="head"><span class="n">{count}</span> <span class="w">{head}</span></h2>
    <div class="pills">
      {#each actions as a, i (a.label)}
        {#if a.href}
          <a class="pill" class:primary={a.kind === 'primary'} href={a.href} style:--i={i}><span class="lbl">{a.label}</span>{#if a.kind === 'primary'}<span class="orb" aria-hidden="true"><Glyph name="arrow-down-right" /></span>{/if}</a>
        {:else}
          <button type="button" class="pill" class:primary={a.kind === 'primary'} onclick={a.onclick} style:--i={i}><span class="lbl">{a.label}</span>{#if a.kind === 'primary'}<span class="orb" aria-hidden="true"><Glyph name="arrow-down-right" /></span>{/if}</button>
        {/if}
      {/each}
      <button type="button" class="pill outline" onclick={copy} style:--i={actions.length}>
        <span class="lbl">Copy this morning's summary</span>
        <svg viewBox="0 0 12 12" role="presentation" focusable="false"><rect x="3.5" y="3.5" width="7" height="7" rx="1" /><path d="M1.5 8.5v-6a1 1 0 0 1 1-1h6" /></svg>
      </button>
    </div>
  </div>

  <div class="readout" aria-hidden="true">
    <span class="t-data time">{readout.time}</span>
    <span class="line">{readout.line}</span>
  </div>

  {#if hours.length > 1}
    <div class="wave" role="slider" tabindex="0" aria-label="The last 24 hours; Left and Right move through the hours" aria-valuemin={0}
      aria-valuemax={hours.length - 1} aria-valuenow={at} aria-valuetext={`${readout.time}: ${readout.line}`} onkeydown={onKey} onblur={() => (hot = null)}>
      <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" role="presentation" focusable="false">
        <defs>
          <pattern id="hero-hatch" width="6" height="6" patternUnits="userSpaceOnUse" patternTransform="rotate(32)"><path d="M0 0v6" stroke="currentColor" stroke-width="0.8" /></pattern>
        </defs>
        <path class="area" d={area} fill="url(#hero-hatch)" />
        <path class="ink" d={line} pathLength="1" />
        <path class="base" d={`M0 ${base}H${W}`} />
        {#each hours as h, i (h.at)}
          {#if h.errors}<rect class="err" x={pts[i].x - 2} y={base + 4} width="4" height={Math.min(12, 3 + h.errors)} />{/if}
        {/each}
      </svg>
      {#if pts[at]}
        <span class="cursor" class:resting={hot === null} style:left={`${(pts[at].x / W) * 100}%`} style:--y={`${(pts[at].y / H) * 100}%`}><i class="dot"></i></span>
      {/if}
      <span class="axis t-data" aria-hidden="true"><span>24 h ago</span><span>12 h</span><span>now</span></span>
    </div>
  {/if}
</section>

<style>
  .hero { position: relative; display: grid; grid-template-columns: minmax(0, 1fr); grid-template-rows: auto auto; gap: var(--size-5) var(--size-8); padding: var(--size-6) 0 0; border-bottom: 2px solid var(--fg); overflow: hidden; }
  @media (width >= 1024px) { .hero { grid-template-columns: minmax(0, 1fr) 300px; padding-top: var(--size-8); } }
  .copy { display: grid; gap: var(--size-3); min-width: 0; align-content: start; }
  .greet { position: relative; display: grid; margin: 0; color: var(--fg-muted); max-width: 56ch; cursor: default; }
  .greet > span { grid-area: 1 / 1; }
  .blur { filter: blur(4px); }
  .sharp { opacity: 0; }
  .greet:hover .blur { opacity: 0; }
  .greet:hover .sharp { opacity: 1; }
  .typed { margin: 0; max-width: 54ch; min-height: calc(var(--text-h2-lh) * 2); font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); color: var(--fg); text-wrap: pretty; }
  .caret { display: inline-block; width: 2px; height: 1em; margin-left: 2px; vertical-align: -0.1em; background: var(--fg); animation: caret-blink 1s step-end infinite; }
  .head { margin: var(--size-2) 0 0; font-size: var(--text-hero); line-height: var(--text-hero-lh); letter-spacing: var(--tracking-hero); font-weight: 500; }
  .head .n { font-family: var(--font-mono); letter-spacing: var(--tracking-display); }
  .head > span { display: inline-block; }
  .pills { display: flex; flex-wrap: wrap; gap: var(--size-2); margin-top: var(--size-4); }
  .pill { position: relative; isolation: isolate; overflow: hidden; display: inline-flex; align-items: center; gap: var(--size-3); height: 40px; padding: 0 var(--size-5); border: 1px solid color-mix(in oklch, var(--fg) 14%, transparent); border-radius: var(--radius-pill); background: var(--bg-app); color: var(--fg); font: inherit; font-size: var(--text-body); text-decoration: none; white-space: nowrap; cursor: pointer; }
  .pill::before { content: ""; position: absolute; inset: 0; z-index: -1; background: var(--fg); scale: 0 1; transform-origin: right; }
  .pill:hover::before, .pill:focus-visible::before { scale: 1 1; transform-origin: left; }
  .pill:hover, .pill:focus-visible { color: var(--bg-app); border-color: var(--fg); }
  .pill.primary { padding-right: 4px; background: var(--fg); color: var(--bg-app); border-color: var(--fg); }
  .pill.primary::before { background: var(--solid); }
  .orb { display: grid; place-items: center; width: 32px; height: 32px; border-radius: var(--radius-pill); background: var(--bg-app); color: var(--fg); }
  .pill.outline { background: transparent; }
  .pill svg { width: 12px; height: 12px; fill: none; stroke: currentColor; stroke-width: 1.2; }
  .readout { display: none; }
  @media (width >= 1024px) {
    .readout { display: grid; align-content: end; gap: var(--size-1); padding-bottom: var(--size-2); text-align: right; }
    .time { color: var(--fg-muted); }
    .line { font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); }
  }
  .wave { position: relative; grid-column: 1 / -1; height: 140px; color: var(--fg); outline-offset: 4px; }
  .wave svg { position: absolute; inset: 0 0 20px; width: 100%; height: calc(100% - 20px); overflow: visible; }
  .area { opacity: 0.38; }
  .ink { fill: none; stroke: var(--fg); stroke-width: 1.5; vector-effect: non-scaling-stroke; }
  .base { stroke: var(--fg); stroke-width: 1; vector-effect: non-scaling-stroke; }
  .err { fill: var(--fg-danger); }
  .cursor { position: absolute; top: 0; bottom: 20px; width: 0; border-left: 1px solid var(--fg); pointer-events: none; }
  .dot { position: absolute; left: -5px; top: calc(var(--y) - 5px); width: 10px; height: 10px; border-radius: var(--radius-pill); background: var(--bg-app); border: 2px solid var(--fg); }
  .axis { position: absolute; left: 0; right: 0; bottom: 0; display: flex; justify-content: space-between; color: var(--fg-muted); font-size: var(--text-micro); }
  @media (prefers-reduced-motion: no-preference) {
    .greet > span { transition: opacity 240ms var(--ease-in-place); }
    .pill::before { transition: scale 260ms var(--ease-enter); }
    .orb { transition: translate 260ms var(--ease-enter); }
    .pill.primary:hover .orb { translate: -3px 0; }
    .pill { animation: pill-rise 400ms calc(400ms + var(--i) * 40ms) var(--ease-enter) both; }
    /* The dash only exists while tracing: with a non-scaling stroke, a resting dash of pathLength 1 would end short. */
    .trace .ink { stroke-dasharray: 1; vector-effect: none; animation: wave-trace 1100ms 200ms var(--ease-enter) both; }
    .trace .area { animation: wave-fill 900ms 700ms var(--ease-enter) both; }
    .cursor { transition: left 120ms var(--ease-in-place); }
    :global(:root[data-idle]) .cursor.resting .dot { animation: arc-breathe 2400ms ease-in-out infinite; }
  }
  @media (prefers-reduced-motion: reduce) { .blur { display: none; } .sharp { opacity: 1; } .caret { display: none; } }
  @media (width < 1024px) {
    .head { font-size: var(--text-hero-hand); line-height: var(--text-hero-hand-lh); }
    .wave { height: 100px; }
  }
  @keyframes -global-pill-rise { from { opacity: 0; translate: 0 8px; } }
  @keyframes -global-wave-trace { from { stroke-dashoffset: 1; } }
  @keyframes -global-wave-fill { from { opacity: 0; } }
</style>
