<!--
  Scene: the picture window of one Guide feature, framed like the scroll story's board (ink rule, rounded, the
  Newsprint hard shadow), 3:2. It draws the named scene and plays its motion while in view (play.ts); decorative, so
  hidden from assistive tech: the words beside it say the same.
  Props: name (SceneName), live (for the scenes drawn from the mandate's own figures).
  Hooks: [data-scene={name}][data-scene-state].
-->
<script lang="ts">
  import { play, type SceneMotion } from './play';
  import type { Live } from '../live.svelte';
  import type { SceneName } from '../features';
  import SignoffDesk, { MOTION as signoff } from './SignoffDesk.svelte';
  import ControlBoard, { MOTION as controls } from './ControlBoard.svelte';
  import BudgetJars, { budgetMotion, type Jar } from './BudgetJars.svelte';
  import Restart, { MOTION as restart } from './Restart.svelte';
  import Sources, { MOTION as sources } from './Sources.svelte';
  import Lists, { MOTION as lists } from './Lists.svelte';
  import AssetLayers, { MOTION as asset } from './AssetLayers.svelte';
  import StockDesk, { MOTION as stocks } from './StockDesk.svelte';
  import NightCheck, { MOTION as nightly } from './NightCheck.svelte';
  import ThemeBoard, { MOTION as themes } from './ThemeBoard.svelte';

  let { name, live }: { name: SceneName; live: Live } = $props();
  const motions: Partial<Record<SceneName, SceneMotion>> = { signoff, controls, restart, sources, lists, asset, stocks, nightly, themes };
  // The budget jars follow the mandate: one per AI step with a budget, filled to today's share of it; before the
  // mandate answers, three jars at even example levels.
  const jars = $derived.by((): Jar[] => {
    const ai = live.stages.filter((s) => s.ai && s.key !== 'all' && (s.budget_usd ?? 0) > 0);
    if (!ai.length) return [{ level: 0.35, full: false }, { level: 0.6, full: false }, { level: 0.25, full: false }];
    return ai.map((s) => ({ level: Math.min(1, (s.spent_usd ?? 0) / (s.budget_usd as number)), full: !!s.at_budget }));
  });
  const m = $derived(name === 'budgets' ? budgetMotion(jars) : (motions[name] ?? { length: 1, tracks: [], still: 0 }));
</script>

<div class="window" data-scene={name} aria-hidden="true" {@attach play(m)}>
  {#if name === 'signoff'}<SignoffDesk />{:else if name === 'controls'}<ControlBoard />{:else if name === 'budgets'}<BudgetJars {jars} />
  {:else if name === 'restart'}<Restart />{:else if name === 'sources'}<Sources />{:else if name === 'lists'}<Lists />
  {:else if name === 'asset'}<AssetLayers />{:else if name === 'stocks'}<StockDesk />{:else if name === 'nightly'}<NightCheck />
  {:else if name === 'themes'}<ThemeBoard />{/if}
</div>

<style>
  .window { position: relative; aspect-ratio: 3 / 2; width: 100%; overflow: hidden; border: 1px solid var(--fg); border-radius: var(--radius-md); background: var(--bg-app); box-shadow: 8px 8px 0 var(--card-shadow); }
  @media (width < 1024px) { .window { box-shadow: 6px 6px 0 var(--card-shadow); } }
</style>
