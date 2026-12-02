<!--
  SpecimenMark: the subject's struck face at mark size (48 px by default) for a page header or a card, painted in 2D
  from the same face as the 3D medallion, with an optional "Turn the medallion" control that opens the 3D view
  (platform/ui, decision D23; after the research console's AssetMark). The face is decorative; the control has its
  own words. Under reduced motion it is the same still face.
  Props: subject (name, symbol, hue, score, stage, inscription), size (px), onturn (shows the control when set),
  turnLabel.
-->
<script lang="ts">
  import { loadFaceFonts, thumbnail, hueOf } from './face';
  import type { SpecimenSubject } from './types';
  let { subject, size = 48, onturn, turnLabel = 'Turn the medallion' }: {
    subject: Omit<SpecimenSubject, 'nodes' | 'id'> & { id?: string; nodes?: SpecimenSubject['nodes'] }; size?: number; onturn?: () => void; turnLabel?: string;
  } = $props();
  let src = $state('');
  $effect(() => {
    const s = { name: subject.name, symbol: subject.symbol, score: subject.score ?? null, stage: subject.stage, inscription: subject.inscription };
    const hue = subject.hue ?? hueOf(subject.name);
    const px = Math.ceil(size * 2);
    let gone = false;
    loadFaceFonts().then(() => { if (!gone) src = thumbnail(s, hue, px); });
    return () => { gone = true; };
  });
</script>

<span class="mark" data-component="SpecimenMark" style:--s={`${size}px`}>
  {#if onturn}
    <button type="button" class="face btn" onclick={onturn} aria-label={`${turnLabel}: ${subject.name}`}>
      {#if src}<img {src} alt="" />{/if}
    </button>
  {:else}
    <span class="face" aria-hidden="true">{#if src}<img {src} alt="" />{/if}</span>
  {/if}
</span>

<style>
  .mark { display: inline-flex; flex: none; }
  .face { display: block; width: var(--s); height: var(--s); padding: 0; border: 0; border-radius: 50%; background: var(--bg-element); overflow: hidden; box-shadow: 0 2px 6px color-mix(in oklch, var(--fg) 20%, transparent); }
  .face img { display: block; width: 100%; height: 100%; }
  .btn { cursor: pointer; }
  @media (hover: hover) and (prefers-reduced-motion: no-preference) {
    .btn { transition: rotate var(--motion-lift) var(--ease-spring), scale var(--motion-fast) var(--ease-enter); }
    .btn:hover { rotate: -12deg; }
    .btn:active { scale: 0.94; }
  }
</style>
