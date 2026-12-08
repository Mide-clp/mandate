<!--
  Empty: the only way to render an empty area.
  It renders nothing unless the query succeeds with zero rows. Thus "No events yet" never shows over a pending fetch.
  It is text only: left-aligned on the block edge, 304 px, 24 px block padding, the height it needs.
  It has one underlined link at most and no button.
  Looks:
    block (default): a 14 px weight 500 heading, with the gray sentence 4 px below it.
    firstRun: the Home first-run page. A micro-label and the one illustration, 464 px, centred in the content column.
    lede: a detail panel with no research yet. An eyebrow micro-label, the entity name at h1 size and the sentence in ink.
      It keeps the place of the panel, so it has data-block="lede".
    scene: a drawn scene (an EmptyScene, or a desk scene from the isometric kit) in the scene snippet.
      The scene is above the heading, at the full width of the block.
      The heading and the line are its caption. They say what happens next and give one link.
      The scene is aria-hidden. The caption has the meaning.
      Use it for first use, empty but running, halted and stopped.
  force shows the block without a query, because a halted state is not a fetch.
  Props: status, count, type, heading, line, link, screen (data-screen for the acceptance test), replacesHeading (the
  heading renders as the h2 of the block; true for all block-level uses), firstRun, look ('block' | 'lede' | 'scene'),
  eyebrow (lede), scene (snippet), force.
-->
<script lang="ts">
  import { MediaQuery } from 'svelte/reactivity';
  import type { Snippet } from 'svelte';
  import FirstRun from '../illustrations/FirstRun.svelte';
  let { status = 'success', count = 0, type, heading, line, link, screen, replacesHeading = false, firstRun = false, look = 'block', eyebrow, scene, force = false }: {
    status?: 'pending' | 'error' | 'success'; count?: number | undefined; type: 'first-use' | 'no-results' | 'cleared' | 'empty' | 'halted' | 'stopped';
    heading: string; line: string; link?: { label: string; href?: string; onclick?: () => void }; screen: string;
    replacesHeading?: boolean; firstRun?: boolean; look?: 'block' | 'lede' | 'scene'; eyebrow?: string; scene?: Snippet; force?: boolean;
  } = $props();
  const show = $derived(force || (status === 'success' && count === 0));
  const isScene = $derived(look === 'scene' || !!scene);
  const wide = new MediaQuery('(width >= 640px)', true);
  const level = $derived(replacesHeading || firstRun || look === 'lede' ? 2 : 3);
</script>

{#if show}
  <section class="empty" class:first-run={firstRun} class:lede={look === 'lede'} class:scene={isScene} data-slot="empty" data-empty={type} data-screen={screen} data-component="Empty"
    data-block={look === 'lede' ? 'lede' : undefined} aria-live="polite">
    {#if firstRun}
      <p class="t-label micro">First run</p>
      <FirstRun small={!wide.current} />
    {/if}
    {#if scene}<div class="scene-slot" aria-hidden="true" data-scene>{@render scene()}</div>{/if}
    {#if eyebrow}<p class="t-label micro">{eyebrow}</p>{/if}
    <div class="head">
      <svelte:element this={`h${level}`} class="title" class:t-body={look !== 'lede'}>{heading}</svelte:element>
      <p class="line" class:t-body={look !== 'lede'}>{line}</p>
    </div>
    {#if link}
      {#if link.href}
        <a class="link" href={link.href}>{link.label}</a>
      {:else}
        <a class="link" href="#top" role="button" onclick={(e) => { e.preventDefault(); link.onclick?.(); }}>{link.label}</a>
      {/if}
    {/if}
  </section>
{/if}

<style>
  .empty { display: block; max-width: var(--layout-empty); padding: var(--size-6) 0; text-align: left; }
  .head { display: grid; gap: var(--size-1); }
  .title { margin: 0; font-weight: 500; color: var(--fg); }
  .line { margin: 0; color: var(--fg-muted); }
  .link { display: inline-block; margin-top: var(--size-3); color: var(--fg); font-size: var(--text-body); line-height: var(--text-body-lh); text-decoration: underline; text-decoration-thickness: 1px; text-underline-offset: 2px; cursor: pointer; }
  @media (hover: hover) { .link:hover { text-decoration-thickness: 2px; } }
  .micro { margin: 0; color: var(--fg-muted); }
  .first-run { display: grid; justify-items: center; gap: var(--size-6); max-width: 464px; margin: 0 auto; padding: var(--size-12) 0 0; text-align: center; }
  @media (width >= 1024px) { .first-run { padding-top: 96px; } }
  .first-run .link { margin-top: 0; }
  .lede { display: grid; gap: var(--size-2); max-width: none; padding: 0; }
  .lede .title { font-size: var(--text-h1); line-height: var(--text-h1-lh); letter-spacing: var(--tracking-h1); }
  .lede .line { color: var(--fg); text-wrap: pretty; }
  .scene { display: grid; gap: var(--size-3); max-width: none; padding: var(--size-4) 0 var(--size-6); }
  .scene-slot { position: relative; width: 100%; overflow: hidden; }
  .scene .head { max-width: var(--layout-empty); }
  .scene .link { margin-top: 0; }
</style>
