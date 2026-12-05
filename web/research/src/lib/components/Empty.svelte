<!--
  Empty: the only way an empty area is rendered (empty states skill). Renders nothing unless the query is success with
  zero rows, so "No events yet" can never show over a pending fetch. Text only, left-aligned on the block edge, 304 px,
  24 px block padding, the height it needs, one underlined link at most, never a button.
  Three looks: the block default (a 14 px weight 500 heading, the gray sentence under it 4 px apart); firstRun (the
  Home first-run page: micro-label, the one illustration, 464 px, centred in the content column); and lede (a detail
  panel with nothing researched yet: an eyebrow micro-label, the entity's name at h1 size, the sentence in ink; it
  holds the panel's place, so it carries data-block="lede").
  Props: status, count, type, heading, line, link, screen (data-screen for the acceptance test), replacesHeading (the
  heading renders as the block's h2; true on every block-level use), firstRun, look ('block' | 'lede'), eyebrow (lede).
-->
<script lang="ts">
  import { MediaQuery } from 'svelte/reactivity';
  import FirstRun from '#lib/illustrations/FirstRun.svelte';
  let { status, count, type, heading, line, link, screen, replacesHeading = false, firstRun = false, look = 'block', eyebrow }: {
    status: 'pending' | 'error' | 'success'; count: number | undefined; type: 'first-use' | 'no-results' | 'cleared';
    heading: string; line: string; link?: { label: string; href?: string; onclick?: () => void }; screen: string;
    replacesHeading?: boolean; firstRun?: boolean; look?: 'block' | 'lede'; eyebrow?: string;
  } = $props();
  const show = $derived(status === 'success' && count === 0);
  const wide = new MediaQuery('(width >= 640px)', true);
  const level = $derived(replacesHeading || firstRun || look === 'lede' ? 2 : 3);
</script>

{#if show}
  <section class="empty" class:first-run={firstRun} class:lede={look === 'lede'} data-slot="empty" data-empty={type} data-screen={screen} data-component="Empty"
    data-block={look === 'lede' ? 'lede' : undefined} aria-live="polite">
    {#if firstRun}
      <p class="t-label micro">First run</p>
      <FirstRun small={!wide.current} />
    {/if}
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
  @media (--bp-desk) { .first-run { padding-top: 96px; } }
  .first-run .link { margin-top: 0; }
  .lede { display: grid; gap: var(--size-2); max-width: none; padding: 0; }
  .lede .title { font-size: var(--text-h1); line-height: var(--text-h1-lh); letter-spacing: var(--tracking-h1); }
  .lede .line { color: var(--fg); text-wrap: pretty; }
</style>
