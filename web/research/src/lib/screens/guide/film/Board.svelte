<!--
  Board: the film as a storyboard, for reduced motion (the system's or the console's own Motion setting). Seven still
  frames, one per chapter, each the film's own stage drawn at that chapter's key moment (the coin landing in the
  spotlight, the failed coin's red lamp, the devil's advocate's strike, the needle settled, the Watch button pressed,
  the nightly checks, the stop button down), above the chapter's captions, the same words the film shows. Each frame
  draws only the stations it frames. Nothing moves.
  Hooks: [data-storyboard], [data-frame={chapter id}].
-->
<script lang="ts">
  import { useLive, fill } from '../live.svelte';
  const live = useLive();
  const fig = $derived(live.current.fig);
  import Stage from './Stage.svelte';
  import { chapters, clock } from './script';
  import type { StationId } from '../kit/world';

  const stills: Record<string, { t: number; only: StationId[] }> = {
    listed: { t: 6.8, only: ['dock', 'check'] },
    checks: { t: 16.1, only: ['check', 'dock', 'hub'] },
    deep: { t: 31.0, only: ['hub'] },
    rating: { t: 43.4, only: ['rating', 'hub'] },
    you: { t: 52.8, only: ['office'] },
    kept: { t: 59.9, only: ['watch', 'office', 'deck'] },
    rails: { t: 76.5, only: ['deck', 'watch'] },
  };
</script>

<ol class="board" data-storyboard aria-label="The film as a storyboard">
  {#each chapters as c (c.id)}
    <li class="frame" data-frame={c.id}>
      <div class="art"><Stage still={stills[c.id].t} only={stills[c.id].only} /></div>
      <p class="kick t-label"><span class="t-data">{String(c.n).padStart(2, '0')} · {clock(c.start)}</span> {c.title}</p>
      {#each c.beats as b (b.at)}<p class="beat">{fill(b.text, fig)}</p>{/each}
    </li>
  {/each}
</ol>

<style>
  .board { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 320px), 1fr)); gap: var(--size-6); margin: 0; padding: 0; list-style: none; }
  .frame { display: grid; gap: var(--size-2); align-content: start; }
  .art { aspect-ratio: 16 / 9; border: 1px solid var(--fg); border-radius: var(--radius-md); background: var(--bg-app); box-shadow: 6px 6px 0 var(--card-shadow); overflow: hidden; }
  .kick { margin: var(--size-2) 0 0; color: var(--fg-muted); }
  .beat { margin: 0; text-wrap: pretty; }
</style>
