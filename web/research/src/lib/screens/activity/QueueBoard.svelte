<!--
  QueueBoard: the job queue grouped by state (paused in Controls, waiting for a stage's daily budget, waiting for an AI
  service's own cap or switch with the core's whole sentence and the raw reason behind a disclosure, waiting for an AI service, trying again, in line), with every burst of
  identical jobs collapsed to one counted row ("65 quick screens") that opens in place to list them (component-
  composition burst rule; component-disclosure row expansion with the chevron). A single job prints as its own row.
  Rows follow Home's grid: the name in ink 500 over a muted reason, the count in mono right-aligned, the age on the
  right. The queue is system-fed, so rows never animate (list motion law); a changed count gets the highlighter.
  No actions here: this is the summary. The Queue page (/queue) lists every job in claim order with Move to front and
  Cancel; the board links to it.
  Laid out by its own width (a container query), so it reads the same in the side column and on a phone.
  Props: groups, waitingWhy (the services clause for the waiting state), now (ms).
-->
<script lang="ts">
  import type { QueueGroup } from '#lib/api';
  import Glyph from '#lib/components/Glyph.svelte';
  import RelativeTime from '#lib/components/RelativeTime.svelte';
  import { flashOnChange } from '#lib/motion/flash';
  import { hhmm, kindWord, capFirst } from './copy';
  import { INTERRUPTED } from '#lib/copy/runs';
  import RawDisclosure from './RawDisclosure.svelte';
  let { groups, waitingWhy = '' }: { groups: QueueGroup[]; waitingWhy?: string; now?: number } = $props();

  const STATES = [
    { id: 'held', label: 'Paused in Controls' },
    { id: 'budget', label: 'Waiting for budget' },
    { id: 'service', label: 'Waiting for an AI service\'s cap or switch' },
    { id: 'waiting', label: 'Waiting for an AI service' },
    { id: 'retrying', label: 'Trying again after an error' },
    { id: 'interrupted', label: INTERRUPTED },
    { id: 'queued', label: 'In line' },
  ] as const;
  const sections = $derived(STATES.map((s) => ({ ...s, groups: groups.filter((g) => g.state === s.id), count: groups.filter((g) => g.state === s.id).reduce((n, g) => n + g.count, 0) })).filter((s) => s.count > 0));
  let open = $state<Record<string, boolean>>({});
  let more = $state<Record<string, boolean>>({});
  const gkey = (g: QueueGroup) => `${g.state}:${g.kind}`;
  const maxTries = (g: QueueGroup) => g.jobs.reduce((m, j) => Math.max(m, j.attempts), 0);
  const why = (g: QueueGroup) => {
    const parts: string[] = [];
    const tries = maxTries(g);
    if (g.state === 'interrupted') parts.push('back in its old place in line');
    if (g.state === 'held' || g.state === 'budget' || g.state === 'service') parts.push(g.sentence.replace(/^.*?: /, ''));
    if (tries > 0) parts.push(`tried up to ${tries} ${tries === 1 ? 'time' : 'times'}`);
    // a service hold is not retried on a timer: it starts when a cap or a switch changes or the day turns
    if (g.next_try && g.state !== 'service') parts.push(`next try ${hhmm(g.next_try)} UTC`);
    return parts.join(' · ') || 'not started yet';
  };

</script>

<div class="board" data-component="QueueBoard">
  {#each sections as sec (sec.id)}
    <section class="state" data-group={sec.id} aria-label={`${sec.label}, ${sec.count}`}>
      <h3 class="t-label head"><span>{sec.label}</span> <span class="n" use:flashOnChange={sec.count}>{sec.count}</span></h3>
      {#if sec.id === 'waiting' && waitingWhy}<p class="t-secondary sub">{waitingWhy}</p>{/if}
      {#if sec.id === 'service' && sec.groups[0]?.detail}<p class="t-secondary sub" data-service-detail>{sec.groups[0].detail.replace(/^Waiting for an AI service: /, '')}</p>{/if}
      <ul class="rows" data-rows>
        {#each sec.groups as g (gkey(g))}
          {#if g.count > 1}
            <li class="row burst" data-row data-open={open[gkey(g)] ? 'true' : undefined}>
              <button type="button" class="toggle" aria-expanded={!!open[gkey(g)]} aria-controls={`q-${gkey(g)}`} onclick={() => (open = { ...open, [gkey(g)]: !open[gkey(g)] })}>
                <span class="chev" aria-hidden="true"><Glyph name="chevron-right" /></span>
                <span class="who"><span class="name">{g.label}</span><span class="why t-secondary">{why(g)}</span></span>
                <span class="fig t-data" use:flashOnChange={g.count}>{g.count}</span>
                <span class="meta t-secondary">oldest <RelativeTime at={g.oldest} compact /></span>
              </button>
              {#if open[gkey(g)]}
                <div class="panel" id={`q-${gkey(g)}`} data-disclosure-panel>
                  <ol class="jobs">
                    {#each (more[gkey(g)] ? g.jobs : g.jobs.slice(0, 12)) as j (j.id)}
                      <li><span class="js">{j.subject || capFirst(kindWord(j.kind))}</span><span class="t-data muted">{j.attempts ? `${j.attempts} tries` : 'new'}</span><span class="t-data muted"><RelativeTime at={j.created_at} compact /></span></li>
                    {/each}
                  </ol>
                  {#if g.jobs.length > 12 && !more[gkey(g)]}
                    <button type="button" class="link t-secondary" onclick={() => (more = { ...more, [gkey(g)]: true })}>Show {g.jobs.length - 12} more</button>
                  {/if}
                  {#if g.count > g.jobs.length}<p class="t-secondary muted rest">{g.count - g.jobs.length} more are queued behind these.</p>{/if}
                  {#if g.state === 'service' && g.jobs[0]?.raw}<div class="raw"><RawDisclosure label="Show the raw reason" text={g.jobs[0].raw} /></div>{/if}
                </div>
              {/if}
            </li>
          {:else}
            {@const j = g.jobs[0]}
            <li class="row" data-row>
              <span class="chev" aria-hidden="true"></span>
              <span class="who"><span class="name">{j?.subject || capFirst(kindWord(g.kind))}</span><span class="why t-secondary">{capFirst(kindWord(g.kind))} · {why(g)}</span></span>
              <span class="fig t-data">1</span>
              <span class="meta t-secondary"><RelativeTime at={g.oldest} compact /></span>
            </li>
          {/if}
        {/each}
      </ul>
    </section>
  {/each}
</div>

<style>
  .board { display: grid; gap: var(--size-6); margin-top: var(--size-3); container-type: inline-size; }
  .head { display: flex; gap: var(--size-2); align-items: baseline; margin: 0; color: var(--fg-muted); }
  .head .n { font-family: var(--font-mono); color: var(--fg); }
  .sub { margin: var(--size-1) 0 0; color: var(--fg-muted); }
  .rows { margin: var(--size-2) 0 0; padding: 0; list-style: none; border-top: 1px solid var(--border-subtle); }
  .row { border-bottom: 1px solid var(--border-subtle); }
  .toggle, .row:not(.burst) { position: relative; display: grid; grid-template-columns: 24px minmax(0, 1fr) 56px 112px; align-items: center; column-gap: var(--size-3); width: 100%; min-height: var(--row-decision); padding: var(--size-1) 0; background: none; border: 0; color: inherit; font: inherit; text-align: left; cursor: pointer; }
  .toggle::after { content: ""; position: absolute; inset: 0; background: var(--fg); opacity: 0; pointer-events: none; }
  @media (hover: hover) { .toggle:hover::after { opacity: var(--layer-hover); } }
  .chev { display: inline-grid; place-items: center; color: var(--fg-muted); }
  @media (prefers-reduced-motion: no-preference) { .chev :global(svg) { transition: rotate var(--motion-base) var(--ease-in-place); } }
  .row[data-open] .chev :global(svg) { rotate: 90deg; }
  .who { display: grid; min-width: 0; }
  .name { font-weight: 500; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .why { color: var(--fg-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .fig { text-align: right; color: var(--fg); }
  .meta { text-align: right; color: var(--fg-muted); white-space: nowrap; }
  .panel { padding: var(--size-1) 0 var(--size-3) 36px; }
  @media (prefers-reduced-motion: no-preference) { .panel { animation: dim-in var(--motion-base) var(--ease-enter) both; } }
  .jobs { margin: 0; padding: 0; list-style: none; columns: 2; column-gap: var(--size-8); }
  .jobs li { display: grid; grid-template-columns: minmax(0, 1fr) auto 88px; gap: var(--size-3); padding: 6px 0; border-bottom: 1px solid var(--border-subtle); break-inside: avoid; }
  .js { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .jobs li > :last-child { text-align: right; }
  .muted { color: var(--fg-muted); }
  .link { margin-top: var(--size-2); background: none; border: 0; padding: 0; color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; cursor: pointer; }
  .rest { margin: var(--size-2) 0 0; }
  .raw { margin-top: var(--size-2); }
  /* Narrow by its own width, not the window's: on the desk the queue sits in the 4 column side of the split. */
  @container (width < 560px) {
    .toggle, .row:not(.burst) { grid-template-columns: 24px minmax(0, 1fr) 40px; }
    .meta { display: none; }
    .jobs { columns: 1; }
    .panel { padding-left: 0; }
  }
</style>
