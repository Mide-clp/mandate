<!--
  BundleStage: the Deep dive page's stage (interaction-feel; wireframe docs/design/wireframes/bundle.md). The research
  job drawn as its flow: the researchers this bundle's kind runs (a coin's four, a stock's five with the technicals
  step, or any other number), then the devil's advocate, then the final review, joined by ink lines that darken once
  the role upstream finished. Up to five researchers stack in one column; six to ten wrap into two and more into
  three, drawn tighter past four rows, so the column never runs out of the frame; wrapped researchers join the next
  stage through one bracket instead of lines crossing their neighbours. Past what the frame holds, the flow scrolls
  rather than clips. Each role is a tab (Left and Right, Home and End): the
  selected one carries the ink border and, after 1.8 s still, a halo that breathes. A role finishing while the page is
  open inks in (component-signature-motion Ink-in: values swap at once, the segment draws from the left over 200 ms,
  the node settles from 0.55 to full; a second finish waits at 0.55, three or more ink together). Reduced motion: the
  segment fills at once and the halo stays still.
  Props: steps (Step[]), selected (bindable role), onselect (role, dir).
-->
<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { motion } from '#lib/motion.svelte';
  import type { Step, StepState } from './types';
  let { steps, selected = $bindable(), onselect }: { steps: Step[]; selected: string; onselect?: (role: string, dir: number) => void } = $props();

  const finished = (s: StepState) => s === 'done' || s === 'failed';
  let mounted = false;
  // Bookkeeping only, never rendered: a plain Set on purpose.
  // eslint-disable-next-line svelte/prefer-svelte-reactivity
  const seen = new Set<string>();
  let inking = $state<string[]>([]);
  let waiting = $state<string[]>([]);
  let timer: ReturnType<typeof setTimeout> | undefined;
  function pump() {
    if (inking.length || !waiting.length) return;
    const batch = waiting.length >= 3 ? [...waiting] : [waiting[0]];
    inking = batch; waiting = waiting.filter((r) => !batch.includes(r));
    timer = setTimeout(() => { inking = []; pump(); }, 220);
  }
  $effect(() => {
    const fin = steps.filter((s) => finished(s.state)).map((s) => s.role);
    if (!mounted) { fin.forEach((r) => seen.add(r)); return; }
    const fresh = fin.filter((r) => !seen.has(r));
    if (!fresh.length) return;
    fresh.forEach((r) => seen.add(r));
    if (document.visibilityState !== 'visible') return;
    waiting = [...waiting, ...fresh]; pump();
  });
  const stateOf = (s: Step) => (inking.includes(s.role) ? 'inking' : waiting.includes(s.role) ? 'ink-wait' : s.state);

  // Idle: the selected node's halo breathes once the operator has been still for 1.8 s.
  let idle = $state(false);
  let idleTimer: ReturnType<typeof setTimeout> | undefined;
  const poke = () => { idle = false; clearTimeout(idleTimer); idleTimer = setTimeout(() => (idle = true), 1800); };

  const research = $derived(steps.filter((s) => s.group === 'research'));
  const advocate = $derived(steps.filter((s) => s.group === 'advocate'));
  const review = $derived(steps.filter((s) => s.group === 'review'));
  const order = $derived([...research, ...advocate, ...review]);
  // how the research column wraps: one column up to five roles, two up to ten, three past that
  const rcols = $derived(research.length <= 5 ? 1 : research.length <= 10 ? 2 : 3);
  const rrows = $derived(Math.ceil(research.length / rcols));
  const at = $derived(order.findIndex((s) => s.role === selected));

  let box: HTMLDivElement;
  let lines = $state<{ d: string; inked: boolean }[]>([]);
  let w = $state(0), h = $state(0);
  function measure() {
    if (!box) return;
    const r = box.getBoundingClientRect(); w = r.width; h = r.height;
    const pos = (role: string) => { const el = box.querySelector<HTMLElement>(`[data-node="${role}"]`); if (!el || !el.offsetParent) return null; const b = el.getBoundingClientRect(); return { l: b.left - r.left, r: b.right - r.left, y: b.top - r.top + b.height / 2 }; };
    const out: { d: string; inked: boolean }[] = [];
    const link = (from: Step, to: Step) => {
      const a = pos(from.role), b = pos(to.role); if (!a || !b || b.l < a.r) return;
      const mx = (a.r + b.l) / 2;
      out.push({ d: `M${a.r},${a.y} C${mx},${a.y} ${mx},${b.y} ${b.l},${b.y}`, inked: from.state === 'done' });
    };
    const next = advocate.length ? advocate : review;
    if (rcols === 1) for (const s of research) for (const t of next) link(s, t);
    else {
      // wrapped researchers: a bracket down the column's right edge, then one line from its middle to each next role
      const col = box.querySelector<HTMLElement>('.col.research .nodes');
      if (col && col.offsetParent) {
        const c = col.getBoundingClientRect();
        const x = c.right - r.left + 10, top = c.top - r.top + 8, bot = c.bottom - r.top - 8, mid = (top + bot) / 2;
        const inked = research.every((s) => s.state === 'done');
        out.push({ d: `M${x - 10},${top} H${x} V${bot} H${x - 10}`, inked });
        for (const t of next) {
          const b = pos(t.role); if (!b || b.l < x) continue;
          const mx = (x + b.l) / 2;
          out.push({ d: `M${x},${mid} C${mx},${mid} ${mx},${b.y} ${b.l},${b.y}`, inked });
        }
      }
    }
    for (const s of advocate) for (const t of review) link(s, t);
    lines = out;
  }
  onMount(() => { mounted = true; const ro = new ResizeObserver(measure); ro.observe(box); poke(); return () => { ro.disconnect(); clearTimeout(timer); clearTimeout(idleTimer); }; });
  $effect(() => { void steps; tick().then(measure); });

  function go(i: number, focusIt = false) {
    if (!order.length) return;
    const n = (i + order.length) % order.length;
    const dir = n > at ? 1 : -1;
    selected = order[n].role; onselect?.(selected, dir); poke();
    if (focusIt) tick().then(() => box.querySelector<HTMLElement>(`[data-node="${selected}"]`)?.focus());
  }
  export function step(d: number) { go(at + d); }
  function onkey(e: KeyboardEvent) {
    if (e.key === 'ArrowRight' || e.key === 'ArrowDown') go(at + 1, true); else if (e.key === 'ArrowLeft' || e.key === 'ArrowUp') go(at - 1, true);
    else if (e.key === 'Home') go(0, true); else if (e.key === 'End') go(order.length - 1, true); else return;
    e.preventDefault();
  }
</script>

{#snippet node(s: Step)}
  {@const st = stateOf(s)}
  <button type="button" role="tab" class="node" data-node={s.role} data-state={st} aria-selected={s.role === selected} tabindex={s.role === selected ? 0 : -1}
    data-inked={finished(s.state) && st !== 'inking' && st !== 'ink-wait' ? 'true' : undefined} onclick={() => go(order.indexOf(s))}>
    <span class="seg" aria-hidden="true"><i></i></span>
    <span class="name">{s.label}</span>
    <span class="word t-secondary">{s.word}</span>
    <span class="line t-caption" data-mono>{s.line}</span>
  </button>
{/snippet}

<div class="flow" bind:this={box} role="tablist" aria-label="Roles" tabindex="-1" data-idle={idle && !motion.reduced ? 'true' : undefined} onkeydown={onkey} onpointermove={poke} data-component="BundleStage" style:--rcols={rcols} data-wide={rcols > 1 ? 'true' : undefined} data-dense={rrows > 4 ? 'true' : undefined}>
  <svg class="links" width={w} height={h} viewBox="0 0 {w || 1} {h || 1}" aria-hidden="true">
    {#each lines as l, i (i)}<path d={l.d} class:inked={l.inked} />{/each}
  </svg>
  <div class="col research" data-rcols={rcols} data-dense={rrows > 4 ? 'true' : undefined}><p class="t-label cap">1 · Research</p><div class="nodes">{#each research as s (s.role)}{@render node(s)}{/each}</div></div>
  {#if advocate.length}<div class="col"><p class="t-label cap">2 · Challenge</p>{#each advocate as s (s.role)}{@render node(s)}{/each}</div>{/if}
  {#if review.length}<div class="col"><p class="t-label cap">3 · Review</p>{#each review as s (s.role)}{@render node(s)}{/each}</div>{/if}
</div>

<style>
  .flow { position: absolute; inset: 0; display: grid; grid-template-columns: repeat(3, minmax(0, 200px)); justify-content: center; align-content: safe center; column-gap: 72px; padding: var(--size-4) var(--size-6) 64px 72px; outline: none; overflow-y: auto; }
  .links { position: absolute; inset: 0; pointer-events: none; overflow: visible; }
  .links path { fill: none; stroke: var(--border); stroke-width: 1.25; stroke-dasharray: 3 4; }
  .links path.inked { stroke: var(--fg); stroke-dasharray: none; }
  .col { position: relative; display: grid; gap: var(--size-2); align-content: center; }
  @media (width >= 1024px) {
    .flow[data-dense] { padding-top: var(--size-2); padding-bottom: 56px; }
    .flow[data-wide] { grid-template-columns: minmax(0, calc(var(--rcols) * 176px + (var(--rcols) - 1) * var(--size-3))) repeat(2, minmax(0, 160px)); column-gap: 40px; }
  }
  .nodes { display: grid; grid-template-columns: repeat(var(--rcols, 1), minmax(0, 1fr)); gap: var(--size-2) var(--size-2); }
  [data-dense] .nodes { row-gap: 6px; }
  [data-dense] .node { padding-block: 4px; }
  [data-dense] .seg { margin-bottom: 3px; }
  .cap { margin: 0 0 var(--size-1); color: var(--fg-muted); }
  .node { position: relative; display: grid; gap: 0; padding: var(--size-2) var(--size-3); text-align: left; background: var(--bg-app); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); cursor: pointer; transition: translate var(--motion-base) var(--ease-out); }
  .node:hover { translate: 0 -2px; border-color: var(--border); }
  .node[aria-selected="true"] { border-color: var(--fg); background: var(--layer-selected); }
  .node[aria-selected="true"]::after { content: ""; position: absolute; inset: -5px; border-radius: 10px; border: 1px solid var(--fg); opacity: 0.18; pointer-events: none; }
  @media (prefers-reduced-motion: no-preference) { [data-idle] .node[aria-selected="true"]::after { animation: detail-halo var(--detail-halo-ms, 2400ms) ease-in-out infinite alternate; } }
  @keyframes -global-detail-halo { from { opacity: 0.08; scale: 1; } to { opacity: 0.32; scale: 1.025; } }
  .seg { position: relative; display: block; height: 3px; margin-bottom: 6px; background: var(--border-subtle); overflow: hidden; border-radius: 2px; }
  .seg i { position: absolute; inset: 0; background: var(--fg); scale: 0 1; transform-origin: left; }
  .name { font-weight: 500; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .word { color: var(--fg-muted); }
  .line { color: var(--fg-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  [data-state="queued"] .name, [data-state="skipped"] .name { color: var(--fg-muted); font-weight: 400; }
  [data-state="skipped"] { border-style: dashed; }
  [data-state="done"] .seg i, [data-state="failed"] .seg i { scale: 1 1; }
  [data-state="done"] .word, [data-state="running"] .word { color: var(--fg); }
  [data-state="failed"] .word { color: var(--fg-danger); }
  [data-state="failed"] .seg i { background: var(--solid-danger); }
  [data-state="running"] .seg i { scale: 0.35 1; opacity: 0.5; }
  [data-state="ink-wait"] { opacity: 0.55; }
  [data-state="inking"] { animation: ink-in var(--motion-enter) var(--ease-enter) both; }
  [data-state="inking"] .seg i { scale: 1 1; }
  @media (prefers-reduced-motion: no-preference) {
    [data-state="running"] .seg i { animation: detail-run var(--detail-run-ms, 1400ms) ease-in-out infinite alternate; }
    [data-state="inking"] .seg i { animation: detail-ink-seg var(--motion-enter) var(--ease-enter) both; }
  }
  @keyframes -global-detail-run { from { scale: 0.15 1; } to { scale: 0.6 1; } }
  @keyframes -global-detail-ink-seg { from { scale: 0 1; } to { scale: 1 1; } }
  @media (width < 1024px) {
    .flow { grid-template-columns: repeat(2, minmax(0, 1fr)); align-content: start; column-gap: var(--size-3); row-gap: var(--size-3); padding: 60px var(--size-3) calc(min(40dvh, 340px) + 60px); overflow-y: auto; }
    .col.research { grid-column: 1 / -1; }
    .col.research .nodes { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .links { display: none; }
    .node { padding: var(--size-2); }
    .line { display: none; }
  }
</style>
