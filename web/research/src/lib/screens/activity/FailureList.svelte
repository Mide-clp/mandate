<!--
  FailureList: the last day's failures grouped by plain cause (plain-language rule 6: cause and fix, code last). Each
  row: the cause in ink 500 over who failed and when, the count in mono on the right, the fix, and the raw error
  behind a disclosure with a wrapped pre (the old Ops page printed it raw and overflowed by 1,279 px). Compact (the
  Activity side column): the top rows, no fix or raw, and a link to System status.
  Props: groups, now (ms), compact, limit.
-->
<script lang="ts">
  import type { FailureGroup } from '#lib/api';
  import RawDisclosure from './RawDisclosure.svelte';
  import { kindWord, clockOrDate } from './copy';
  let { groups, now, compact = false, limit }: { groups: FailureGroup[]; now: number; compact?: boolean; limit?: number } = $props();
  const shown = $derived(limit ? groups.slice(0, limit) : groups);
  const who = (g: FailureGroup) => {
    const noun = g.source === 'session' ? `AI ${g.count === 1 ? 'session' : 'sessions'}` : kindWord(g.kind, g.count);
    const parts = [`${g.count} ${noun}`, g.first === g.last ? clockOrDate(g.last, now) : `${clockOrDate(g.first, now)} to ${clockOrDate(g.last, now)}`];
    if (!compact && g.subjects.length) parts.push(g.subjects.slice(0, 3).join(', ') + (g.subjects.length > 3 ? ' and more' : ''));
    return parts.join(' · ');
  };
</script>

<ul class="fails" class:compact data-rows data-component="FailureList">
  {#each shown as g, i (`${g.source}${g.kind}${g.cause}${i}`)}
    <li class="row" data-row>
      <div class="line">
        <span class="who"><span class="name">{g.cause}</span><span class="t-secondary why">{who(g)}</span></span>
        <span class="t-data fig">{g.count}</span>
      </div>
      {#if !compact}
        {#if g.fix}<p class="t-secondary fix">{g.fix}</p>{/if}
        <RawDisclosure label="Show the raw error" text={g.raw} code={g.code} />
      {/if}
    </li>
  {/each}
</ul>

<style>
  .fails { margin: var(--size-2) 0 0; padding: 0; list-style: none; }
  .row { display: grid; gap: var(--size-1); padding: var(--size-3) 0; border-bottom: 1px solid var(--border-subtle); min-width: 0; }
  .compact .row { padding: var(--size-2) 0; }
  .line { display: grid; grid-template-columns: minmax(0, 1fr) 48px; gap: var(--size-3); align-items: center; }
  .who { display: grid; min-width: 0; }
  .name { font-weight: 500; overflow-wrap: anywhere; }
  .why { color: var(--fg-muted); overflow-wrap: anywhere; }
  .fig { text-align: right; color: var(--fg); }
  .fix { margin: 0; color: var(--fg-muted); }
</style>
