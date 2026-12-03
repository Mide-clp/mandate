<!-- One screen inside the frame: the head (page name 14 faint, the verdict in Literata, the sub line, the one
     primary action at right), the notices, the screen's own content, and the detail panel when it has one (a
     floating sticky card on desk, a bottom sheet with a grip under 1024). Renders <main> and <aside> as direct
     children of .frame, so the grid places them. -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { Kill } from '$lib/types';
  import Notices from './Notices.svelte';
  let {
    title,
    verdict,
    sub = '',
    acts,
    notices,
    children,
    panel,
    panelTitle = 'Detail',
    panelTools,
    pin = false,
    kill = null
  }: {
    title: string;
    verdict?: Snippet | string;
    sub?: string;
    acts?: Snippet;
    notices?: Snippet;
    children?: Snippet;
    panel?: Snippet;
    panelTitle?: string;
    panelTools?: Snippet;
    pin?: boolean;
    kill?: Kill | null;
  } = $props();
  let open = $state(false);
</script>

<main class="main" id="main">
  <div class="head">
    <h1>{title}</h1>
    <div class="acts" id="acts" class:pinned-off={pin}>{#if acts}{@render acts()}{/if}</div>
    {#if verdict}
      <p class="cap" id="cap">
        {#if typeof verdict === 'string'}{verdict}{:else}{@render verdict()}{/if}
        {#if sub}<span class="sub">{sub}</span>{/if}
      </p>
    {/if}
  </div>
  <div id="notices"><Notices {kill} />{#if notices}{@render notices()}{/if}</div>
  {#if children}{@render children()}{/if}
</main>
{#if panel}
  <aside class="panel" class:open id="panel" aria-label="Detail">
    <button class="grip" aria-label="Open or close the detail sheet" aria-expanded={open} onclick={() => (open = !open)}></button>
    <div class="bar"><span id="panel-title">{panelTitle}</span><span id="panel-tools">{#if panelTools}{@render panelTools()}{/if}</span></div>
    <div class="panel-body" id="panel-body" aria-live="polite">{@render panel()}</div>
  </aside>
{/if}
{#if pin && acts}<div class="pinned">{@render acts()}</div>{/if}

<style>
  @media (max-width: 1023px) {
    .pinned-off { display: none !important; }
  }
  @media (min-width: 1024px) {
    .pinned { display: none; }
  }
</style>
