<script lang="ts" module>
  export const meta = { title: 'Isometric kit', group: 'Illustrations', note: 'parts, pictures, the hero scene' };
</script>
<script lang="ts">
  import { BlockHead, Pic, HeroScene, KitFrame, KitBox, Prism, Coin, Person, cast, octo, PIC_VIEW, motion, type PicName } from '../src';
  const names = Object.keys(PIC_VIEW) as PicName[];
  const play = $derived(!motion.reduced);
</script>

<BlockHead label="Hero scene" meta="loops only while in view and motion is welcome" />
<div class="hero"><HeroScene {play} /></div>
<p class="t-secondary muted">A coin travels from the listing machine to the turntable and on to the desk.</p>

<BlockHead label="Parts" meta="Frame, Prism, Box, Coin, Person" />
<div class="parts">
  <KitFrame view={[-160, -210, 320, 280]}>
    {#snippet children()}
      <Prism shape={octo(-60, -60, 120, 120, 30)} h={18} ramp="sg" shadow={1} />
      <KitBox x={-30} y={-20} z={18} w={40} d={40} h={36} ramp="sa" />
      <Coin x={40} y={-40} r={16} sparkle />
      <Person x={-70} y={-20} {...cast.devil} />
    {/snippet}
  </KitFrame>
</div>

<BlockHead label="Pictures" meta={`${names.length} small drawings`} />
<div class="pics">
  {#each names as n (n)}<figure><div class="pic"><Pic name={n} /></div><figcaption class="t-caption muted">{n}</figcaption></figure>{/each}
</div>

<style>
  .hero { max-width: 960px; margin: var(--size-3) 0 var(--size-2); }
  .parts { max-width: 420px; margin: var(--size-3) 0 var(--size-8); }
  .pics { display: grid; grid-template-columns: repeat(auto-fill, minmax(120px, 1fr)); gap: var(--size-4); margin: var(--size-3) 0 var(--size-8); }
  figure { margin: 0; }
  .pic { aspect-ratio: 3 / 2; display: grid; place-items: center; }
  .pic :global(svg) { width: 100%; height: 100%; }
</style>
