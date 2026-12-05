<!--
  ThesisCompare: what you bought on beside what the research says now (the asset page redesign). Two columns, the
  position thesis (locked at entry) and the research thesis (current), each with its rating, its conviction, its
  state and its headline; under them the differences one per line: the rating, the state, and the conditions added,
  dropped or kept. The same thesis on both sides says so in one line. The verdict sentence above the page is the
  core's; this block only lists what differs, so it states facts and never a judgement.
  Props: locked ({ version, at, stance, headline, state, conditions: { id, claim }[] } | null), research (the same
  shape | null), name.
  Hooks: [data-component="ThesisCompare"], [data-side={locked|research}], [data-diff={key}], [data-same].
-->
<script lang="ts" module>
  export type Side = {
    version: number; at: string; stance: string; conviction: number | null; headline: string;
    state: 'intact' | 'at_risk' | 'broken' | 'unchecked'; conditions: { id: string; claim: string }[];
  };
</script>

<script lang="ts">
  import { cap, dayText } from './words';
  import ThesisStamp from './ThesisStamp.svelte';
  let { locked, research }: { locked: Side | null; research: Side | null } = $props();

  const diffs = $derived.by(() => {
    if (!locked || !research) return [];
    const out: { key: string; label: string; from: string; to: string }[] = [];
    if (locked.stance.toLowerCase() !== research.stance.toLowerCase()) out.push({ key: 'rating', label: 'Rating', from: cap(locked.stance), to: cap(research.stance) });
    // a lock that kept no conviction has nothing to compare it with
    if (locked.conviction !== null && research.conviction !== null && locked.conviction !== research.conviction) out.push({ key: 'conviction', label: 'Conviction', from: locked.conviction === null ? 'not known' : `${locked.conviction}/5`, to: research.conviction === null ? 'not known' : `${research.conviction}/5` });
    if (locked.state !== research.state) out.push({ key: 'state', label: 'State', from: stateWord(locked.state), to: stateWord(research.state) });
    const a = new Set(locked.conditions.map((c) => c.id)), b = new Set(research.conditions.map((c) => c.id));
    const added = research.conditions.filter((c) => !a.has(c.id)), dropped = locked.conditions.filter((c) => !b.has(c.id));
    if (added.length) out.push({ key: 'added', label: added.length === 1 ? 'Condition added' : `${added.length} conditions added`, from: '', to: added.map((c) => c.claim).join('; ') });
    if (dropped.length) out.push({ key: 'dropped', label: dropped.length === 1 ? 'Condition dropped' : `${dropped.length} conditions dropped`, from: dropped.map((c) => c.claim).join('; '), to: '' });
    return out;
  });
  const same = $derived(!!locked && !!research && locked.version === research.version && diffs.length === 0);
  function stateWord(s: Side['state']) { return s === 'at_risk' ? 'At risk' : s === 'unchecked' ? 'Not checked yet' : cap(s); }
</script>

{#if locked && research}
  <section class="tc" data-component="ThesisCompare" aria-label="Position thesis and research thesis compared">
    {#if same}
      <p class="t-secondary same" data-same>The research thesis is the one you locked (version {locked.version}, {dayText(locked.at)}); nothing has moved since.</p>
    {:else}
      <div class="sides">
        {#each [{ k: 'locked', t: 'Position thesis', s: locked, sub: `locked ${dayText(locked.at)} · version ${locked.version}` }, { k: 'research', t: 'Research thesis now', s: research, sub: `${dayText(research.at)} · version ${research.version}` }] as c (c.k)}
          <div class="side" data-side={c.k}>
            <p class="t-label k">{c.t}</p>
            <p class="t-caption sub">{c.sub}</p>
            <p class="rate"><span class="t-data">{cap(c.s.stance) || 'No rating'}</span>{#if c.s.conviction !== null}<span class="t-caption">conviction {c.s.conviction}/5</span>{/if}<ThesisStamp status={c.s.state} size="sm" /></p>
            <p class="t-secondary hl">{c.s.headline}</p>
          </div>
        {/each}
      </div>
      {#if diffs.length}
        <ul class="diffs" aria-label="What differs">
          {#each diffs as d, i (d.key)}
            <li data-diff={d.key} style:--i={i}>
              <span class="t-label dk">{d.label}</span>
              <span class="t-secondary dv">
                {#if d.from}<span class="from">{d.from}</span>{/if}
                {#if d.from && d.to}<span class="arrow" aria-label="to">→</span>{/if}
                {#if d.to}<mark class="to">{d.to}</mark>{/if}
              </span>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="t-secondary same">Same rating, state and conditions; only the wording moved.</p>
      {/if}
    {/if}
  </section>
{/if}

<style>
  .tc { display: grid; gap: var(--size-4); min-width: 0; padding: var(--size-4); border: 1px solid var(--border-subtle); border-radius: var(--radius-lg); background: var(--bg-subtle); }
  .sides { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-4); }
  @media (width >= 640px) { .sides { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); } .side + .side { padding-left: var(--size-4); border-left: 1px solid var(--border-subtle); } }
  .side { display: grid; gap: var(--size-1); align-content: start; min-width: 0; }
  .k, .sub, .hl, .same { margin: 0; }
  .sub { color: var(--fg-muted); }
  .rate { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); margin: var(--size-1) 0; }
  .hl { text-wrap: pretty; }
  .diffs { display: grid; gap: var(--size-2); margin: 0; padding: var(--size-3) 0 0; list-style: none; border-top: 1px solid var(--border-subtle); }
  .diffs li { display: grid; grid-template-columns: minmax(0, 10rem) minmax(0, 1fr); gap: var(--size-3); align-items: baseline; }
  @media (width < 640px) { .diffs li { grid-template-columns: minmax(0, 1fr); gap: 0; } }
  .dk { color: var(--fg-muted); }
  .dv { display: inline-flex; flex-wrap: wrap; gap: var(--size-1) var(--size-2); min-width: 0; }
  .from { color: var(--fg-muted); text-decoration: line-through; text-decoration-color: var(--fg-muted); }
  .arrow { color: var(--fg-muted); }
  .to { color: var(--fg); background-image: linear-gradient(var(--color-mark), var(--color-mark)); background-repeat: no-repeat; background-position: 0 85%; background-size: 100% 40%; padding: 0 2px; }
</style>
