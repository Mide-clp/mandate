<!--
  RunningStrip: "Now running", one card for each live AI session.
  Each card has a hard offset shadow and shows:
    the kind as a micro-label, next to a pulsing Live chip;
    the name of the session;
    the presence line: elapsed time (it ticks each second), steps and spend so far in mono;
    the AI and its last action.
  It does not use a spinner. A session lasts minutes, so the line shows time and money.
  The card opens the AI session page. When nothing runs, the empty state names the next expected event.
  Cards are plain session cards (RunningCard below), with the cost already in words.
  Props: sessions, now (ms, the shared clock), status (of the query), next (the next-expected sentence), signal,
  and the empty heading, the live word and the screen key.
-->
<script lang="ts">
  import Empty from '../components/Empty.svelte';
  import Chip from '../components/Chip.svelte';
  import Signal from './SignalChart.svelte';
  type RunningCard = { key: string; kind: string; name: string; href?: string; startedAt: string; steps?: number; cost?: string; model?: string; lastAction?: string; lastAt?: string; actions?: number };
  let { sessions, now, status = 'success', next, signal = 'live', fresh = false, ownHeading = true, emptyHeading = 'Nothing is running.', liveWord = 'Live', runningWord = 'Running', screen = 'running' }: {
    sessions: RunningCard[]; now: number; status?: 'pending' | 'error' | 'success'; next: string; signal?: string; fresh?: boolean; ownHeading?: boolean;
    emptyHeading?: string; liveWord?: string; runningWord?: string; screen?: string;
  } = $props();
  const pad = (n: number) => String(n).padStart(2, '0');
  const elapsed = (ms: number) => { const s = Math.max(0, Math.floor(ms / 1000)); if (s < 60) return `${s} s`; const m = Math.floor(s / 60); return m < 60 ? `${m} min ${pad(s % 60)} s` : `${Math.floor(m / 60)} h ${pad(m % 60)} min`; };
  const ago = (iso?: string | null) => (iso ? elapsed(now - Date.parse(iso)) : '');
</script>

{#if sessions.length}
  <ul class="cards" data-rows data-component="RunningStrip">
    {#each sessions as s (s.key)}
      <li data-row>
        <svelte:element this={s.href ? 'a' : 'div'} class="card" href={s.href} aria-label={`${s.name}, running for ${ago(s.startedAt)}`}>
          <span class="top"><span class="t-label kind">{s.kind}</span><Chip tone="live" dot>{liveWord}</Chip></span>
          <span class="name">{s.name}</span>
          <Signal state={signal} {fresh}>
            <span class="presence">
              <span class="t-secondary">{runningWord}</span>
              <span class="t-data fig" data-mask>{ago(s.startedAt)}</span>
              {#if s.steps}<span class="t-secondary">step <span class="t-data">{s.steps}</span></span>{/if}
              {#if s.cost}<span class="t-data fig">{s.cost}</span>{/if}
            </span>
          </Signal>
          <span class="t-secondary meta">
            {#if s.model}<span>{s.model}</span>{/if}
            {#if s.lastAction}<span>last action {s.lastAction}{#if s.lastAt}, <span class="t-data" data-mask>{ago(s.lastAt)}</span> ago{/if}</span>
            {:else}<span>{s.actions ? `${s.actions} actions` : 'no actions yet'}</span>{/if}
          </span>
        </svelte:element>
      </li>
    {/each}
  </ul>
{:else}
  <Empty {status} count={0} type="first-use" {screen} heading={emptyHeading} line={next} replacesHeading={ownHeading} />
{/if}

<style>
  .cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(240px, 1fr)); gap: var(--size-4); margin: var(--size-3) 0 0; padding: 0; list-style: none; }
  li { position: relative; display: grid; }
  /* The hard offset shadow: an ink plate behind the card. The card lifts 2 px and the plate drops 2 px.
     Thus the card looks 4 px off the page. Transform only, because the motion gate does not allow box-shadow transitions. */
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
