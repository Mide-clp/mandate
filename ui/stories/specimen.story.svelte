<script lang="ts" module>
  export const meta = { title: 'Specimen (3D medallion)', group: '3D', note: 'drag, zoom, switch; flat face fallback' };
</script>
<script lang="ts">
  import { BlockHead, Button } from '../src';
  import { Specimen, SpecimenMark, type SpecimenSubject } from '../src/specimen';

  const subjects: SpecimenSubject[] = [
    { id: 'woof', name: 'WOOF', symbol: 'WOOF', score: 72, stage: 'Open position', inscription: { front: 'WOOF · OPEN POSITION · 0.042 SOL AT EXIT · ', backTitle: 'Meme Desk', backLine: 'PAPER · SOLANA', backRing: 'STRUCK ON THE PLATFORM · FOR PAPER TRADING ONLY · ' },
      nodes: [
        { id: 'a', weight: 0.9, stance: 'for', label: 'Called by Channel A at 14:02', source: 'Channel A' },
        { id: 'b', weight: 0.6, stance: 'for', label: 'Holder surge, 120 new holders in an hour', source: 'GeckoTerminal' },
        { id: 'c', weight: 0.4, stance: 'against', label: 'Top holder sold 2.1 % of supply', source: 'Helius' },
        { id: 'd', weight: 0.3, stance: 'neutral', label: 'Listed on a new pool', source: 'DexScreener' },
        { id: 'e', weight: 0.7, stance: 'for', label: 'Buy pressure 3 to 1 over 15 min', source: 'Trades' },
        { id: 'f', weight: 0.5, stance: 'against', label: 'Liquidity fell 18 % in an hour', source: 'Jupiter' },
      ] },
    { id: 'pixel', name: 'PIXEL', symbol: 'PIX', score: 41, stage: 'Watching',
      nodes: [
        { id: 'g', weight: 0.5, stance: 'for', label: 'Called by Channel B', source: 'Channel B' },
        { id: 'h', weight: 0.8, stance: 'against', label: 'Dev wallet moved 4 % of supply', source: 'Helius' },
        { id: 'i', weight: 0.3, stance: 'neutral', label: 'Sampled every 30 s', source: 'Desk' },
      ] },
  ];
  let at = $state(0);
  let dir = $state(1);
  let hot = $state<string | null>(null);
  const turn = (d: number) => { dir = d; at = (at + d + subjects.length) % subjects.length; };
  const s = $derived(subjects[at]);
</script>

<BlockHead label="Medallion" meta={`${s.name}, ${s.nodes.length} nodes in orbit`} />
<div class="row">
  <Button size="sm" onclick={() => turn(-1)}>Previous token</Button>
  <Button size="sm" onclick={() => turn(1)}>Next token</Button>
</div>
<div class="stage" data-testid="stage3d"><Specimen subject={s} {dir} {hot} onhover={(id) => (hot = id)} frame={[0.5, 0.5, 0.6]} /></div>
<ul class="nodes">
  {#each s.nodes as n (n.id)}<li class="fx-row" class:on={hot === n.id} onpointerenter={() => (hot = n.id)} onpointerleave={() => (hot = null)}><b data-stance={n.stance}>{n.stance}</b> {n.label}</li>{/each}
</ul>

<BlockHead label="Flat face" meta="the fallback, and the still frame under reduced motion" />
<div class="stage small" data-testid="stageflat"><Specimen subject={s} still frame={[0.5, 0.5, 0.6]} /></div>

<BlockHead label="Mark" meta="48 px, opens the 3D view" />
<div class="row"><SpecimenMark subject={subjects[0]} onturn={() => (at = 0)} /><SpecimenMark subject={subjects[1]} size={32} /></div>

<style>
  .row { display: flex; gap: var(--size-3); align-items: center; margin: var(--size-3) 0 var(--size-4); }
  .stage { height: 360px; border: 1px solid var(--border-subtle); border-radius: var(--radius-md); }
  .stage.small { height: 220px; margin-top: var(--size-3); }
  .nodes { list-style: none; padding: 0 0 0 var(--size-3); margin: var(--size-3) 0 var(--size-8); }
  .nodes li { padding: var(--size-1) 0; }
  .nodes li.on { font-weight: 500; }
  .nodes b { font-weight: 500; text-transform: uppercase; font-size: var(--text-label); color: var(--fg-success); }
  .nodes b[data-stance='against'] { color: var(--fg-danger); }
  .nodes b[data-stance='neutral'] { color: var(--fg-muted); }
</style>
