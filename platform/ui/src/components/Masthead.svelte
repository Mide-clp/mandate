<!--
  Masthead: the top of every list screen (editorial signatures, operator decision 11 Oct 2026; shared by platform/ui,
  decision D23). The screen's name as the page h1 on the left, the dateline on the right (weekday and date, the edition
  time in UTC, the app state from ui.state and ui.stateWords), and a 2 px ink rule under both: the newspaper masthead,
  built only from live state. Editorial and opt-in: Screen no longer renders it by default (masthead="dateline").
  Its dateline reads the micro and label roles, so it is sans and sentence case unless a brand sets otherwise. Hand: the dateline drops the edition time and sits under the title.
  While the stream is lost (signal) it says so with the age.
  Props: title, meta (extra dateline items, e.g. "PAPER" or "150 subjects"), stateWord (overrides ui.stateWords).
-->
<script lang="ts">
  import { clock, ageText, dateWords, hhmm } from '../context/clock.svelte';
  import { ui } from '../context/ui.svelte';
  import { signal } from '../motion/signal.svelte';
  let { title, meta, stateWord }: { title: string; meta?: string | string[]; stateWord?: string } = $props();
  const now = $derived(new Date(clock.now));
  const date = $derived(dateWords(now));
  const edition = $derived(`Edition ${hhmm(now)} UTC`);
  const word = $derived(stateWord ?? ui.stateWords[ui.state] ?? ui.state);
  const alert = $derived(ui.alertStates.includes(ui.state));
  const metas = $derived(meta === undefined ? [] : Array.isArray(meta) ? meta : [meta]);
</script>

<header class="mast" data-component="Masthead" data-enter>
  <h1 class="title">{title}</h1>
  <p class="dateline">
    <span>{date}</span>
    <span class="ed">{edition}</span>
    {#if word}<span class:alert data-state={ui.state}>{word}</span>{/if}
    {#each metas as m (m)}<span>{m}</span>{/each}
    {#if signal.state === 'lost' && signal.since}<span class="alert" role="status">Signal lost {ageText(Math.max(0, clock.now - signal.since))}, showing the last numbers</span>{/if}
  </p>
</header>

<style>
  .mast { display: flex; align-items: baseline; justify-content: space-between; gap: var(--size-6); padding-bottom: 14px; border-bottom: 2px solid var(--fg); }
  .title { margin: 0; font-size: var(--text-body); line-height: var(--text-body-lh); font-weight: 500; }
  .dateline { margin: 0; display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 0 10px; font-family: var(--font-micro); font-size: var(--text-label); line-height: var(--text-label-lh); letter-spacing: var(--label-tracking); text-transform: var(--label-case); color: var(--fg-muted); font-variant-numeric: var(--figure-numeric); }
  .dateline span + span::before { content: "\00B7"; margin-right: 10px; }
  .alert { color: var(--fg-danger); }
  @media (width < 1024px) {
    .mast { flex-direction: column; align-items: flex-start; gap: var(--size-1); }
    .dateline { justify-content: flex-start; }
    .ed { display: none; }
    .ed + span::before { content: none; }
  }
</style>
