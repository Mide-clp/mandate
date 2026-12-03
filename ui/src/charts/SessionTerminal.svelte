<!--
  SessionTerminal: the stage on Activity, one AI session as a terminal (component-effects-studio "Terminal"). Each
  line is a real step: the time in mono, the action in plain words, its argument (a page, a query, a file) in mono.
  The current step carries the cursor band; click a line or use [ and ] to move it. A live session ends in a caret
  that blinks once the screen has been still for 1.8 s (idle life) and a scanline sweeps once when a line arrives;
  with Follow live on, the cursor rides the newest line. Fine static scanlines texture the glass; when the event
  stream drops the Signal wrapper outside adds the split. A finished session closes with a quiet "end of session"
  rule, and the glass is only as tall as its steps (200 to 320 px), so a two-step session is not a black void.
  Looks: rows (default) is a plain list on the app's surface: sans throughout, times as tabular figures, the current
  step on bg.element, and while live a quiet liveWord line instead of a caret; no glass, scanlines or sweep. terminal is
  the glass described above, opt-in for an app whose design asks for it.
  Props: lines, current (bindable index), live, loading, look, liveWord, empty (sentence when the session has no steps stored).
Shared by platform/ui (decision D23): plain SessionLine rows; the end and loading words are props (endWord, loadingWord). Meme Desk's ReasoningTrail
  can use it for a review's steps.
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import type { SessionLine as TermLine } from './types';
  import { motion } from '../motion/motion.svelte';
  let { lines, current = $bindable(0), live = false, loading = false, endWord = 'end of session', loadingWord = 'Reading the steps...', label = 'Steps', look = 'rows', liveWord = 'Working...' }: {
    lines: TermLine[]; current?: number; live?: boolean; loading?: boolean; endWord?: string; loadingWord?: string; label?: string;
    look?: 'rows' | 'terminal'; liveWord?: string;
  } = $props();
  const pad = (n: number) => String(n).padStart(2, '0');
  const hhmm = (iso: string | number) => { const d = new Date(iso); return Number.isNaN(d.getTime()) ? 'n/a' : `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`; };
  const hhmmss = (iso: string | number) => { const d = new Date(iso); return Number.isNaN(d.getTime()) ? 'n/a' : `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}:${pad(d.getUTCSeconds())}`; };

  let log = $state<HTMLOListElement>();
  let sweep = $state(false);
  let count = 0;
  $effect(() => {
    const n = lines.length;
    untrack(() => {
      if (look === 'terminal' && live && n > count && count > 0 && !motion.reduced) { sweep = false; requestAnimationFrame(() => { sweep = true; }); }
      count = n;
    });
  });
  $effect(() => {
    const i = current;
    // Scroll the log itself, never the page: the cursor line stays in view inside the glass.
    untrack(() => {
      const el = log?.querySelector<HTMLElement>(`[data-i="${i}"]`);
      if (!log || !el) return;
      const top = el.offsetTop, bottom = top + el.offsetHeight;
      if (top < log.scrollTop) log.scrollTop = top - 8;
      else if (bottom > log.scrollTop + log.clientHeight) log.scrollTop = bottom - log.clientHeight + 8;
    });
  });
</script>

<div class="term" data-component="SessionTerminal" data-look={look}>
  <ol class="log" bind:this={log} aria-label={label}>
    {#each lines as l, i (l.key)}
      <li data-i={i} data-kind={l.kind} data-tone={l.tone} aria-current={i === current ? 'step' : undefined}>
        <button type="button" class="line" onclick={() => (current = i)}>
          <time class="t" datetime={l.at}>{hhmmss(l.at)}</time>
          <span class="v">{l.verb}</span>
          {#if l.arg}<span class="a">{l.arg}</span>{/if}
        </button>
      </li>
    {/each}
    {#if live && look === 'terminal'}<li class="caretline" aria-hidden="true"><span class="t">&nbsp;</span><span class="caret"></span></li>{/if}
    {#if live && look === 'rows'}<li class="wait" aria-hidden="true"><span class="t">&nbsp;</span><span class="v muted">{liveWord}</span></li>{/if}
    {#if !live && !loading && lines.length}<li class="endline t-data" aria-hidden="true"><span>{endWord}</span></li>{/if}
    {#if loading}<li class="wait" aria-hidden="true"><span class="t">&nbsp;</span><span class="v">{loadingWord}</span></li>{/if}
  </ol>
  {#if sweep}<span class="sweep" aria-hidden="true" onanimationend={() => (sweep = false)}></span>{/if}
</div>

<style>
  .term { position: relative; isolation: isolate; overflow: hidden; border-radius: var(--radius-card, var(--radius-lg)); background: var(--bg-surface, var(--bg-app)); color: var(--fg); border: 1px solid var(--border-subtle); }
  .term[data-look="terminal"] { border: 0; border-radius: var(--radius-lg); background: var(--fg); color: var(--bg-app); }
  :global([data-theme="night"]) .term[data-look="terminal"] { background: var(--bg-inset); color: var(--fg); border: 1px solid var(--border-subtle); }
  .term[data-look="terminal"]::after { content: ""; position: absolute; inset: 0; z-index: 2; pointer-events: none; background-image: repeating-linear-gradient(0deg, transparent 0 2px, color-mix(in oklch, var(--bg-app) 5%, transparent) 2px 3px); }
  .log { position: relative; margin: 0; padding: var(--size-3) 0; list-style: none; min-height: 200px; max-height: 320px; overflow-y: auto; scrollbar-width: thin; }
  [data-look="rows"] .log { min-height: 0; }
  :global([data-stage].focus) .log { height: min(68dvh, 640px); max-height: none; }
  li { position: relative; }
  .line { display: grid; grid-template-columns: 72px minmax(0, max-content) minmax(0, 1fr); column-gap: var(--size-3); align-items: baseline; width: 100%; padding: 3px var(--size-4); border: 0; background: none; color: inherit; text-align: left; font: inherit; cursor: pointer; }
  .t { font-variant-numeric: tabular-nums; color: var(--fg-muted); font-size: var(--text-secondary); line-height: var(--text-secondary-lh); }
  .a { color: var(--fg-muted); font-size: var(--text-secondary); line-height: var(--text-secondary-lh); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .muted { color: var(--fg-muted); font-weight: 400; }
  li[data-tone="bad"] .v { color: var(--fg-danger); }
  li[aria-current="step"] .line { background: var(--bg-element); }
  @media (hover: hover) { .line:hover { background: var(--bg-element-hover); } }
  [data-look="terminal"] .t { color: inherit; font-family: var(--font-code); font-size: var(--text-label); line-height: var(--text-secondary-lh); opacity: 0.72; }
  .v { font-weight: 500; white-space: nowrap; }
  [data-look="terminal"] .a { color: inherit; font-family: var(--font-code); font-size: var(--text-secondary); line-height: var(--text-secondary-lh); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; opacity: 0.86; }
  :global([data-theme="night"]) .term[data-look="terminal"] .v { color: var(--fg-success); }
  [data-look="terminal"] li[data-tone="bad"] .v { color: var(--color-danger-6); }
  :global([data-theme="night"]) .term[data-look="terminal"] li[data-tone="bad"] .v { color: var(--fg-danger); }
  [data-look="terminal"] li[aria-current="step"] .line { background: color-mix(in oklch, var(--bg-app) 14%, transparent); box-shadow: inset 2px 0 0 var(--bg-app); }
  :global([data-theme="night"]) .term[data-look="terminal"] li[aria-current="step"] .line { background: color-mix(in oklch, var(--fg) 10%, transparent); box-shadow: inset 2px 0 0 var(--fg); }
  @media (hover: hover) { [data-look="terminal"] .line:hover { background: color-mix(in oklch, var(--bg-app) 8%, transparent); } }
  .caretline, .wait { display: grid; grid-template-columns: 72px auto; column-gap: var(--size-3); padding: 3px var(--size-4); }
  .endline { display: flex; align-items: center; gap: var(--size-3); padding: var(--size-3) var(--size-4) 0; font-size: var(--text-micro); opacity: 0.72; letter-spacing: var(--label-tracking); text-transform: var(--label-case); }
  .endline::before, .endline::after { content: ""; flex: 1; height: 1px; background: currentColor; opacity: 0.4; }
  .caret { display: inline-block; width: 0.6em; height: 1.05em; background: currentColor; align-self: center; }
  @media (prefers-reduced-motion: no-preference) {
    .term { --motion-blink: 1060ms; --motion-sweep: 900ms; }
    :global([data-stage][data-idle]) .caret { animation: blink var(--motion-blink) step-end infinite; }
    .sweep { position: absolute; left: 0; right: 0; top: 0; height: 46px; z-index: 3; pointer-events: none; background-image: linear-gradient(transparent, color-mix(in oklch, var(--bg-app) 10%, transparent) 60%, transparent); animation: sweep var(--motion-sweep) linear both; }
  }
  @keyframes -global-blink { 50% { opacity: 0; } }
  @keyframes -global-sweep { from { opacity: 1; translate: 0 0; } to { opacity: 0; translate: 0 380px; } }
  @media (width < 1024px) {
    .log { min-height: 160px; max-height: 52dvh; }
    .line { grid-template-columns: 64px minmax(0, 1fr); }
    .a { grid-column: 2; }
  }
</style>
