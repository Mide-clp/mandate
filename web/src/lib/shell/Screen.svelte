<!-- One screen inside the frame: the head (page name 14 faint, the verdict in Literata, the sub line, the one
     primary action at right), the notices, the screen's own content, and the detail panel when it has one (a
     floating sticky card on desk, a bottom sheet with a grip under 1024). Renders <main> and <aside> as direct
     children of .frame, so the grid places them. -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { Kill } from '$lib/types';
  import Notices from './Notices.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import EvidenceBody from '$lib/ui/EvidenceBody.svelte';
  import { getEvidence } from '$lib/state/evidence.svelte';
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
    kill = null,
    panelKey = null,
    onclose,
    sample = true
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
    /** What the panel shows; when it changes to something, the phone sheet opens. */
    panelKey?: string | null;
    onclose?: () => void;
    /** false: the page carries its own sample-data words, so the shared banner is left out. */
    sample?: boolean;
  } = $props();
  let open = $state(false);
  const ev = getEvidence();
  const evOpen = $derived(!!ev?.open);
  const showPanel = $derived(evOpen || !!panel);
  // the sheet opens when something is chosen; the panel itself is closed until then (the stage takes the width)
  $effect(() => {
    const k = (ev?.current ?? '') + '|' + (panelKey ?? '');
    if (k !== '|') open = true;
    else open = false;
  });
  function closeEv() {
    ev?.close();
    if (!panel) open = false;
  }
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
  <div id="notices"><Notices {kill} {sample} />{#if notices}{@render notices()}{/if}</div>
  {#if children}{@render children()}{/if}
</main>
{#if showPanel}
  <aside class="panel" class:open id="panel" aria-label="Detail">
    <button class="grip" aria-label="Open or close the detail sheet" aria-expanded={open} onclick={() => (open = !open)}></button>
    {#if evOpen && ev}
      <div class="bar"><span id="panel-title">Where it comes from</span><span id="panel-tools"><button aria-label="Close" onclick={closeEv}><Icon name="cross" /></button></span></div>
      {#key ev.current}<div class="panel-body swap" id="panel-body" aria-live="polite"><EvidenceBody {ev} /></div>{/key}
    {:else if panel}
      <div class="bar"><span id="panel-title">{panelTitle}</span><span id="panel-tools">{#if panelTools}{@render panelTools()}{/if}{#if onclose}<button aria-label="Close" onclick={onclose}><Icon name="cross" /></button>{/if}</span></div>
      {#key panelKey}<div class="panel-body swap" id="panel-body" aria-live="polite">{@render panel()}</div>{/key}
    {/if}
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
