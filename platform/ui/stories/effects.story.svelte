<script lang="ts" module>
  export const meta = { title: 'Effects', group: 'Foundations', note: 'signal lost, links, rows, cards, tabs' };
</script>
<script lang="ts">
  import { BlockHead, Button } from '../src';
  let lost = $state(false);
  const toggle = () => {
    lost = !lost;
    document.documentElement.dataset.stream = lost ? 'lost' : 'back';
    if (!lost) setTimeout(() => (document.documentElement.dataset.stream = 'live'), 220);
  };
  $effect(() => () => { delete document.documentElement.dataset.stream; });
  let tab = $state(0);
  let glitch = $state(false);
  const toggleGlitch = () => { glitch = !glitch; if (glitch) document.documentElement.dataset.fx = 'glitch'; else delete document.documentElement.dataset.fx; };
  $effect(() => () => { delete document.documentElement.dataset.fx; });
</script>

<BlockHead label="Signal lost" meta="dims by default; the glitch look (split, scanlines) is opt-in with data-fx" />
<p class="t-body row"><span class="signal num">0.214 SOL at exit</span> <span class="muted">{lost ? 'Reconnecting, showing the last figures' : 'Live'}</span> <Button size="sm" onclick={toggle}>{lost ? 'Reconnect' : 'Drop the stream'}</Button> <Button size="sm" selected={glitch} onclick={toggleGlitch}>Glitch look</Button></p>
<BlockHead label="Link stroke" />
<p class="t-body prose">Read <a class="u" href="#story=effects">the last review</a> or <a class="u" href="#story=effects">the fills</a>.</p>
<BlockHead label="Row bar" />
<ul class="rows">{#each ['Bought WOOF', 'Trimmed PIXEL', 'Held MOTH'] as r (r)}<li class="fx-row">{r}</li>{/each}</ul>
<BlockHead label="Card lift" />
<div class="card fx-card" tabindex="0" role="button"><p class="t-label">Book</p><p class="num">0.214 SOL</p></div>
<BlockHead label="Tabs" />
<div class="tabs" role="tablist">{#each ['Open', 'Closed today', 'Last 14 days'] as t, i (t)}<button type="button" role="tab" class="fx-tab" aria-selected={tab === i} onclick={() => (tab = i)}>{t}</button>{/each}</div>
<BlockHead label="Highlighter band" />
<p class="t-body">A <mark>highlighted</mark> phrase.</p>

<style>
  .row { display: flex; flex-wrap: wrap; gap: var(--size-3); align-items: center; margin: var(--size-3) 0 var(--size-8); }
  .rows { list-style: none; padding: 0 0 0 var(--size-3); margin: var(--size-3) 0 var(--size-8); }
  .rows li { padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  .card { width: 240px; padding: var(--size-4); border-radius: var(--radius-md); margin: var(--size-3) 0 var(--size-8); }
  .tabs { display: flex; gap: var(--size-4); margin: var(--size-3) 0 var(--size-8); border-bottom: 1px solid var(--border-subtle); }
  .tabs button { height: 40px; border: 0; background: none; font: inherit; color: inherit; }
</style>
