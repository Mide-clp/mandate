<!--
  AssetMark: the asset's small identity mark beside its name (the medallion, kept small: the page is about the asset,
  the medal only marks it). A 48 px struck face painted on a 2D canvas (#lib/specimen/face, no three.js), with the
  symbol as a monogram until it is painted. For a researched asset the mark is a button, "Turn the medallion", that
  opens the optional view: the 3D specimen with the report's claims in orbit (drag to turn, point at a bead to read a
  claim), in a dialog, loaded only when asked for. An unresearched asset's medal is struck blank, so its mark is only
  a mark.
  Props: input (the specimen input: id, name, sym, score, stage, hue, claims), researched.
  Hooks: [data-component="AssetMark"], [data-mark-open], [data-medallion-view].
-->
<script lang="ts">
  import { Dialog } from 'bits-ui';
  import Button from '#lib/components/Button.svelte';
  import Specimen from './Specimen.svelte';
  import type { SpecimenInput } from '#lib/specimen/stage';

  let { input, researched = false }: { input: SpecimenInput & { id: string }; researched?: boolean } = $props();
  let open = $state(false);
  let hot = $state(-1);
  // Painted faces by asset id; the page keeps one mark, so this stays tiny.
  let faces = $state<Record<string, string>>({});
  const face = $derived(faces[input.id] ?? '');
  /** Paints the face once per asset when the mark is on the page (an attachment, so it reruns when the asset changes). */
  const paint = () => {
    const want = { ...input };
    if (faces[want.id] !== undefined) return;
    import('#lib/specimen/face').then((m) => {
      let url: string;
      try { url = m.thumbnail({ name: want.name, symbol: want.sym, score: want.score, stage: want.stage }, want.hue, 96); } catch { url = ''; }
      faces = { ...faces, [want.id]: url };
    }).catch(() => undefined);
  };
  const n = $derived(input.claims.length);
</script>

{#snippet disc()}
  <span class="disc" style:--h={input.hue} aria-hidden="true" {@attach paint}>
    {#if face}<img src={face} alt="" width="48" height="48" />{:else}<span class="mono">{input.sym.slice(0, 4)}</span>{/if}
  </span>
{/snippet}

{#if researched}
  <button type="button" class="mark open" data-component="AssetMark" data-mark-open aria-label={`Turn the medallion: ${input.name}, ${n} ${n === 1 ? 'claim' : 'claims'} in orbit`} onclick={() => (open = true)}>
    {@render disc()}
  </button>
  <Dialog.Root bind:open>
    <Dialog.Portal>
      <Dialog.Overlay class="medal-scrim" />
      <Dialog.Content class="medal-panel" data-medallion-view aria-describedby={undefined}>
        <header class="head">
          <div>
            <p class="t-label kicker">The medallion</p>
            <Dialog.Title class="keep-title">{input.name}</Dialog.Title>
          </div>
          <Button variant="tool" glyph="x" aria-label="Close" title="Close (Esc)" onclick={() => (open = false)}>Close</Button>
        </header>
        <div class="stage">{#if open}<Specimen {input} bind:hot />{/if}</div>
        <p class="t-caption cap">Struck from its name, score and stage; each bead is a claim from the latest report, larger for a stronger source, coloured for or against. Drag to turn, point at a bead to read it.</p>
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>
{:else}
  <span class="mark" data-component="AssetMark">{@render disc()}</span>
{/if}

<style>
  .mark { display: inline-flex; flex: none; padding: 0; border: 0; background: none; border-radius: var(--radius-pill); }
  .open { cursor: zoom-in; }
  .open:focus-visible { outline: 2px solid var(--ring); outline-offset: 3px; }
  .disc { position: relative; display: grid; place-items: center; width: 48px; height: 48px; border-radius: var(--radius-pill); overflow: hidden; background: var(--bg-element); box-shadow: inset 0 0 0 1px var(--border); }
  .disc img { width: 48px; height: 48px; display: block; }
  .mono { font-family: var(--font-mono); font-size: var(--text-micro); line-height: var(--text-micro-lh); letter-spacing: var(--tracking-label); color: var(--fg-muted); }
  @media (hover: hover) and (prefers-reduced-motion: no-preference) {
    .open .disc { transition: scale var(--motion-base) var(--ease-spring), rotate var(--motion-base) var(--ease-spring); }
    .open:hover .disc { scale: 1.08; rotate: -8deg; }
  }
  :global(.medal-scrim) { position: fixed; inset: 0; z-index: var(--z-dialog); background: oklch(0.17 0 0 / 0.36); }
  :global(.medal-panel) { position: fixed; z-index: var(--z-dialog); left: 50%; top: 6vh; translate: -50% 0; width: min(720px, calc(100vw - 32px)); max-height: 88dvh; overflow: auto;
    display: grid; background: var(--bg-app); color: var(--fg); border: 1px solid var(--fg); border-radius: var(--radius-md); box-shadow: 8px 8px 0 var(--card-shadow); }
  .head { display: flex; justify-content: space-between; align-items: start; gap: var(--size-4); padding: var(--size-5) var(--size-5) var(--size-3); border-bottom: 1px solid var(--border-subtle); }
  .kicker { color: var(--fg-muted); }
  .stage { position: relative; height: min(56dvh, 480px); }
  .cap { margin: 0; padding: var(--size-3) var(--size-5) var(--size-5); color: var(--fg-muted); }
  @media (width < 640px) { :global(.medal-panel) { top: auto; bottom: 0; left: 0; translate: none; width: 100%; border-radius: var(--radius-lg) var(--radius-lg) 0 0; box-shadow: none; border-width: 1px 0 0; } }
  @media (prefers-reduced-motion: no-preference) { :global(.medal-panel) { animation: asset-rise 260ms var(--ease-studio) both; } }
</style>
