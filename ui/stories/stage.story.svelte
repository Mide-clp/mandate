<script lang="ts" module>
  export const meta = { title: 'Stage, StageFrame, StageTabs, TurnPill', group: 'Stage', note: 'direction-aware tabs, rail, focus mode, swapping panel' };
</script>
<script lang="ts">
  import { Stage, StageFrame, StageTabs, TurnPill, stageIcons, turnIn, turnOut, BlockHead } from '../src';
  const positions = [
    { key: 'woof', name: 'WOOF', sub: '0.042 SOL', line: '1 of 3 invalidations hit; a large sell 12 min ago.' },
    { key: 'pixel', name: 'PIXEL', sub: '0.031 SOL', line: 'Marked near entry; next review in 2:41.' },
    { key: 'moth', name: 'MOTH', sub: '0.018 SOL', line: 'Exit value 7 % under mark; 1 add left.' },
  ];
  let tab = $state('open');
  let at = $state(0);
  let dir = $state(1);
  let follow = $state(false);
  const move = (d: number) => { dir = d; at = (at + d + positions.length) % positions.length; };
  let picked = $state('woof');
  let focus = $state(false);
  const sel = $derived(positions.find((p) => p.key === picked)!);
</script>

<BlockHead label="Stage" meta="tabs, tools, stepper, caption, panel; F to expand" />
<Stage id="story-stage" label="Book" tabs={[{ key: 'open', label: 'Open', n: 3 }, { key: 'closed', label: 'Closed today', n: 6 }, { key: 'days', label: 'Last 14 days', n: 14 }]} bind:tab
  tools={[{ key: 'follow', label: 'Follow the newest', glyph: 'arrow-down', pressed: follow, onclick: () => (follow = !follow) }]}
  caption="The position needing attention first: an invalidation hit, a large sell, the biggest gap." hint="Drag or use J and K to turn"
  step={{ label: `${at + 1} of ${positions.length}`, prev: () => move(-1), next: () => move(1) }} panelKey={positions[at].key}>
  {#snippet stage({ dir: tabDir })}
    <div class="turns" data-tabdir={tabDir}>
      {#key `${tab}-${at}`}
        <div class="sheet" in:turnIn={{ dir }} out:turnOut={{ dir }}>
          <p class="t-label">{tab} · 0{at + 1} of 0{positions.length}</p>
          <p class="t-title">{positions[at].name}</p>
          <p class="t-body">{positions[at].line}</p>
        </div>
      {/key}
    </div>
  {/snippet}
  {#snippet panel()}
    <p class="t-label">Selected</p>
    <p class="t-body"><b>{positions[at].name}</b></p>
    <p class="t-secondary">{positions[at].sub} at exit</p>
    <p class="t-secondary">{positions[at].line}</p>
  {/snippet}
</Stage>

<div class="gap"></div>
<BlockHead label="StageFrame" meta="detail page frame with StageTabs and TurnPill" />
<StageFrame screen="story-frame" hint="Drag to turn; F to focus" caption={`${sel.name}: ${sel.line}`} bind:focus panelLabel="Token">
  {#snippet tabs()}<StageTabs items={positions} selected={picked} label="Positions" onselect={(k) => (picked = k)} />{/snippet}
  {#snippet stage()}<div class="big"><p class="t-title">{sel.name}</p></div>{/snippet}
  {#snippet pill()}<TurnPill label="Turn" back={{ label: 'Previous', icon: stageIcons.prev, onclick: () => {} }} middle={{ label: 'Reset', text: '0 deg' }} forward={{ label: 'Next', icon: stageIcons.next, onclick: () => {} }} />{/snippet}
  {#snippet panel()}<p class="t-body">{sel.sub} at exit</p><p class="t-secondary">{sel.line}</p>{/snippet}
</StageFrame>

<style>
  .turns { display: grid; min-height: 220px; }
  .sheet { grid-area: 1 / 1; padding: var(--size-6); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); }
  .sheet p { margin: 0 0 var(--size-2); }
  .gap { height: var(--size-12); }
  .big { display: grid; place-items: center; height: 100%; }
</style>
