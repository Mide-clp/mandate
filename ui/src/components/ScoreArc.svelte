<!--
  ScoreArc: an evidence score 0 to 100 as an ink arc on a hairline ring (the case stage's figure). The arc draws from
  12 o'clock to its value over 600 ms each time it mounts (a new find turns in), and its end dot breathes slowly when
  the operator has been still for 1.8 s (idle life, after Feather Atlas). The number sits in the middle in mono with
  "/100" and the word "evidence". Reduced motion: drawn at once, no breathing.
  Shared by platform/ui (decision D23): word, slug and max let a console show its own score (a rug risk score, a
  gate's share met); label replaces the printed number.
  Props: score (0 to max or null), word, slug (glossary term, null for none), max (default 100), label, size (px, default 104), big (the number as a display figure, for rings of 112 px
  and up: the case stage's score).
-->
<script lang="ts">
  import Term from './Term.svelte';
  let { score, size = 104, big = false, word = 'evidence', slug = 'evidence-score', max = 100, label }: {
    score: number | null; size?: number; big?: boolean; word?: string; slug?: string | null; max?: number; label?: string;
  } = $props();
  const r = 42;
  const c = 2 * Math.PI * r;
  const v = $derived(score === null ? 0 : Math.max(0, Math.min(100, (score / max) * 100)));
  const end = $derived.by(() => { const a = (v / 100) * 2 * Math.PI - Math.PI / 2; return { x: 50 + r * Math.cos(a), y: 50 + r * Math.sin(a) }; });
</script>

<figure class="arc" class:big style:width={`${size}px`} style:height={`${size}px`} style:--c={c} style:--off={c * (1 - v / 100)} data-component="ScoreArc">
  <svg viewBox="0 0 100 100" role="presentation" focusable="false">
    <circle class="track" cx="50" cy="50" r={r} />
    {#if score !== null}
      <circle class="value" cx="50" cy="50" r={r} transform="rotate(-90 50 50)" />
      <circle class="tip" cx={end.x} cy={end.y} r="3.2" />
    {/if}
  </svg>
  <figcaption>
    <span class="n">{score === null ? 'n/a' : (label ?? Math.round(score))}</span>{#if score !== null && !label}<span class="of">/{max}</span>{/if}
    <span class="w">{#if slug}<Term {slug}>{word}</Term>{:else}{word}{/if}</span>
  </figcaption>
</figure>

<style>
  .arc { position: relative; margin: 0; flex: none; }
  svg { width: 100%; height: 100%; overflow: visible; }
  .track { fill: none; stroke: var(--border-subtle); stroke-width: 2; }
  .value { fill: none; stroke: var(--fg); stroke-width: 3; stroke-linecap: round; stroke-dasharray: var(--c); stroke-dashoffset: var(--off); }
  .tip { fill: var(--fg); transform-box: fill-box; transform-origin: center; }
  figcaption { position: absolute; inset: 0; display: grid; place-content: center; justify-items: center; grid-template-columns: auto auto; column-gap: 1px; align-items: baseline; }
  .n { font-family: var(--font-figure); font-variant-numeric: var(--figure-numeric); font-size: var(--text-h1); line-height: var(--text-h1-lh); font-weight: 500; font-feature-settings: "calt" 0; }
  .big .n { font-size: var(--text-display-hand); line-height: var(--text-display-hand-lh); letter-spacing: var(--tracking-display); }
  .big .track { stroke-width: 1.5; }
  .big .value { stroke-width: 4; }
  .of { font-family: var(--font-figure); font-size: var(--text-micro); color: var(--fg-muted); }
  .w { grid-column: 1 / -1; font-size: var(--text-micro); line-height: var(--text-micro-lh); letter-spacing: var(--label-tracking); text-transform: var(--label-case); color: var(--fg-muted); }
  @media (prefers-reduced-motion: no-preference) {
    .value { animation: arc-draw 600ms var(--ease-enter) both; }
    .tip { animation: arc-tip-in 200ms 520ms var(--ease-enter) both; }
    :global(:root[data-idle]) .tip { animation: arc-breathe 2400ms ease-in-out infinite; }
  }
  @keyframes -global-arc-draw { from { stroke-dashoffset: var(--c); } }
  @keyframes -global-arc-tip-in { from { opacity: 0; scale: 0.4; } }
  @keyframes -global-arc-breathe { 50% { scale: 1.3; } }
</style>
