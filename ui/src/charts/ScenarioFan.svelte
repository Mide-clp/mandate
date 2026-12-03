<!--
  ScenarioFan: the bear, base and bull cases fanning out from today over the time frame (the asset page redesign,
  motion idea 6). Each path runs from 0% today to the case's implied move against its benchmark at the horizon; its
  weight follows its probability, so the likely case is the heaviest line. Beside the fan, one row per case with its
  probability, its move and what it assumes (the table is the reading; the fan is the picture). Hovering or focusing a
  case lights its path and dims the others. When the fan first scrolls into view the paths open from a single line
  (each from the origin, 60 ms apart, with a slight overshoot) and settle; reduced motion draws them open.
  Props: cases ({ name, probability, implied_change_pct, assumption }[]), benchmark (BTC, SOL, SPY), horizon (days).
  Hooks: [data-component="ScenarioFan"], [data-case={name}], [data-hot].
Shared by platform/ui (decision D23): the case words, the order and the caption are props, so a console names its own cases.
  Props also: order (case names top to bottom), caseWord (name to label), caption, noMoveWord.
-->
<script lang="ts">
  import { motion } from '../motion/motion.svelte';
  import { onFirstSight } from '../motion/seen';

  type Case = { name: string; probability: number | null; implied_change_pct: number | null; assumption: string };
  let { cases, benchmark = 'BTC', horizon = null, order: orderProp, caseWord, caption, noMoveWord = 'no move given' }: {
    cases: Case[]; benchmark?: string; horizon?: number | null; order?: string[]; caseWord?: (name: string) => string; caption?: string; noMoveWord?: string;
  } = $props();
  const cap = (s: string) => (caseWord ? caseWord(s) : s ? s[0].toUpperCase() + s.slice(1) : s);
  const signedPct = (v: number, d = 1) => `${v > 0 ? '+' : v < 0 ? '-' : ''}${Math.abs(v).toFixed(d)}%`;

  const W = 320, H = 160, PADY = 14;
  const order = $derived(orderProp ?? ['bull', 'base', 'bear']);
  const list = $derived([...cases].sort((a, b) => order.indexOf(a.name) - order.indexOf(b.name)));
  const drawn = $derived(list.filter((c) => c.implied_change_pct !== null));
  const geo = $derived.by(() => {
    if (!drawn.length) return null;
    const vs = [0, ...drawn.map((c) => c.implied_change_pct as number)];
    const hi = Math.max(...vs), lo = Math.min(...vs);
    const span = hi - lo || 10;
    const y = (v: number) => PADY + ((hi - v) / span) * (H - 2 * PADY);
    return {
      zero: y(0),
      paths: drawn.map((c) => {
        const end = y(c.implied_change_pct as number);
        // a gentle curve: leave flat, then bend toward the end
        return { c, end, d: `M0 ${y(0).toFixed(1)} C ${W * 0.45} ${y(0).toFixed(1)}, ${W * 0.6} ${end.toFixed(1)}, ${W} ${end.toFixed(1)}`, w: 1.25 + (c.probability ?? 0.2) * 7 };
      }),
    };
  });
  let hot = $state<string | null>(null);
  let svg = $state<SVGSVGElement>();

  function open(node: HTMLElement) {
    if (motion.reduced || typeof IntersectionObserver === 'undefined') return;
    return onFirstSight(node, (how) => {
      if (how === 'jump' || !svg || !geo) return;
      const z = geo.zero;
      svg.querySelectorAll<SVGPathElement>('path[data-path]').forEach((p, i) => {
        p.animate([{ transform: `translateY(${z}px) scaleY(0) translateY(${-z}px)`, opacity: 0.4 }, { transform: 'translateY(0) scaleY(1.06)', opacity: 1, offset: 0.75 }, { transform: 'scaleY(1)', opacity: 1 }],
          { duration: 720, delay: 120 + i * 60, easing: 'cubic-bezier(0.22, 1, 0.36, 1)', fill: 'backwards' });
      });
    });
  }
</script>

{#if list.length}
  <figure class="fan" data-component="ScenarioFan" data-hot={hot ?? undefined} {@attach open}>
    {#if geo}
      <div class="plot">
        <svg bind:this={svg} viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" aria-hidden="true" focusable="false">
          <line class="zero" x1="0" x2={W} y1={geo.zero} y2={geo.zero} />
          {#each geo.paths as p (p.c.name)}
            <path data-path d={p.d} class="case" data-name={p.c.name} class:dim={hot !== null && hot !== p.c.name} style:stroke-width={p.w} />
          {/each}
        </svg>
        <span class="t-micro today">Today</span>
        <span class="t-micro end">{horizon ? `${horizon} days` : 'Horizon'}</span>
      </div>
    {/if}
    <ol class="cases">
      {#each list as c (c.name)}
        <li data-case={c.name}>
          <button type="button" class="case-row" aria-pressed={hot === c.name} onpointerenter={() => (hot = c.name)} onpointerleave={() => (hot = null)}
            onfocus={() => (hot = c.name)} onblur={() => (hot = null)} onclick={() => (hot = hot === c.name ? null : c.name)}>
            <span class="t-label nm"><i class="sw" data-name={c.name} aria-hidden="true"></i>{cap(c.name)}</span>
            <span class="t-data">{c.probability !== null ? `${Math.round(c.probability * 100)}%` : 'n/a'}</span>
            <span class="t-data mv" data-dir={(c.implied_change_pct ?? 0) < 0 ? 'down' : 'up'}>{c.implied_change_pct !== null ? `${signedPct(c.implied_change_pct, 0)} vs ${benchmark}` : noMoveWord}</span>
          </button>
          <p class="t-caption as">{c.assumption}</p>
        </li>
      {/each}
    </ol>
    <figcaption class="t-caption cap">{caption ?? `Each line runs from today to the case's move against ${benchmark}; heavier lines are likelier cases.`}</figcaption>
  </figure>
{/if}

<style>
  .fan { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-4); margin: 0; min-width: 0; }
  @media (width >= 1024px) { .fan { grid-template-columns: minmax(0, 5fr) minmax(0, 6fr); align-items: start; } .cap { grid-column: 1 / -1; } }
  .plot { position: relative; height: 168px; padding-bottom: var(--text-micro-lh); }
  svg { display: block; width: 100%; height: 160px; overflow: visible; }
  .zero { stroke: var(--fg-muted); stroke-width: 1; stroke-dasharray: 2 4; vector-effect: non-scaling-stroke; }
  .case { fill: none; stroke: var(--fg); stroke-linecap: round; vector-effect: non-scaling-stroke; opacity: 0.9; transition: opacity var(--motion-base) var(--ease-in-place); transform-box: view-box; }
  .case[data-name="bull"] { stroke: var(--fg-success); }
  .case[data-name="bear"] { stroke: var(--fg-danger); }
  .case.dim { opacity: 0.18; }
  .today, .end { position: absolute; bottom: 0; color: var(--fg-muted); }
  .today { left: 0; } .end { right: 0; }
  .cases { display: grid; gap: var(--size-2); margin: 0; padding: 0; list-style: none; }
  .case-row { display: grid; grid-template-columns: minmax(0, 1fr) auto auto; gap: var(--size-3); align-items: baseline; width: 100%; min-height: var(--size-8); padding: var(--size-1) 0; text-align: left; color: var(--fg); cursor: pointer; border-bottom: 1px solid var(--border-subtle); }
  .case-row:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; border-radius: var(--radius-md); }
  .nm { display: inline-flex; align-items: center; gap: var(--size-2); }
  .sw { width: 14px; height: 3px; border-radius: var(--radius-xs); background: var(--fg); }
  .sw[data-name="bull"] { background: var(--fg-success); }
  .sw[data-name="bear"] { background: var(--fg-danger); }
  .mv[data-dir="down"] { color: var(--fg-danger); }
  .mv[data-dir="up"] { color: var(--fg-success); }
  .as { margin: var(--size-1) 0 0; color: var(--fg-muted); text-wrap: pretty; }
  .fan[data-hot] li:not([data-case]) { opacity: 1; }
  .cap { margin: 0; color: var(--fg-muted); }
</style>
