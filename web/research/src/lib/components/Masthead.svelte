<!--
  Masthead: the top of every list screen (editorial signatures, operator decision 11 Oct 2026). The screen's name as
  the page h1 on the left, the dateline on the right in mono caps (weekday and date, the edition time in UTC, the
  mandate state), and a 2 px ink rule under both: the newspaper masthead, built only from live state. Hand: the
  dateline drops the edition time and sits under the title.
  On a platform page (decision D37) the state reads in the platform's words: every app, not the research desk.
  Props: title, meta (optional extra dateline item, e.g. "150 subjects"), platform (the platform's state words).
-->
<script lang="ts">
  import { freshness } from '#lib/shell/freshness.svelte';
  import { mandate } from '#lib/shell/mandate.svelte';
  import { signal } from '#lib/motion/signal.svelte';
  import { ageText } from '#lib/shell/freshness.svelte';
  let { title, meta, platform = false }: { title: string; meta?: string; platform?: boolean } = $props();
  const DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
  const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  const pad = (n: number) => String(n).padStart(2, '0');
  const now = $derived(new Date(freshness.now));
  const date = $derived(`${DAYS[now.getUTCDay()]} ${now.getUTCDate()} ${MONTHS[now.getUTCMonth()]} ${now.getUTCFullYear()}`);
  const edition = $derived(`Edition ${pad(now.getUTCHours())}:${pad(now.getUTCMinutes())} UTC`);
  const RESEARCH: Record<string, string> = { running: 'Mandate running', stopping: 'Stopping', paused: 'Mandate paused', budget: 'Budget reached', unknown: 'State unknown' };
  const PLATFORM: Record<string, string> = { running: 'Every app running', stopping: 'Stopping every app', paused: 'Every app stopped', budget: 'Daily cap reached', unknown: 'Platform not answering' };
  const STATE = $derived(platform ? PLATFORM : RESEARCH);
</script>

<header class="mast" data-component="Masthead" data-enter>
  <h1 class="title">{title}</h1>
  <p class="dateline">
    <span>{date}</span>
    <span class="ed">{edition}</span>
    <span class:alert={mandate.paused}>{STATE[mandate.state] ?? mandate.state}</span>
    {#if meta}<span>{meta}</span>{/if}
    {#if signal.state === 'lost' && signal.since}<span class="alert" role="status">Signal lost {ageText(Math.max(0, freshness.now - signal.since))}, showing the last figures</span>{/if}
  </p>
</header>

<style>
  .mast { display: flex; align-items: baseline; justify-content: space-between; gap: var(--size-6); padding-bottom: 14px; border-bottom: 2px solid var(--fg); }
  .title { margin: 0; font-size: var(--text-body); line-height: var(--text-body-lh); font-weight: 500; }
  .dateline { margin: 0; display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 0 10px; font-family: var(--font-mono); font-size: var(--text-micro); line-height: var(--text-micro-lh); letter-spacing: var(--tracking-label); text-transform: uppercase; color: var(--fg-muted); }
  .dateline span + span::before { content: "\00B7"; margin-right: 10px; }
  .alert { color: var(--fg-danger); }
  @media (width < 1024px) {
    .mast { flex-direction: column; align-items: flex-start; gap: var(--size-1); }
    .dateline { justify-content: flex-start; }
    .ed { display: none; }
    .ed + span::before { content: none; }
  }
</style>
