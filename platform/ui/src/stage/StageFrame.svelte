<!--
  StageFrame: the Feather Atlas frame every detail page shares (docs/design/interaction-feel.md). Tabs across the
  top, the stage with its tool rail on the left edge, its main-axis pill at the bottom and a caption under it in its
  own voice, and the detail panel on the right (desk) or as a 40 dvh bottom sheet over the stage (phone). A hint names
  the gestures once and fades on the first touch, remembered per screen. Focus mode (F, or the rail's focus tool):
  the tabs fade up 16 px, the panel slides 24 px out and fades, the stage takes the whole frame; Escape returns.
  Shared by platform/ui (decision D23).
  Props: screen (hint memory key), hint, caption, focus (bindable), tabs, stage, rail, pill, panel snippets,
  panelLabel (accessible name of the panel region).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { onMount } from 'svelte';
  let { screen, hint, caption, focus = $bindable(false), tabs, stage, rail, pill, panel, panelLabel = 'Details' }: {
    screen: string; hint: string; caption: string; focus?: boolean; tabs?: Snippet; stage: Snippet; rail?: Snippet; pill?: Snippet; panel: Snippet; panelLabel?: string;
  } = $props();

  const KEY = $derived(`harness_hint_${screen}`); // the research key, kept so a hint seen once stays seen
  let hinted = $state(true);
  onMount(() => { try { hinted = localStorage.getItem(KEY) === '1'; } catch { hinted = false; } });
  function used() { if (hinted) return; hinted = true; try { localStorage.setItem(KEY, '1'); } catch { /* private window */ } }

  function onkey(e: KeyboardEvent) {
    const t = e.target as HTMLElement | null;
    if (t?.closest('input, textarea, select, [contenteditable="true"], [role="dialog"]')) return;
    if (e.key === 'Escape' && focus) { focus = false; return; }
    if ((e.key === 'f' || e.key === 'F') && !e.metaKey && !e.ctrlKey && !e.altKey) { e.preventDefault(); focus = !focus; used(); }
  }
</script>

<svelte:window onkeydown={onkey} />

<section class="frame" data-focus={focus ? 'true' : undefined} data-component="StageFrame" onpointerdown={used} aria-label="Stage">
  {#if tabs}<div class="tabs">{@render tabs()}</div>{/if}
  <div class="body">
    <div class="stage">
      {@render stage()}
      {#if rail}<div class="rail" role="group" aria-label="Tools">{@render rail()}</div>{/if}
      {#if pill}<div class="pill">{@render pill()}</div>{/if}
      <p class="hint t-caption" class:gone={hinted} aria-hidden="true">{hint}</p>
    </div>
    <p class="caption t-secondary">{caption}</p>
    <aside class="panel" aria-label={panelLabel} aria-live="polite">
      <span class="handle" aria-hidden="true"></span>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <div class="scroll" tabindex="0">{@render panel()}</div>
    </aside>
  </div>
</section>

<style>
  .frame { --panel-w: 352px; display: grid; gap: var(--size-3); min-width: 0; }
  .tabs { min-width: 0; transition: opacity var(--motion-exit) var(--ease-exit), translate var(--motion-exit) var(--ease-exit); }
  .body { position: relative; display: grid; grid-template-columns: minmax(0, 1fr); grid-template-rows: auto auto; padding-right: calc(var(--panel-w) + var(--size-8)); min-height: clamp(520px, calc(100dvh - 300px), 660px); }
  .stage { position: relative; min-width: 0; height: clamp(460px, calc(100dvh - 340px), 620px); border-top: 1px solid var(--border-subtle); border-bottom: 1px solid var(--border-subtle); overflow: hidden; }
  .rail { position: absolute; left: 0; top: 50%; translate: 0 -50%; z-index: 4; display: grid; gap: var(--size-2); }
  .pill { position: absolute; left: 50%; bottom: var(--size-4); translate: -50% 0; z-index: 4; }
  .hint { position: absolute; top: var(--size-3); right: var(--size-3); z-index: 4; margin: 0; color: var(--fg-muted); pointer-events: none; transition: opacity var(--motion-exit) var(--ease-exit); }
  .hint.gone { opacity: 0; }
  .caption { margin: var(--size-2) 0 0; color: var(--fg); text-align: center; text-wrap: balance; }
  .panel { position: absolute; top: 0; right: 0; bottom: 0; width: var(--panel-w); display: grid; grid-template-rows: auto minmax(0, 1fr); border-top: var(--rule-width, 1px) solid var(--rule-color, var(--border-subtle)); background: var(--bg-app); z-index: 5;
    transition: opacity var(--motion-exit) var(--ease-exit), translate var(--motion-exit) var(--ease-exit); }
  .handle { display: none; }
  .scroll { overflow-y: auto; min-height: 0; padding: var(--size-4) 0 var(--size-2); scrollbar-width: thin; }
  [data-focus] .tabs { opacity: 0; translate: 0 -16px; pointer-events: none; }
  [data-focus] .panel { opacity: 0; translate: 24px 0; pointer-events: none; visibility: hidden; transition-property: opacity, translate, visibility; }
  [data-focus] .body { padding-right: 0; }
  @media (width < 1024px) {
    .body { padding-right: 0; min-height: 0; }
    .stage { height: calc(100dvh - 140px); min-height: 560px; }
    .pill { bottom: calc(min(40dvh, 340px) + var(--size-2)); }
    .caption { display: none; }
    .rail { top: var(--size-3); translate: none; grid-auto-flow: column; }
    .panel { top: auto; left: 0; width: auto; height: 40dvh; max-height: 340px; border-top: 1px solid var(--border-strong); border-radius: var(--radius-lg) var(--radius-lg) 0 0; box-shadow: var(--shadow-ambient); bottom: 0; }
    .handle { display: block; justify-self: center; width: 36px; height: 4px; margin-top: var(--size-2); border-radius: var(--radius-pill); background: var(--border); }
    .scroll { padding: var(--size-2) var(--size-4) var(--size-4); }
    [data-focus] .panel { translate: 0 100%; }
    [data-focus] .pill { bottom: var(--size-4); }
    .hint { display: none; }
  }
</style>
