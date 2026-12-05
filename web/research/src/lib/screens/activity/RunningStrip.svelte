<!--
  RunningStrip: "Now running", one card per live AI session (narration skill presence line; effects skill "Hard
  offset shadow" for a card you can pick up). Each card: the kind as a micro-label beside a breathing Live chip, the
  session's name, the presence line (elapsed ticking each second, steps, spend so far in mono), and which AI and
  its last action. Never a spinner: a session lasts minutes, so the line carries time and money instead. The card
  opens the AI session page. Nothing running: the empty state names the next expected event.
  Props: sessions, now (ms, the shared clock), status (the query's), next (the next-expected sentence), signal.
-->
<script lang="ts">
  import type { ActivitySession } from '#lib/api';
  import { formatUsd } from '#lib/money';
  import Empty from '#lib/components/Empty.svelte';
  import Chip from '#lib/components/Chip.svelte';
  import Signal from './Signal.svelte';
  import { elapsed, kindWord, capFirst } from './copy';
  let { sessions, now, status, next, signal = 'live', fresh = false, ownHeading = true }: {
    sessions: ActivitySession[]; now: number; status: 'pending' | 'error' | 'success'; next: string; signal?: string; fresh?: boolean; ownHeading?: boolean;
  } = $props();
  const ago = (iso?: string | null) => (iso ? elapsed(now - Date.parse(iso)) : '');
  const tool = (t?: string) => (t ? t.replace(/_/g, ' ') : '');
</script>

{#if sessions.length}
  <ul class="cards" data-rows data-component="RunningStrip">
    {#each sessions as s (s.job_id)}
      <li data-row>
        <a class="card" href={s.run_id ? `/research/admin/runs/${s.run_id}` : '/research/admin/ops'} aria-label={`${s.label}, running for ${ago(s.started_at)}`}>
          <span class="top"><span class="t-label kind">{capFirst(kindWord(s.kind))}</span><Chip tone="live" dot>Live</Chip></span>
          <span class="name">{s.subject || capFirst(kindWord(s.kind))}</span>
          <Signal state={signal} {fresh}>
            <span class="presence">
              <span class="t-secondary">Running</span>
              <span class="t-data fig" data-mask>{ago(s.started_at)}</span>
              {#if s.steps}<span class="t-secondary">step <span class="t-data">{s.steps}</span></span>{/if}
              <span class="t-data fig">{s.unpriced && s.cost_usd === '0' ? 'no price yet' : `${formatUsd(s.cost_usd)} so far`}</span>
            </span>
          </Signal>
          <span class="t-secondary meta">
            {#if s.model}<span>{s.model}</span>{/if}
            {#if s.last_tool}<span>last action {tool(s.last_tool)}, <span class="t-data" data-mask>{ago(s.last_at)}</span> ago</span>
            {:else}<span>{s.actions ? `${s.actions} actions` : 'no actions yet'}</span>{/if}
          </span>
        </a>
      </li>
    {/each}
  </ul>
{:else}
  <Empty {status} count={0} type="first-use" screen="live.running" heading="Nothing is running." line={next} replacesHeading={ownHeading} />
{/if}

<style>
  .cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(240px, 1fr)); gap: var(--size-4); margin: var(--size-3) 0 0; padding: 0; list-style: none; }
  li { position: relative; display: grid; }
  /* The hard offset shadow: an ink plate behind the card; the card lifts 2 px and the plate drops 2 px, so the
     cutting reads 4 px off the page. Transform only (the motion gate bans box-shadow transitions). */
  li::before { content: ""; position: absolute; inset: 0; background: var(--fg); pointer-events: none; }
  .card { position: relative; z-index: 1; display: grid; gap: var(--size-2); padding: var(--size-3) var(--size-4); border: 1px solid var(--fg); background: var(--bg-app); color: inherit; text-decoration: none; }
  @media (hover: hover) and (prefers-reduced-motion: no-preference) {
    .card, li::before { transition: translate var(--motion-fast) var(--ease-exit); }
    li:hover .card, .card:focus-visible { translate: -2px -2px; transition-timing-function: var(--ease-enter); }
    li:hover::before, li:has(.card:focus-visible)::before { translate: 2px 2px; transition-timing-function: var(--ease-enter); }
    li:active .card, li:active::before { translate: 0 0; transition-duration: 60ms; }
  }
  .top { display: flex; align-items: center; justify-content: space-between; gap: var(--size-2); }
  .kind { color: var(--fg-muted); }
  .name { font-weight: 500; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .presence { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 var(--size-2); }
  .presence > * + *::before { content: "\00B7"; margin-right: var(--size-2); color: var(--fg-muted); font-family: var(--font-sans); }
  .fig { color: var(--fg); }
  .meta { display: grid; color: var(--fg-muted); }
  .meta span { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
</style>
