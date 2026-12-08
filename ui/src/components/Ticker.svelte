<!--
  Ticker: a 32 px band of figures above the lede of a screen.
  It is ambient. The only action is to open an item.
  A fixed head on the left names the band. Then the run follows.
  Each item has a name, a figure, a change and a quiet tail. A chip item starts a section.
  Looks:
    ink: the ratings of Research. An ink band that inverts at night.
    rule: the day of Activity. Paper between two ink rules.
  With `move`, a run that is wider than the band slides left continuously, at about 40 px a second.
  It uses two copies. Only the first copy is in the tab order and read aloud.
  It stops while the pointer or focus is on it.
  Without `move`, or with reduced motion, the band does not move. The user scrolls it horizontally.
  Nothing renders when there are no items.
  Props: items ({ key, name?, href?, value?, change?, tone?, tail?, chip? }[]), label (the accessible name of the band),
  head (the visible head text) or stamp ({ word, tone }: a chamfered Chip with a dot, for example the live "Today" of
  Activity), count (shown after the head text), look ('ink' | 'rule'), move (boolean), summary (an optional sentence
  for screen readers before the run).
-->
<script lang="ts" module>
  /** tone sets the colour of the change (up success, down danger). tail is a quiet figure at the end, such as the day. */
  export type TickItem = { key: string; name?: string; href?: string; value?: string; small?: string; change?: string; tone?: 'up' | 'down' | null; tail?: string; chip?: string };
</script>

<script lang="ts">
  import Chip from './Chip.svelte';
  let { items, label, head, stamp, count, look = 'ink', move = false, summary }: {
    items: TickItem[]; label: string; head?: string; stamp?: { word: string; tone: 'live' | 'warn' | 'danger' | 'ok' | 'neutral' }; count?: number; look?: 'ink' | 'rule'; move?: boolean; summary?: string;
  } = $props();

  /** Whether the run is wider than the band, and the time for one lap at about 40 px a second. */
  let moving = $state(false);
  let lap = $state(30);
  const measure = (track: HTMLElement) => {
    if (!move) return;
    const band = track.parentElement!;
    const fit = () => {
      const run = track.querySelector<HTMLElement>('.run');
      if (!run) return;
      const h = band.querySelector<HTMLElement>('.head');
      moving = run.offsetWidth > band.clientWidth - (h?.offsetWidth ?? 0);
      lap = Math.max(20, Math.round(run.offsetWidth / 40));
    };
    const ro = new ResizeObserver(fit);
    ro.observe(band);
    fit();
    return () => ro.disconnect();
  };
  // Links make a run with links reachable. A run of plain figures takes focus itself, so keys can scroll it.
  const focusable = $derived(!items.some((i) => i.href));
</script>

{#snippet run(copy: number)}
  <ul class="run" aria-hidden={copy === 1 ? 'true' : undefined}>
    {#each items as i (i.key)}
      {#if i.chip}<li class="sect">{i.chip}</li>
      {:else}
        <li class="item">
          {#if i.href}<a href={i.href} tabindex={copy === 1 ? -1 : undefined}><b>{i.name}</b></a>{:else}<b>{i.name}</b>{/if}
          {#if i.value}<span class="t-data v">{i.value}{#if i.small}<small>{i.small}</small>{/if}</span>{/if}
          {#if i.change}<span class="t-data c" class:up={i.tone === 'up'} class:down={i.tone === 'down'}>{i.change}</span>{/if}
          {#if i.tail}<span class="t-data tail">{i.tail}</span>{/if}
        </li>
      {/if}
    {/each}
  </ul>
{/snippet}

{#if items.length}
  <!-- A band of plain figures is a scrollable region. It must take focus so keys can scroll it (WCAG 2.1.1).
       That is the reason for the tabindex. It is not a control. A band with links leaves focus to the links. -->
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <section class="ticker" data-look={look} tabindex={focusable ? 0 : undefined} aria-label={label} data-component="Ticker">
    <div class="head" aria-hidden={stamp ? 'true' : undefined}>
      {#if stamp}<Chip tone={stamp.tone} dot>{stamp.word}</Chip>{:else}<p class="t-label">{head}{#if count !== undefined}<span class="t-data n">{count}</span>{/if}</p>{/if}
    </div>
    {#if summary}<p class="sr-only">{summary}</p>{/if}
    <div class="track" class:moving data-mask style:--lap={`${lap}s`} {@attach measure}>
      {#each moving ? [0, 1] : [0] as copy (copy)}{@render run(copy)}{/each}
    </div>
  </section>
{/if}

<style>
  .ticker { position: relative; display: flex; align-items: stretch; height: var(--size-8); overflow-x: auto; overflow-y: hidden; scrollbar-width: none; outline: none; }
  .ticker:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .ticker[data-look="ink"] { background: var(--fg); color: var(--bg-app); }
  .ticker[data-look="rule"] { border-block: 1px solid var(--fg); background: var(--bg-app); color: var(--fg); }
  .head { position: sticky; left: 0; z-index: 1; display: flex; align-items: center; flex: none; padding: 0 var(--size-8) 0 var(--size-3); white-space: nowrap; }
  .ticker[data-look="ink"] .head { background: linear-gradient(90deg, var(--fg) calc(100% - var(--size-6)), transparent); }
  .ticker[data-look="rule"] .head { padding-left: 0; background: linear-gradient(90deg, var(--bg-app) calc(100% - var(--size-6)), transparent); }
  .head p { display: flex; align-items: center; gap: var(--size-2); margin: 0; }
  .track { display: flex; width: max-content; margin-left: calc(var(--size-6) * -1); }
  .run { display: flex; align-items: center; gap: var(--size-8); margin: 0; padding: 0 var(--size-8) 0 0; list-style: none; white-space: nowrap; }
  .item { display: inline-flex; align-items: baseline; gap: var(--size-2); }
  b { font-weight: 500; }
  small { font-size: var(--text-micro); }
  a { color: inherit; text-decoration: none; cursor: pointer; }
  a:hover, a:focus-visible { text-decoration: underline 1px; text-underline-offset: 3px; }
  a:focus-visible { outline: 2px solid currentColor; outline-offset: 2px; }
  .ticker[data-look="rule"] .c, .ticker[data-look="rule"] .tail { color: var(--fg-muted); }
  .ticker[data-look="rule"] .c.up { color: var(--fg-success); }
  .ticker[data-look="rule"] .c.down { color: var(--fg-danger); }
  .sect { font-size: var(--text-micro); line-height: var(--text-micro-lh); letter-spacing: var(--label-tracking); text-transform: var(--label-case); font-weight: 500; }
  .ticker[data-look="rule"] .sect { color: var(--fg-muted); }
  /* Moving: two copies slide left by the width of one copy for each lap. Thus the seam does not show.
     It stops below the pointer and while focus is inside. While it moves, the user cannot scroll it. */
  @media (prefers-reduced-motion: no-preference) {
    .ticker:has(.track.moving) { overflow-x: hidden; }
    .track.moving { animation: ticker-run var(--lap) linear infinite; }
    .ticker:hover .track.moving, .ticker:focus-within .track.moving { animation-play-state: paused; }
  }
  @keyframes -global-ticker-run { to { translate: -50% 0; } }
</style>
