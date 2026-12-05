<!--
  CasePanel: the Home stage's case, laid out as a magazine spread (docs/design/wireframes/home-stage-3d.md, section 6;
  the Feather Atlas feel, Newsprint type). Top bar: the kicker with the find's place in the queue ("01 of 07") and a
  rail of round tools: previous and next find (K and J), and focus (F). The spread: the name as a display headline,
  the evidence score as a big figure inside its arc, the chance meter beside it; behind the words, filling the right
  of the box, the find's medallion turns in 3D with its evidence in orbit (Specimen, kept mounted across finds so it
  plays its own switch). Then the thesis as a pull quote; the case for and the case against as a tug switch (an ink
  thumb slides to the side chosen and the text swings in from that side; A toggles); the evidence as beads on a rope,
  the ones that support the case on the left and the ones against on the right, with the three strongest claims
  numbered and wiped in as they come into view; and the action bar: Watch, Reject and Not now as large pills with
  their keys, then the address or site and the full report. Switching finds turns the panel like a page, hinged in
  3D, in the direction travelled; the children arrive one at a time. A node, its bead and its claim light together.
  The chance meter's cells lift under the pointer and a readout gives the exact probability. With no WebGL, a failed
  renderer, or reduced motion, the score arc takes the medallion's place on the right and nothing is fetched.
  Props: row (the selected Decision), dir (+1 forward, -1 back), data (the case query's data), status, pending,
  onverb(verb, index), focused, onfocus, index and total (the find's place in the queue), onstep(d) (the stepper).
  Hooks: [data-case-row] (kind:id) on the turning page, so a press lands on the case in view and never the outgoing
  one; [data-case-verb] on each verb (the queue's stage rows carry none); [data-side] on the tug.
-->
<script lang="ts">
  import type { Decision, CaseEvidence } from '#lib/api';
  import Button from './Button.svelte';
  import ScoreArc from './ScoreArc.svelte';
  import ValueScale, { type ValueAxis } from './ValueScale.svelte';
  import ChanceMeter from './ChanceMeter.svelte';
  import Skeleton from './Skeleton.svelte';
  import Specimen, { type SpecimenNode } from './Specimen.svelte';
  import { motion } from '#lib/motion.svelte';
  import { symbolOf } from '#lib/specimen/face';
  import { turnIn, turnOut, staggerIn } from '#lib/motion/stage';
  import { reveal } from '#lib/motion/reveal';
  import { intentOf, keyOf as keyOfIntent } from '#lib/copy/verbs';
  import { toast } from 'svelte-sonner';
  import { onMount } from 'svelte';
  import { shortcuts } from '#lib/nav/shortcuts.svelte';
  import { tipOf, keysOf } from '#lib/copy/verbs';

  type CaseData = { item: { summary?: string; confidence?: number | null; score_total?: number | null }; detail: { report: { summary?: string; counter_thesis?: string; confidence?: number }; evidence: CaseEvidence[] }; subject?: { identifier?: string | null; chain?: string | null; url?: string | null } | null } | null;
  let { row, dir = 1, data, status, pending = null, onverb, focused = false, onfocus, index = 0, total = 1, onstep }: {
    row: Decision; dir?: number; data: CaseData | undefined; status: 'pending' | 'error' | 'success'; pending?: string | null;
    onverb: (verb: string, index: number) => void; focused?: boolean; onfocus: () => void; index?: number; total?: number;
    onstep?: (d: number) => void;
  } = $props();
  const pad = (n: number) => String(n).padStart(2, '0');

  let side = $state<'for' | 'against'>('for');
  $effect(() => { void row.entity_id; side = 'for'; });

  const summary = $derived(data?.detail.report.summary ?? data?.item.summary ?? '');
  const thesis = $derived((summary.match(/^.*?[.!?](\s|$)/)?.[0] ?? summary).trim());
  /** The case for continues after the thesis line; a one-sentence summary has nothing more to add. */
  const forText = $derived(summary.slice(thesis.length).trim());
  const against = $derived(data?.detail.report.counter_thesis ?? '');
  const confidence = $derived(data?.detail.report.confidence ?? data?.item.confidence ?? null);
  const evidence = $derived(data?.detail.evidence ?? []);
  /** The rope: beads that support the case on the left, neutral in the middle, against on the right. */
  const stanceRank = (e: CaseEvidence) => (e.supports === true ? 0 : e.supports === false ? 2 : 1);
  const rope = $derived([...evidence.slice(0, 40)].sort((a, b) => stanceRank(a) - stanceRank(b)));
  const forN = $derived(evidence.filter((e) => e.supports === true).length);
  const againstN = $derived(evidence.filter((e) => e.supports === false).length);
  const primary = $derived(evidence.filter((e) => e.reliability === 'primary').length);
  const strongest = $derived([...evidence].sort((a, b) => Number(b.reliability === 'primary') - Number(a.reliability === 'primary')).slice(0, 3));
  const domain = (u?: string) => { try { return u ? new URL(u).hostname.replace(/^www\./, '') : ''; } catch { return ''; } };
  /** A token's contract address gets a copy pill; a protocol gets a link to its site. */
  const address = $derived.by(() => { const id = data?.subject?.identifier ?? ''; return /^0x[0-9a-fA-F]{40}$/.test(id) || /^[1-9A-HJ-NP-Za-km-z]{32,44}$/.test(id) ? id : null; });
  const site = $derived(data?.subject?.url ?? null);
  let copied = $state(false);
  async function copy() {
    if (!address) return;
    try { await navigator.clipboard.writeText(address); copied = true; toast('Address copied.'); setTimeout(() => (copied = false), 1600); }
    catch { toast('Could not copy; select the address by hand.'); }
  }
  const short = (a: string) => `${a.slice(0, 6)}...${a.slice(-4)}`;
  /** Evidence as orbit nodes: size by how reliable the source is, stance by whether it supports the case. */
  const weightOf: Record<string, number> = { primary: 1, official: 0.8, secondary: 0.55, social: 0.3 };
  const nodes = $derived<SpecimenNode[]>(evidence.slice(0, 24).map((e) => ({
    id: e.id, claim: e.claim, weight: weightOf[e.reliability ?? ''] ?? 0.45,
    stance: e.supports === false ? 'against' : e.supports === true ? 'for' : 'neutral',
    source: [e.reliability, domain(e.source_url)].filter(Boolean).join(' · ') || undefined,
  })));
  const name = $derived(row.title ?? row.label ?? row.entity_id);
  const subject = $derived({ id: row.entity_id, name, symbol: symbolOf(row.label ?? name), score: typeof row.score === 'number' ? row.score : null });
  /** The specimen is the header unless WebGL is missing, the renderer failed, or motion is reduced. */
  let failed = $state(false);
  const stage3d = $derived(!failed && !motion.reduced);
  /** The evidence id lit across the node, the dot and the claim, and which of them lit it. */
  let hot = $state<number | null>(null);
  let hotFrom = $state<'node' | 'dot' | 'claim' | null>(null);
  const light = (id: number | null, from: 'node' | 'dot' | 'claim') => { hot = id; hotFrom = id === null ? null : from; };
  $effect(() => { void row.entity_id; hot = null; hotFrom = null; });
  const hotEv = $derived(hot === null ? null : evidence.find((e) => e.id === hot) ?? null);
  let dotTipX = $state(0);
  /** The chance meter cell under the pointer (0 to 9), for the exact-probability readout. */
  let cell = $state<number | null>(null);
  const exact = $derived(confidence === null ? null : Math.round(confidence * 100));
  const overCell = (e: PointerEvent) => {
    const i = (e.target as HTMLElement).closest('i');
    const cells = i?.parentElement ? [...i.parentElement.children] : [];
    cell = i ? cells.indexOf(i) : null;
  };
  // A flips between the case for and the case against, through the one keyboard registry.
  onMount(() => shortcuts.register({ key: 'a', scope: 'global', run: () => { if (against) side = side === 'for' ? 'against' : 'for'; } }));
  const caption = $derived(!data ? '' : evidence.length ? `The case rests on ${evidence.length} source${evidence.length === 1 ? '' : 's'}; ${primary} ${primary === 1 ? 'is' : 'are'} primary.` : 'No evidence is stored for this report yet.');
</script>


<article class="case" class:focused class:stage3d aria-live="polite" aria-label={`The case for ${row.label ?? row.title}`} data-component="CasePanel">
  <div class="bar">
    <p class="t-label kicker">The case <span class="no t-data">{pad(index + 1)} of {pad(total)}</span></p>
    <span class="tools">
      {#if onstep && total > 1}
        <Button variant="tool" glyph="chevron-up" aria-label="Previous find" title="Previous find (K)" unavailable={index <= 0 ? 'This is the first find.' : undefined} onclick={() => onstep(-1)}>Previous find</Button>
        <Button variant="tool" glyph="chevron-down" aria-label="Next find" title="Next find (J)" unavailable={index >= total - 1 ? 'This is the last find.' : undefined} onclick={() => onstep(1)}>Next find</Button>
      {/if}
      <Button variant="tool" glyph={focused ? 'minimize' : 'maximize'} selected={focused} aria-label="Focus the case" title={focused ? 'Leave focus (Esc)' : 'Focus the case (F)'} onclick={onfocus}>Focus the case</Button>
    </span>
  </div>

  <div class="spread" class:stage3d class:focused>
    {#if stage3d}
      <div class="stage-layer">
        <Specimen {subject} {nodes} {dir} {hot} {focused} frame={focused ? [0.72, 0.5, 0.66] : [0.76, 0.5, 0.62]} onhover={(id) => light(id, 'node')} onfail={() => (failed = true)} />
      </div>
    {/if}
    <div class="turn">
      {#key row.entity_id}
        <header class="page head" in:turnIn={{ dir }} out:turnOut={{ dir }}>
          <h2 class="name" in:staggerIn={{ i: 0 }}>{name}</h2>
          <div class="figs" in:staggerIn={{ i: 1 }}>
            <span class="arc"><ScoreArc score={subject.score} size={stage3d ? 120 : 176} big /></span>
            <div class="odds">
              <p class="t-label odds-k">The report's estimate</p>
              {@render chance()}
              <ValueScale value={(row as Decision & { value?: ValueAxis | null }).value} compact />
            </div>
          </div>
        </header>
      {/key}
    </div>
  </div>

  <div class="turn">
  {#key row.entity_id}
    <div class="page" in:turnIn={{ dir }} out:turnOut={{ dir }} data-case-row={`${row.kind}:${row.entity_id}`}>
      {#if status === 'pending'}<Skeleton lines={2} />{:else if thesis}<p class="thesis" in:staggerIn={{ i: 2 }}>{thesis}</p>{/if}

      <section class="sides" in:staggerIn={{ i: 3 }}>
        <div class="sides-row">
          <div class="tug" role="tablist" aria-label="Which case" data-side={side}>
            <span class="thumb" aria-hidden="true"></span>
            <button type="button" role="tab" aria-selected={side === 'for'} onclick={() => (side = 'for')}>The case for{#if forN}<small class="t-data">{forN}</small>{/if}</button>
            <button type="button" role="tab" aria-selected={side === 'against'} onclick={() => (side = 'against')} disabled={!against}>The case against{#if againstN}<small class="t-data">{againstN}</small>{/if}</button>
          </div>
          <span class="hint t-secondary" aria-hidden="true"><kbd>A</kbd> switches</span>
        </div>
        {#if status === 'pending'}<Skeleton lines={3} />
        {:else}
          <div class="body-wrap">
            {#key side}
              <p class="body" class:against={side === 'against'} data-from={side}>{side === 'for' ? forText || (summary ? 'The thesis above is the whole summary; the evidence below carries the rest.' : 'The report has no summary yet.') : against}</p>
            {/key}
          </div>
        {/if}
      </section>

      {#if evidence.length}
        <section class="ev" in:staggerIn={{ i: 4 }} aria-label="Evidence">
          <div class="ev-head">
            <p class="t-label">Evidence</p>
            <p class="t-secondary ev-count">{[`${forN} for`, `${againstN} against`, evidence.length - forN - againstN ? `${evidence.length - forN - againstN} neutral` : ''].filter(Boolean).join(' · ')}</p>
          </div>
          <!-- svelte-ignore a11y_no_static_element_interactions -->
          <div class="dots" aria-hidden="true" onpointerleave={() => light(null, 'dot')}>
            {#each rope as e, k (e.id)}<!-- svelte-ignore a11y_no_static_element_interactions --><i class:primary={e.reliability === 'primary'} class:against={e.supports === false} class:hot={hot === e.id} data-ev={e.id} style:--k={k}
              onpointerenter={(ev) => { dotTipX = (ev.currentTarget as HTMLElement).offsetLeft; light(e.id, 'dot'); }}></i>{/each}
            {#if !stage3d && hotFrom === 'dot' && hotEv}<span class="dot-tip t-secondary" style:--x={`${dotTipX}px`}>{hotEv.claim}</span>{/if}
          </div>
          <ol class="claims" {@attach reveal(0)}>
            {#each strongest as e, k (e.id)}
              <li data-ev={e.id} class:hot={hot === e.id} class:against={e.supports === false} style:--k={k} onpointerenter={() => light(e.id, 'claim')} onpointerleave={() => light(null, 'claim')}>
                <span class="num t-data" aria-hidden="true">{pad(k + 1)}</span>
                <span class="claim">{e.claim}</span>
                <span class="src t-data">{e.reliability ?? 'source'}{#if domain(e.source_url)} · {domain(e.source_url)}{/if}</span>
              </li>
            {/each}
          </ol>
        </section>
      {/if}

      <footer class="act" in:staggerIn={{ i: 5 }}>
        <p class="t-label ask">Your call</p>
        <span class="verbs" role="group" aria-label={`Decide on ${row.label ?? row.title}`}>
          {#each row.verbs as v, i (v)}
            {@const it = intentOf(v)}
            <Button size="lg" variant={it === 'reject' ? 'destructive' : i === 0 ? 'primary' : 'neutral'} orb={i === 0 && it !== 'reject'} pending={pending === v} pendingLabel={`${v}...`} data-case-verb={v} data-tip={tipOf(v, name)} data-tip-kbd={keysOf(v) || undefined} onclick={() => onverb(v, i)}>
              {#if it}<kbd class="key" aria-hidden="true">{keyOfIntent[it]}</kbd>{/if}{v}
            </Button>
          {/each}
        </span>
        <span class="links">
          {#if address}
            <Button size="sm" glyph="copy" onclick={copy} aria-label={`Copy the contract address ${address}`}><span class="t-data addr">{short(address)}</span></Button>
            <span class="sr-only" aria-live="polite">{copied ? 'Copied' : ''}</span>
          {:else if site}
            <Button size="sm" glyph="arrow-up-right" href={site} target="_blank" rel="noreferrer">Visit the site<span class="sr-only"> (opens in a new tab)</span></Button>
          {/if}
          <a class="open link" href={`/research/assets/${row.entity_id}`}>Open the full report</a>
        </span>
      </footer>
      {#if caption}<p class="caption" in:staggerIn={{ i: 6 }}>{caption}</p>{/if}
    </div>
  {/key}
  </div>
</article>

{#snippet chance()}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="chance" onpointermove={overCell} onpointerleave={() => (cell = null)} data-cell={cell ?? undefined}>
    <ChanceMeter p={confidence} />
    {#if cell !== null}
      <span class="chance-tip t-secondary" style:--cell={cell} aria-hidden="true">
        <b>{exact === null ? 'No estimate in the report yet' : `Exactly ${exact} in 100`}</b>
        <span>Cell {cell + 1} covers {cell * 10 + 1} to {cell * 10 + 10} in 100</span>
      </span>
    {/if}
    {#if exact !== null}<span class="sr-only">The report's own estimate is exactly {exact} in 100.</span>{/if}
  </div>
{/snippet}

<style>
  .case { position: relative; display: grid; gap: var(--size-5); align-content: start; min-width: 0; padding: 0 0 var(--size-5); border-top: 2px solid var(--fg); }
  .turn { position: relative; display: grid; min-width: 0; }
  .page { grid-area: 1 / 1; display: grid; gap: var(--size-5); align-content: start; min-width: 0; }

  /* The top bar: kicker and place in the queue on the left, the tool rail on the right. */
  .bar { display: flex; align-items: center; justify-content: space-between; gap: var(--size-3); min-height: 48px; padding-top: var(--size-2); }
  .kicker { display: flex; align-items: baseline; gap: var(--size-2); margin: 0; color: var(--fg-muted); }
  .no { color: var(--fg); font-size: var(--text-micro); }
  .tools { display: inline-flex; gap: var(--size-2); }

  /* The spread: the words on the left; the medallion fills the box behind them, framed on the right. */
  .spread { position: relative; display: grid; min-width: 0; }
  .spread.stage3d { min-height: 240px; align-content: center; }
  .spread.stage3d.focused { min-height: 380px; }
  .stage-layer { position: absolute; inset: calc(-1 * var(--size-4)) 0; }
  .spread.stage3d .turn, .spread.stage3d .head { pointer-events: none; }
  .spread.stage3d .head { max-width: min(52%, 420px); }
  .spread.stage3d .chance { pointer-events: auto; }
  .head { position: relative; display: grid; gap: var(--size-4); align-content: center; }
  /* Without the medallion the score arc takes its place on the right of the spread, at the full figure size. */
  .spread:not(.stage3d) .head { grid-template-columns: minmax(0, 1fr) auto; column-gap: var(--size-8); }
  .spread:not(.stage3d) .figs { display: contents; }
  .spread:not(.stage3d) .name { grid-column: 1; grid-row: 1; align-self: end; }
  .spread:not(.stage3d) .odds { grid-column: 1; grid-row: 2; align-self: start; }
  .spread:not(.stage3d) .arc { grid-column: 2; grid-row: 1 / span 2; }
  .name { margin: 0; font-size: var(--text-display); line-height: var(--text-display-lh); letter-spacing: var(--tracking-display); font-weight: 500; overflow-wrap: anywhere; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
  .figs { display: flex; align-items: center; gap: var(--size-5); min-width: 0; }
  .odds { display: grid; gap: var(--size-2); min-width: 0; }
  .odds-k { margin: 0; color: var(--fg-muted); }
  .chance { position: relative; }
  .chance :global(.cells) { gap: 4px; }
  .chance :global(.cells i) { width: 14px; height: 14px; }
  .chance :global(.words) { white-space: normal; }
  @media (hover: hover) and (prefers-reduced-motion: no-preference) {
    .chance :global(.cells i) { transition: scale var(--motion-fast) var(--ease-in-place); }
    .chance :global(.cells i:hover) { scale: 1.35; }
  }
  .chance-tip { position: absolute; top: 22px; left: calc(var(--cell) * 18px - 8px); z-index: 3; display: grid; width: max-content; padding: var(--size-1) var(--size-2); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); background: var(--bg-popover); color: var(--fg-muted); box-shadow: var(--shadow-ambient); pointer-events: none; }
  .chance-tip b { font-weight: 500; color: var(--fg); }

  /* The thesis as a pull quote: a hanging open quote in the display size, the line in the h1 size. */
  .thesis { position: relative; margin: 0; padding-left: var(--size-8); max-width: 34em; font-size: var(--text-h1); line-height: var(--text-h1-lh); letter-spacing: var(--tracking-h1); text-wrap: pretty; }
  .thesis::before { content: "\201C"; position: absolute; left: 0; top: 0; font-size: var(--text-display); line-height: var(--text-display-lh); color: var(--fg-muted); }

  /* The tug switch: an ink thumb sits under the chosen side and slides across; the text swings in from that side. */
  .sides { display: grid; gap: var(--size-3); }
  .sides-row { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--size-2) var(--size-4); }
  .tug { position: relative; isolation: isolate; display: inline-grid; grid-template-columns: 1fr 1fr; padding: 3px; border: 1px solid var(--fg); border-radius: var(--radius-pill); }
  .thumb { position: absolute; z-index: -1; top: 3px; bottom: 3px; left: 3px; width: calc(50% - 3px); border-radius: var(--radius-pill); background: var(--fg); }
  .tug[data-side="against"] .thumb { translate: 100% 0; background: var(--fg-danger); }
  .tug button { display: inline-flex; align-items: center; justify-content: center; gap: var(--size-2); height: 32px; padding: 0 var(--size-4); border: 0; border-radius: var(--radius-pill); background: none; color: var(--fg); font: inherit; font-size: var(--text-secondary); white-space: nowrap; cursor: pointer; }
  .tug button[aria-selected="true"] { color: var(--bg-app); font-weight: 500; }
  .tug button:disabled { color: var(--fg-muted); text-decoration: line-through; text-decoration-thickness: 1px; cursor: default; }
  .tug button:focus-visible { outline: 2px solid var(--fg); outline-offset: 2px; }
  .tug small { font-size: var(--text-micro); line-height: var(--text-micro-lh); opacity: 0.72; }
  .hint { display: inline-flex; align-items: center; gap: var(--size-1); color: var(--fg-muted); }
  .hint kbd { font-family: var(--font-mono); font-size: var(--text-micro); line-height: var(--text-micro-lh); border: 1px solid var(--border); border-radius: var(--radius-md); padding: 0 5px; color: var(--fg); }
  .body-wrap { display: grid; min-width: 0; overflow: hidden; }
  .body { grid-area: 1 / 1; margin: 0; color: var(--fg); max-width: 72ch; display: -webkit-box; -webkit-line-clamp: 4; line-clamp: 4; -webkit-box-orient: vertical; overflow: hidden; text-wrap: pretty; }
  .case.focused .body { -webkit-line-clamp: unset; line-clamp: unset; }
  .body.against { color: var(--fg-danger); }

  /* The evidence rope: beads strung on a hairline, for on the left and against on the right. */
  .ev { display: grid; gap: var(--size-3); }
  .ev-head { display: flex; align-items: baseline; justify-content: space-between; gap: var(--size-3); padding-top: var(--size-3); border-top: 1px solid var(--border-subtle); }
  .ev-head p { margin: 0; }
  .ev-count { color: var(--fg-muted); }
  .dots { position: relative; display: flex; flex-wrap: wrap; align-items: center; gap: 6px; padding: var(--size-1) 0; }
  .dots::before { content: ""; position: absolute; left: 0; right: 0; top: 50%; height: 1px; background: var(--border-subtle); }
  .dots i { position: relative; width: 12px; height: 12px; border-radius: var(--radius-pill); border: 1.5px solid var(--fg); background: var(--bg-app); cursor: pointer; }
  .dots i.hot { scale: 1.6; box-shadow: 0 0 0 2px var(--bg-app); }
  .dot-tip { position: absolute; bottom: calc(100% + 8px); left: clamp(0px, calc(var(--x) - 12px), calc(100% - 280px)); z-index: 3; max-width: 280px; width: max-content; padding: var(--size-1) var(--size-2); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); background: var(--bg-popover); color: var(--fg); box-shadow: var(--shadow-ambient); pointer-events: none; }
  .dots i.primary { background: var(--fg); }
  .dots i.against { border-color: var(--fg-danger); }
  .dots i.primary.against { background: var(--fg-danger); }
  .claims { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--size-1); }
  .claims li { display: grid; grid-template-columns: 24px minmax(0, 1fr); column-gap: var(--size-2); margin: 0 calc(-1 * var(--size-2)); padding: 6px var(--size-2); border-radius: var(--radius-md); cursor: default; }
  .claims li.hot { background: var(--bg-element); box-shadow: inset 2px 0 0 var(--fg); }
  .claims li.hot.against { box-shadow: inset 2px 0 0 var(--fg-danger); }
  .num { grid-row: 1 / span 2; padding-top: 2px; color: var(--fg-muted); font-size: var(--text-micro); line-height: var(--text-micro-lh); }
  .claims li.against .num { color: var(--fg-danger); }
  .claim { font-size: var(--text-body); line-height: var(--text-body-lh); }
  .src { color: var(--fg-muted); font-size: var(--text-micro); }

  /* The action bar: an ink rule, the question, the large pills with their keys, then the way out to the report. */
  /* It rides the bottom of the window while the case is in view, so the decision is always one press away. */
  .act { position: sticky; bottom: 0; z-index: 2; display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-3) var(--size-4); padding: var(--size-4) 0 var(--size-3); border-top: 2px solid var(--fg); background: var(--bg-app); }
  .ask { margin: 0; color: var(--fg-muted); }
  .verbs { display: inline-flex; flex-wrap: wrap; gap: var(--size-2); }
  .key { display: inline-grid; place-items: center; width: 18px; height: 18px; margin-right: 6px; border: 1px solid currentColor; border-radius: var(--radius-pill); font-family: var(--font-mono); font-size: var(--text-micro); line-height: 1; }
  .links { display: inline-flex; align-items: center; gap: var(--size-4); margin-left: auto; }
  .addr { font-size: var(--text-label); line-height: var(--text-label-lh); }
  .caption { margin: 0; color: var(--fg-muted); font-size: var(--text-secondary); }

  @media (prefers-reduced-motion: no-preference) {
    .thumb { transition: translate var(--motion-fill) var(--ease-studio); }
    .body[data-from="for"] { animation: case-swing-for 280ms var(--ease-studio) both; }
    .body[data-from="against"] { animation: case-swing-against 280ms var(--ease-studio) both; }
    .dots i { transition: scale var(--motion-fast) var(--ease-in-place); animation: bead-in 260ms calc(160ms + var(--k) * 30ms) var(--ease-studio) backwards; }
    .claims:global([data-reveal="wait"]) li { opacity: 0; }
    .claims:global([data-reveal="in"]) li { animation: claim-wipe 520ms calc(var(--k) * 90ms) var(--ease-studio) backwards; }
  }
  @keyframes -global-case-swing-for { from { opacity: 0; transform: perspective(900px) translateX(-18px) rotateY(8deg); } }
  @keyframes -global-case-swing-against { from { opacity: 0; transform: perspective(900px) translateX(18px) rotateY(-8deg); } }
  @keyframes -global-bead-in { from { opacity: 0; scale: 0.2; } }
  @keyframes -global-claim-wipe { from { opacity: 0; clip-path: inset(0 100% 0 0); translate: -8px 0; } }

  @media (width < 1024px) { .case { border-top: 0; } .tools { display: none; } }
  /* Phone (the coin chips sit above): the name takes the whole line at the hand display size, never broken mid-word. */
  @media (width < 640px) {
    .name { font-size: var(--text-display-hand); line-height: var(--text-display-hand-lh); overflow-wrap: break-word; }
    .spread:not(.stage3d) .head { grid-template-columns: minmax(0, 1fr) auto; column-gap: var(--size-4); }
    .spread.stage3d .head { max-width: 100%; }
  }
  @media (prefers-reduced-motion: reduce) { .dots i.hot { scale: 1.3; } }
</style>
