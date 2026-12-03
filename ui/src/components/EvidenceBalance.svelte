<!--
  EvidenceBalance: the evidence as a tug of war (the asset page redesign, motion idea 7). One bar from the centre:
  supporting claims fill left in ink, contradicting claims fill right in red, each side's width its share. Under it the
  top three on each side (by the order the report gives), and a disclosure with every claim. When the bar first
  scrolls into view both sides fill out from the centre (560 ms) and the top claims rise in 45 ms apart; under reduced
  motion it is drawn full.
  Props: rows (claimRows: { stance, text, source? ... }), all (snippet: the full list, shown in the disclosure).
  Hooks: [data-component="EvidenceBalance"], [data-side={for|against}], [data-top], [data-all].
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { motion } from '../motion/motion.svelte';
  import { onFirstSight } from '../motion/seen';

  type Claim = { stance: 'for' | 'against'; claim: string; source?: string | null };
  let { rows, all }: { rows: Claim[]; all?: Snippet } = $props();

  const pro = $derived(rows.filter((r) => r.stance === 'for'));
  const con = $derived(rows.filter((r) => r.stance === 'against'));
  const share = $derived(rows.length ? pro.length / rows.length : 0.5);
  let open = $state(false);

  function play(node: HTMLElement) {
    if (motion.reduced || typeof IntersectionObserver === 'undefined') return;
    return onFirstSight(node, (how) => {
      if (how === 'jump') return;
      const ease = 'cubic-bezier(0.22, 1, 0.36, 1)';
      node.querySelector('.l')?.animate([{ transform: 'scaleX(0)' }, { transform: 'scaleX(1)' }], { duration: 560, easing: ease, fill: 'backwards' });
      node.querySelector('.r')?.animate([{ transform: 'scaleX(0)' }, { transform: 'scaleX(1)' }], { duration: 560, easing: ease, fill: 'backwards' });
      node.querySelectorAll('[data-top] li').forEach((li, i) => li.animate([{ opacity: 0, transform: 'translateY(8px)' }, { opacity: 1, transform: 'none' }],
        { duration: 320, delay: 380 + i * 45, easing: ease, fill: 'backwards' }));
    });
  }
</script>

<div class="eb" data-component="EvidenceBalance" {@attach play}>
  <div class="scale" role="img" aria-label={`${pro.length} supporting and ${con.length} contradicting claims`}>
    <span class="t-data n">{pro.length} supporting</span>
    <div class="bar">
      <span class="half left"><span class="l" style:width={`${share * 100}%`}></span></span>
      <span class="mid" aria-hidden="true"></span>
      <span class="half right"><span class="r" style:width={`${(1 - share) * 100}%`}></span></span>
    </div>
    <span class="t-data n con">{con.length} contradicting</span>
  </div>
  <div class="tops" data-top>
    {#each [{ k: 'for', t: 'Strongest support', l: pro }, { k: 'against', t: 'Strongest against', l: con }] as s (s.k)}
      <div class="side" data-side={s.k}>
        <p class="t-label k">{s.t}</p>
        {#if s.l.length}
          <ol>{#each s.l.slice(0, 3) as c, i (i)}<li class="t-secondary">{c.claim}</li>{/each}</ol>
        {:else}<p class="t-secondary muted">None cited.</p>{/if}
      </div>
    {/each}
  </div>
  {#if all && rows.length > 6}
    <div class="all" data-all>
      <button type="button" class="link t-secondary" aria-expanded={open} onclick={() => (open = !open)}>{open ? 'Hide the claims' : `All ${rows.length} claims, with their sources`}</button>
      {#if open}<div class="list">{@render all()}</div>{/if}
    </div>
  {/if}
</div>

<style>
  .eb { display: grid; gap: var(--size-4); min-width: 0; }
  .scale { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; align-items: center; gap: var(--size-3); }
  @media (width < 640px) { .scale { grid-template-columns: 1fr 1fr; } .bar { grid-column: 1 / -1; grid-row: 2; } .con { text-align: right; } }
  .bar { display: grid; grid-template-columns: 1fr 2px 1fr; height: 10px; }
  .half { position: relative; display: flex; background: var(--bg-element); }
  .left { justify-content: flex-end; border-radius: var(--radius-sm) 0 0 var(--radius-sm); }
  .right { border-radius: 0 var(--radius-sm) var(--radius-sm) 0; }
  .l { height: 100%; background: var(--fg); border-radius: var(--radius-sm) 0 0 var(--radius-sm); transform-origin: right; }
  .r { height: 100%; background: var(--fg-danger); border-radius: 0 var(--radius-sm) var(--radius-sm) 0; transform-origin: left; }
  .mid { background: var(--fg); }
  .con { color: var(--fg-danger); }
  .tops { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-4); }
  @media (width >= 640px) { .tops { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); } }
  .side { display: grid; gap: var(--size-2); align-content: start; min-width: 0; }
  .k, .muted { margin: 0; }
  .k, .muted { color: var(--fg-muted); }
  ol { display: grid; gap: var(--size-2); margin: 0; padding-left: var(--size-5); }
  li { text-wrap: pretty; }
  .side[data-side="against"] li::marker { color: var(--fg-danger); }
  .all { display: grid; gap: var(--size-3); }
  .all button { justify-self: start; color: var(--fg); text-decoration: underline; text-underline-offset: 3px; cursor: pointer; min-height: var(--size-8); }
</style>
