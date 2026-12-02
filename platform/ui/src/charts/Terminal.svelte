<!--
  Terminal: an AI session's transcript (component-effects-studio terminal, ported from
  console/prototypes/studio/terminal.html). Monospace lines on ink with a > prompt: each action the AI took is a step
  that opens to show exactly what it sent; the claims it recorded and how it ended follow. In a live session, lines
  that arrive while the page is open type out within 240 ms each (more than two queued print whole), a brighter line
  sweeps down the log once per arrival over the static scanlines, and the caret sits after the last line: solid while
  typing, blinking when idle. Finished sessions print whole with no caret. When the event stream drops during a live
  session, the log glitches once (260 ms), holds a faint colour split and denser scanlines with a status line counting
  the seconds, and resolves cleanly (220 ms) when it returns. Every line reaches assistive tech whole, once
  (role=log); the typed copy is aria-hidden. Reduced motion: no typing, sweep, blink or glitch; the words remain.
  Props: lines (TermLine[]), live, stream ('live' | 'lost' | 'back'), lostFor (seconds), head, tail.
Shared by platform/ui (decision D23): fill is a prop (absolute inside a stage, default off); replay types every line once a session for the key it
  names (the newest review on Meme Desk's review page), each line within 240 ms, any input printing the rest whole;
  lostWord is the stale status line.
  Props also: fill, replay (draw-once key), lostWord (receives the seconds).
-->
<script lang="ts">
  import type { TermLine } from './types';
  import { onMount, tick } from 'svelte';
  import { motion } from '../motion/motion.svelte';
  import { drawnOnce } from './draw';
  let { lines, live, stream = 'live', lostFor = 0, head, tail, selected = $bindable(null), follow = true, arrive = { key: '', dir: 1 }, fill = false, replay, lostWord = (s: number) => `Signal lost ${s} s ago. Showing what arrived before; nothing is lost.` }: {
    lines: TermLine[]; live: boolean; stream?: 'live' | 'lost' | 'back'; lostFor?: number; head: string; tail: string; selected?: string | null; follow?: boolean; arrive?: { key: string; dir: number };
    fill?: boolean; replay?: string; lostWord?: (s: number) => string;
  } = $props();
  let replaying = false;

  let log: HTMLDivElement;
  /** Characters shown per key while typing; a key absent here prints whole. */
  let typed = $state<Record<string, number>>({});
  let typing = $state(false);
  let sweepN = $state(0);
  let fresh = $state(false);
  // Bookkeeping only, never rendered: a plain Set on purpose.
  // eslint-disable-next-line svelte/prefer-svelte-reactivity
  const known = new Set<string>();
  let mounted = false;
  const queue: TermLine[] = [];

  function pump() {
    if (typing) return;
    const job = queue.shift();
    if (!job) { replaying = false; return; }
    // Data never waits: a line types within 240 ms however long it is; a backlog over two prints whole.
    if (motion.reduced || (queue.length > 2 && !replaying)) { delete typed[job.key]; typed = { ...typed }; pump(); return; }
    typing = true;
    const per = Math.min(18, 240 / Math.max(1, job.text.length)); const t0 = performance.now();
    const step = (now: number) => {
      const n = Math.min(job.text.length, Math.floor((now - t0) / per) + 1);
      typed = { ...typed, [job.key]: n };
      stick();
      if (n < job.text.length) requestAnimationFrame(step);
      else { const { [job.key]: _, ...rest } = typed; void _; typed = rest; typing = false; pump(); }
    };
    requestAnimationFrame(step);
  }
  let atBottom = true;
  const stick = () => { if (follow && atBottom && log) log.scrollTop = log.scrollHeight; };

  $effect(() => {
    const ks = lines.map((l) => l.key);
    if (!mounted) { ks.forEach((k) => known.add(k)); return; }
    const arrivals = lines.filter((l) => !known.has(l.key));
    if (!arrivals.length) return;
    arrivals.forEach((l) => known.add(l.key));
    if (!live || document.visibilityState !== 'visible') { tick().then(stick); return; }
    for (const l of arrivals) { typed = { ...typed, [l.key]: 0 }; queue.push(l); }
    if (!motion.reduced) sweepN++;
    tick().then(() => { stick(); pump(); });
  });
  onMount(() => {
    mounted = true;
    if (live) stick(); else atBottom = false;
    if (replay && !motion.reduced && lines.length && drawnOnce(`term:${replay}`)) {
      replaying = true;
      for (const l of lines) { typed = { ...typed, [l.key]: 0 }; queue.push(l); }
      const all = () => { replaying = false; queue.length = 0; typed = {}; typing = false; };
      addEventListener('keydown', all, { once: true, capture: true });
      addEventListener('pointerdown', all, { once: true, capture: true });
      sweepN++;
      tick().then(pump);
      return () => { removeEventListener('keydown', all, true); removeEventListener('pointerdown', all, true); };
    }
  });

  // The glitch runs once on the frame the stream drops (data-fresh for 300 ms), never again while it stays down.
  let prevStream: 'live' | 'lost' | 'back' = 'live';
  $effect(() => {
    if (stream === 'lost' && prevStream !== 'lost') { fresh = true; const t = setTimeout(() => (fresh = false), 300); prevStream = stream; return () => clearTimeout(t); }
    prevStream = stream;
  });
  const steps = $derived(lines.filter((l) => l.detail));
  /** Up and Down move the selected step; the selected line scrolls into view. */
  export function move(d: number) {
    if (!steps.length) return;
    const i = steps.findIndex((l) => l.key === selected);
    const n = Math.max(0, Math.min(steps.length - 1, i < 0 ? 0 : i + d));
    selected = steps[n].key;
    tick().then(() => log?.querySelector(`[data-key="${selected}"]`)?.scrollIntoView({ block: 'nearest' }));
  }
  function onkey(e: KeyboardEvent) { if (e.key === 'ArrowDown') move(1); else if (e.key === 'ArrowUp') move(-1); else return; e.preventDefault(); }
  // Another session: the transcript arrives from the side the operator moved to, with a slight overshoot (780 ms).
  let term: HTMLElement;
  let arrived = '';
  $effect(() => {
    const k = arrive.key; if (!k || k === arrived) return;
    const first = !arrived; arrived = k;
    if (first || motion.reduced || !term) return;
    term.animate([{ opacity: 0.2, translate: `${arrive.dir * 56}px 0` }, { opacity: 1, translate: '0 0' }], { duration: 780, easing: 'cubic-bezier(.34, 1.36, .5, 1)' });
  });
  const shown = (l: TermLine) => (l.key in typed ? l.text.slice(0, typed[l.key]) : l.text);
  const last = $derived(lines.at(-1)?.key);
</script>

<section bind:this={term} class="term" class:fill class:typing data-stream={stream} data-fresh={fresh ? '' : undefined} data-live={live ? 'true' : undefined} aria-label="Transcript" data-component="Terminal">
  <div class="bar t-caption" data-mono>
    <span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>
    <span class="head">{head}</span>
    <span class="tail">{tail}</span>
  </div>
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <div class="log" bind:this={log} role="log" aria-live={live ? 'polite' : 'off'} aria-relevant="additions" tabindex="-1" onkeydown={onkey} onscroll={() => { atBottom = log.scrollHeight - log.scrollTop - log.clientHeight < 24; }}>
    {#each lines as l (l.key)}
      <div class="ln" data-kind={l.kind}>
        {#if l.detail}
          <button type="button" class="step" aria-pressed={selected === l.key} data-key={l.key} onclick={() => (selected = l.key)}>
            <span class="sr-only">{l.text}</span>
            <span class="vis" aria-hidden="true">{shown(l)}{#if live && l.key === last}<span class="caret"></span>{/if}</span>
            {#if l.at}<span class="at" aria-hidden="true">{l.at}</span>{/if}
          </button>
        {:else}
          <span class="sr-only">{l.text}</span>
          <span class="vis plain" aria-hidden="true">{shown(l)}{#if live && l.key === last}<span class="caret"></span>{/if}</span>
        {/if}
      </div>
    {/each}
  </div>
  {#key sweepN}{#if sweepN}<div class="sweep" aria-hidden="true"></div>{/if}{/key}
  {#if stream === 'lost'}
    <p class="lost" role="status">{lostWord(lostFor)}</p>
  {/if}
</section>

<style>
  .term { --t-bg: var(--color-neutral-12); --t-fg: var(--color-neutral-1); --t-prompt: var(--bg-mark); --t-ok: var(--color-success-3); --t-warn: var(--color-danger-3);
    position: relative; isolation: isolate; overflow: hidden; border-radius: var(--radius-lg); background: var(--t-bg); color: var(--t-fg); border: 1px solid var(--border-subtle); }
  :global([data-theme="night"]) .term { --t-fg: var(--color-success-3); --t-prompt: var(--fg-success); --t-ok: var(--fg-success); --t-warn: var(--fg-warning); }
  .bar { display: flex; align-items: center; gap: var(--size-3); height: 38px; padding: 0 var(--size-4); border-bottom: 1px solid var(--border-strong); color: var(--t-fg); opacity: 0.8; }
  .dots { display: flex; gap: 6px; }
  .dots i { width: 9px; height: 9px; border-radius: 50%; background: var(--t-fg); opacity: 0.3; }
  .head { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .tail { margin-left: auto; white-space: nowrap; }
  .log { position: relative; max-height: 560px; min-height: 120px; overflow-y: auto; margin: 0; padding: var(--size-3) var(--size-4) var(--size-4); font-family: var(--font-mono); font-size: var(--text-secondary); line-height: var(--text-body-lh); scrollbar-width: thin; }
  .ln { overflow-wrap: anywhere; }
  .step { min-height: 24px; align-items: center; display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--size-3); width: 100%; text-align: left; color: inherit; cursor: pointer; border-radius: 4px; padding: 0 var(--size-1); margin: 0 calc(-1 * var(--size-1)); }
  .step:hover { background: var(--layer-hover); }
  .step[aria-pressed="true"] { background: color-mix(in oklch, var(--t-prompt) 18%, transparent); box-shadow: inset 2px 0 0 var(--t-prompt); }
  .vis { white-space: pre-wrap; }
  .at { opacity: 0.5; }
  [data-kind="cmd"] .vis { color: var(--t-prompt); }
  [data-kind="ok"] .vis { color: var(--t-ok); }
  [data-kind="warn"] .vis, [data-kind="err"] .vis { color: var(--t-warn); }
  [data-kind="dim"] .vis, [data-kind="out"] .vis { opacity: 0.72; }
  .plain { display: block; }
  .fill { position: absolute; inset: 40px var(--size-3) 64px 60px; display: grid; grid-template-rows: auto minmax(0, 1fr); }
  .fill .log { max-height: none; }
  .caret { display: inline-block; width: 0.6em; height: 1.05em; vertical-align: -0.18em; margin-left: 1px; background: var(--t-fg); }
  @media (prefers-reduced-motion: no-preference) { .term:not(.typing) .caret { animation: detail-blink var(--detail-blink-ms, 1060ms) step-end infinite; } }
  @keyframes -global-detail-blink { 50% { opacity: 0; } }
  /* Static scanlines at low strength; a brighter band sweeps once per arriving line. */
  .term::after { content: ""; position: absolute; inset: 38px 0 0; z-index: 2; pointer-events: none; background-image: repeating-linear-gradient(0deg, transparent 0 2px, color-mix(in oklch, var(--color-neutral-12) 30%, transparent) 2px 3px); }
  .sweep { position: absolute; left: 0; right: 0; top: 38px; height: 46px; z-index: 3; pointer-events: none; opacity: 0; background-image: linear-gradient(transparent, color-mix(in oklch, var(--t-fg) 9%, transparent) 60%, transparent); }
  @media (prefers-reduced-motion: no-preference) { .sweep { animation: detail-sweep var(--detail-sweep-ms, 900ms) linear both; } }
  @keyframes -global-detail-sweep { from { opacity: 1; translate: 0 0; } to { opacity: 0; translate: 0 380px; } }
  /* Signal lost: glitch in once, hold a faint split and denser lines, resolve on return. */
  [data-stream="lost"]::after { background-image: repeating-linear-gradient(0deg, transparent 0 1px, color-mix(in oklch, var(--color-neutral-12) 55%, transparent) 1px 2px); }
  [data-stream="lost"] .log { text-shadow: -0.6px 0 var(--rgb-a, oklch(0.62 0.25 0 / 0.55)), 0.6px 0 var(--rgb-b, oklch(0.72 0.14 220 / 0.55)); }
  @media (prefers-reduced-motion: no-preference) {
    [data-stream="lost"][data-fresh] .log { animation: detail-glitch var(--detail-glitch-ms, 260ms) steps(1, end) both; }
    [data-stream="back"] .log { animation: detail-resolve var(--detail-resolve-ms, 220ms) var(--ease-enter) both; }
  }
  @keyframes -global-detail-glitch { 0% { translate: -3px 0; clip-path: inset(0 0 60% 0); } 20% { translate: 4px 0; clip-path: inset(35% 0 25% 0); } 40% { translate: -2px 0; clip-path: inset(70% 0 0 0); } 60% { translate: 2px 0; clip-path: inset(10% 0 50% 0); } 80%, 100% { translate: 0 0; clip-path: none; } }
  @keyframes -global-detail-resolve { from { filter: blur(0.6px); } to { filter: none; } }
  .lost { position: absolute; left: var(--size-4); right: var(--size-4); bottom: var(--size-3); z-index: 4; margin: 0; padding: var(--size-2) var(--size-3); border: 1px solid var(--t-warn); color: var(--t-warn); background: var(--t-bg); font-family: var(--font-mono); font-size: var(--text-label); line-height: var(--text-label-lh); }
  @media (width < 1024px) { .fill { inset: var(--size-3) var(--size-2) calc(min(40dvh, 340px) + 56px) var(--size-2); top: 60px; }
    .log { max-height: 420px; font-size: var(--text-label); line-height: var(--text-secondary-lh); padding: var(--size-3); } }
</style>
