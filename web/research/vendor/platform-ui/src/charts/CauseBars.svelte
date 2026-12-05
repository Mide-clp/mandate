<!--
  CauseBars: what went wrong, by cause (Activity desk card "Failures"). The top four plain causes as bars against the
  largest, the count in mono at the end, the cause in words above. The bars run out from the left one after another
  the first time the card rises into view. With nothing failed, one quiet line says so.
  Props: groups ({ cause, count }[]), window (the span the counts cover, for the empty line).
Shared by platform/ui (decision D23): it marks itself for its first-sight growth; the bars may carry a value word (fmt), a tone and whiskers for a
  90 percent interval (lo, hi on the same scale as count), which Meme Desk's SourceBoard uses; noneWord is the empty line.
  Props also: fmt, tone (danger, ink, success), max (how many bars), noneWord, sort (default true).
-->
<script lang="ts">
  import { reveal } from '../motion/reveal';
  let { groups, window = 'last 24 h', fmt = (n: number) => String(n), tone = 'danger', max: limit = 4, noneWord, sort = true }: {
    groups: { cause: string; count: number; lo?: number; hi?: number; note?: string }[]; window?: string; fmt?: (n: number) => string;
    tone?: 'danger' | 'ink' | 'success'; max?: number; noneWord?: string; sort?: boolean;
  } = $props();
  const top = $derived((sort ? [...groups].sort((a, b) => b.count - a.count) : groups).slice(0, limit));
  const max = $derived(Math.max(1e-9, ...top.map((g) => Math.max(g.count, g.hi ?? 0))));
</script>

<div class="bars" data-component="CauseBars" data-tone={tone} {@attach reveal(0)}>
  {#each top as g, i (g.cause + i)}
    <div class="bar" style:--d={`${i * 80}ms`}>
      <span class="c t-caption">{g.cause}{#if g.note}<span class="note">{` · ${g.note}`}</span>{/if}</span>
      <span class="track"><i style:--w={Math.max(0, g.count) / max}></i>{#if g.lo !== undefined && g.hi !== undefined}<b class="ci" style:left={`${(Math.max(0, g.lo) / max) * 100}%`} style:width={`${((Math.max(0, g.hi) - Math.max(0, g.lo)) / max) * 100}%`} aria-hidden="true"></b>{/if}</span>
      <span class="n t-data">{fmt(g.count)}</span>
    </div>
  {:else}
    <p class="t-caption none">{noneWord ?? `Nothing failed in the ${window}.`}</p>
  {/each}
</div>

<style>
  .bars { display: grid; gap: var(--size-2); }
  .bar { display: grid; grid-template-columns: minmax(0, 1fr) auto; column-gap: var(--size-2); align-items: center; }
  .c { grid-column: 1 / -1; color: var(--fg-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .track { position: relative; height: 6px; }
  [data-tone="ink"] .track i { background: var(--fg); }
  [data-tone="success"] .track i { background: var(--fg-success); }
  .ci { position: absolute; top: -3px; height: 12px; border-left: 1px solid var(--fg); border-right: 1px solid var(--fg); background: linear-gradient(var(--fg), var(--fg)) center / 100% 1px no-repeat; transform-origin: left; }
  .note { color: var(--fg-muted); }
  .track i { display: block; height: 100%; width: calc(var(--w) * 100%); min-width: 3px; border-radius: var(--radius-pill); background: var(--fg-danger); transform-origin: left; transition: scale 200ms var(--ease-studio); }
  .n { font-size: var(--text-label); }
  .none { margin: 0; color: var(--fg-muted); }
  @media (hover: hover) { :global(.pop:hover) .bar:first-child .track i { scale: 1 1.6; } }
  @media (prefers-reduced-motion: no-preference) {
    :global([data-reveal="wait"]) .track i { scale: 0 1; }
    :global([data-reveal="in"]) .track i { animation: ac-bar-grow 520ms calc(240ms + var(--d)) var(--ease-studio) backwards; }
    :global([data-reveal="in"]) .ci { animation: ac-bar-grow 420ms calc(620ms + var(--d)) var(--ease-studio) backwards; }
  }
  @keyframes -global-ac-bar-grow { from { scale: 0 1; } }
</style>
