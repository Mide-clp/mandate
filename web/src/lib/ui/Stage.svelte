<!-- The stage: underline tabs (40 high, a 2 px green line under the chosen one; arrow keys move between them), the
     labelled tools row above the body (segmented groups for one-of-n choices, never an icon rail), the white card
     with the screen's view, and the line under it (the page names the time zone once: "Times are UTC").
     Tool keys work from anywhere on the page, except while typing or in a dialog. -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import Rail, { type Tool } from './Rail.svelte';
  let {
    tabs = [],
    tab = $bindable(''),
    tools = [],
    foot = 'Times are UTC',
    label = 'Stage',
    onkey,
    ontab,
    children
  }: {
    tabs?: { id: string; label: string; badge?: Snippet }[];
    tab?: string;
    tools?: Tool[];
    foot?: string;
    label?: string;
    onkey?: (e: KeyboardEvent) => boolean | void;
    ontab?: (id: string) => void;
    children: Snippet;
  } = $props();
  let body: HTMLDivElement;
  let anim = $state('');
  const reduced = () => document.documentElement.classList.contains('rm') || matchMedia('(prefers-reduced-motion: reduce)').matches;

  function setTab(id: string, fromKey = false) {
    if (id === tab) return;
    const ids = tabs.map((t) => t.id);
    const dir = ids.indexOf(id) > ids.indexOf(tab) ? 1 : -1;
    const go = () => {
      tab = id;
      ontab?.(id);
    };
    if (fromKey || reduced()) {
      go();
      if (!fromKey) flash('in-l');
      return;
    }
    anim = dir > 0 ? 'out-l' : 'out-r';
    setTimeout(() => {
      go();
      flash(dir > 0 ? 'in-r' : 'in-l');
    }, 120);
  }
  function flash(c: string) {
    anim = c;
    setTimeout(() => (anim = ''), 130);
  }
  function tabKey(e: KeyboardEvent) {
    if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
    const ids = tabs.map((t) => t.id);
    const next = ids[ids.indexOf(tab) + (e.key === 'ArrowRight' ? 1 : -1)];
    if (next) {
      setTab(next, true);
      (e.currentTarget as HTMLElement).querySelector<HTMLElement>(`[data-tab="${next}"]`)?.focus();
    }
    e.preventDefault();
    e.stopPropagation();
  }
  function pageKey(e: KeyboardEvent) {
    const t = e.target as HTMLElement | null;
    if (t?.closest('input, textarea, select, [contenteditable]') || e.metaKey || e.ctrlKey || e.altKey || document.querySelector('.scrim')) return;
    const tool = tools.find((x) => x.key && x.key.toLowerCase() === e.key.toLowerCase());
    if (tool && !tool.disabled) {
      tool.onclick();
      e.preventDefault();
      return;
    }
    if (onkey?.(e)) e.preventDefault();
  }
</script>

<svelte:window onkeydown={pageKey} />
<section aria-label={label}>
  {#if tabs.length}
    <div class="tabs" role="tablist" tabindex="-1" onkeydown={tabKey}>
      {#each tabs as t (t.id)}
        <button class="tab" role="tab" data-tab={t.id} aria-selected={t.id === tab} tabindex={t.id === tab ? 0 : -1} onclick={() => setTab(t.id)}>{t.label}{#if t.badge}{@render t.badge()}{/if}</button>
      {/each}
    </div>
  {/if}
  <div class="stage">
    <div class="stage-body {anim}" role={tabs.length ? 'tabpanel' : undefined} bind:this={body}>{@render children()}</div>
    <Rail {tools} />
  </div>
  <div class="under"><span></span><span class="foot">{foot}</span></div>
</section>
