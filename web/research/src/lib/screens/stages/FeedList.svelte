<!--
  FeedList: Find new's data sources, one line each: its name and what it reads in plain words (the operator, 12 Oct
  2026: "I don't know which section are being gotten, new, trending, hot, popular"), On or Off (its own switch,
  feed_<name>_enabled, which Settings > Finding coins changes), when it last checked and how often it checks, what it
  found today and this week, and its last error in plain words when it has one. The master switch is the stage's own
  (Find new, at the top of the page).
  Props: feeds (FeedRow[] from GET /api/stages/find).
  Hooks: [data-feed=<name>], [data-reads], [data-every].
-->
<script lang="ts">
  import { BlockHead, RelativeTime } from '#lib/components';
  import type { FeedRow } from './api';
  let { feeds }: { feeds: FeedRow[] } = $props();
  const on = $derived(feeds.filter((f) => f.enabled).length);
  const every = (m?: number) => (!m ? '' : m % 1440 === 0 ? (m === 1440 ? 'daily' : `every ${m / 1440} days`) : m % 60 === 0 ? (m === 60 ? 'hourly' : `every ${m / 60} h`) : `every ${m} min`);
</script>

<section aria-labelledby="st-feeds-h" data-feeds>
  <BlockHead id="st-feeds-h" label="Data sources" meta={`${on} of ${feeds.length} on`} />
  <ul class="feeds">
    {#each feeds as f (f.feed)}
      <li class="feed fx-row" data-feed={f.feed} data-on={f.enabled ? '' : undefined}>
        <p class="nm"><span class="name">{f.label}</span>{#if f.reads}<span class="t-caption help" data-reads>{f.reads}</span>{:else if f.help}<span class="t-caption help">{f.help}</span>{/if}</p>
        <p class="sw t-micro" data-switch-word><span class="dot" aria-hidden="true"></span>{f.enabled ? 'On' : 'Off'}</p>
        <p class="t-secondary seen">{#if f.last_run}<RelativeTime at={f.last_run} prefix="checked" />{:else}never checked{/if}{#if f.every_minutes}<span class="t-caption every" data-every>{every(f.every_minutes)}</span>{/if}</p>
        <p class="found"><span class="t-data n">{f.today}</span><span class="t-caption w">today</span><span class="t-data n wk">{f.week}</span><span class="t-caption w">this week</span></p>
        {#if f.last_error}<p class="err t-secondary">Last check failed: {f.last_error}</p>{/if}
      </li>
    {/each}
  </ul>
  <p class="t-secondary foot">Each source has its own switch under <a class="u" href="/research/platform/settings#feeds">Settings, Finding coins</a>.</p>
</section>

<style>
  .feeds { margin: var(--size-2) 0 0; padding: 0; list-style: none; }
  .feed { display: grid; grid-template-columns: minmax(0, 1fr) 64px 180px 200px; gap: var(--size-1) var(--size-5); align-items: baseline; padding: var(--size-3) 0; border-bottom: 1px solid var(--border-subtle); }
  p { margin: 0; }
  .nm { display: grid; min-width: 0; }
  .name { font-weight: 500; }
  .help { color: var(--fg-muted); max-width: 72ch; text-wrap: pretty; }
  .every { display: block; color: var(--fg-muted); }
  .sw { display: inline-flex; align-items: center; gap: 6px; font-family: var(--font-mono); letter-spacing: var(--tracking-label); text-transform: uppercase; color: var(--fg-muted); }
  .dot { width: 8px; height: 8px; border-radius: var(--radius-pill); box-shadow: inset 0 0 0 1.5px var(--fg-muted); }
  [data-on] .sw { color: var(--fg); }
  [data-on] .dot { background: var(--fg-success); box-shadow: none; }
  .seen { color: var(--fg-muted); }
  .found { text-align: right; color: var(--fg-muted); }
  .n { color: var(--fg); font-weight: 500; }
  .wk { margin-left: var(--size-3); }
  .w { margin-left: 0.35em; }
  .err { grid-column: 1 / -1; color: var(--fg-danger); }
  .foot { margin: var(--size-3) 0 0; color: var(--fg-muted); }
  .u { color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; }
  @media (width < 1024px) {
    .feed { grid-template-columns: minmax(0, 1fr) auto; }
    .seen { grid-column: 1; }
    .found { grid-column: 2; grid-row: 2; }
  }
</style>
