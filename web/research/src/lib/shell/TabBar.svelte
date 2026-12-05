<!--
  TabBar (layout skill, hand only): fixed bottom, 56 plus the safe area. The sections the registry marks `phone`
  (Home, Activity, Money) get a tab each, glyph 20 over label 12, each a 44 target, and a last tab, More, opens a
  bottom sheet with the whole sidebar tree (every section and its pages, counts where they exist), so every screen
  is two taps away. The current tab is glyph plus label plus fg, never colour alone; More reads current when the page
  lives under it. Above the tabs, fixed, the 56 px kill switch bar with the state sentence left and the control right.
  The sheet rises with nav-sheet-in and its rows deal in with nav-unfold (reduced motion: they appear).
  A page that keeps its own bar in view (the asset page's summary bar, 18 Oct 2026: the operator's phone lost about
  170 px to the bottom bars) passes `folded`: the kill switch bar goes and its Stop control takes a last cell in the
  tab row instead, so Stop everything stays one tap away and the fixed chrome is the tab row alone.
  Props: current (section id), screen (current screen id), folded, onstop, onresume.
-->
<script lang="ts">
  import { Dialog } from 'bits-ui';
  import { afterNavigate } from '$app/navigation';
  import { tabScreens, navTree } from '#lib/nav/screens';
  import { useNavCounts } from '#lib/nav/counts.svelte';
  import Glyph from '#lib/components/Glyph.svelte';
  import Button from '#lib/components/Button.svelte';
  import KillSwitch from './KillSwitch.svelte';
  let { current, screen, folded = false, onstop, onresume }: { current?: string; screen?: string; folded?: boolean; onstop: () => Promise<unknown>; onresume: () => Promise<unknown> } = $props();
  const tabs = tabScreens();
  const tree = navTree();
  let more = $state(false);
  const underMore = $derived(!!current && !tabs.some((t) => t.id === current));
  const counts = useNavCounts(() => more);
  afterNavigate(() => { more = false; });
</script>

{#if !folded}<div class="killbar" data-component="KillBar"><KillSwitch size="kill" {onstop} {onresume} /></div>{/if}
<nav class="tabs" aria-label="Tabs" data-component="TabBar" data-folded={folded ? 'true' : undefined} style:--n={tabs.length + 1 + (folded ? 1 : 0)}>
  {#each tabs as t (t.id)}
    <a href={t.path} class="tab" aria-current={current === t.id ? 'page' : undefined}>
      <Glyph name={t.glyph!} size={20} />
      <span class="t-caption">{t.label}</span>
    </a>
  {/each}
  <button type="button" class="tab" aria-haspopup="dialog" aria-expanded={more} aria-current={underMore ? 'page' : undefined} data-tab="more" onclick={() => (more = true)}>
    <Glyph name="ellipsis" size={20} />
    <span class="t-caption">More</span>
  </button>
  {#if folded}<div class="tab stop" data-component="KillBar"><KillSwitch {onstop} {onresume} sentence={false} /></div>{/if}
</nav>

<Dialog.Root bind:open={more}>
  <Dialog.Portal>
    <Dialog.Overlay class="more-scrim" />
    <Dialog.Content class="more-sheet" data-component="MoreSheet" aria-describedby={undefined}>
      <header class="more-head">
        <Dialog.Title class="t-heading">Every screen</Dialog.Title>
        <Dialog.Close>{#snippet child({ props })}<Button {...props} glyph="x" iconOnly aria-label="Close">Close</Button>{/snippet}</Dialog.Close>
      </header>
      <nav aria-label="Every screen">
        <ul class="more-tree">
          {#each tree as { screen: s, children }, i (s.id)}
            <li class="more-sec" style:--i={i}>
              <a href={s.path} class="more-top" aria-current={screen === s.id ? 'page' : undefined} data-in={current === s.id ? '' : undefined}>
                <Glyph name={s.glyph!} size={20} /><span class="t-body">{s.label}</span>
              </a>
              {#if children.length}
                <ul class="more-kids" aria-label={`${s.label} pages`}>
                  {#each children as c (c.id)}
                    <li><a href={c.path} class="more-kid" aria-current={screen === c.id ? 'page' : undefined}><span class="t-secondary">{c.navLabel ?? c.label}</span>{#if counts.current[c.id]}<span class="t-data kn">{counts.current[c.id]}</span>{/if}</a></li>
                  {/each}
                </ul>
              {/if}
            </li>
          {/each}
        </ul>
      </nav>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>

<style>
  .killbar { position: fixed; left: 0; right: 0; bottom: calc(var(--layout-tabbar) + env(safe-area-inset-bottom)); z-index: var(--z-bar); display: flex; align-items: center; min-height: var(--layout-killbar); padding: 0 var(--space-gutter); background: var(--bg-app); border-top: 1px solid var(--border-subtle); }
  .tabs { position: fixed; left: 0; right: 0; bottom: 0; z-index: var(--z-bar); display: grid; grid-template-columns: repeat(var(--n), 1fr); height: calc(var(--layout-tabbar) + env(safe-area-inset-bottom)); padding-bottom: env(safe-area-inset-bottom); background: var(--bg-app); border-top: 1px solid var(--border-subtle); }
  .tab { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 2px; min-height: var(--row-touch); color: var(--fg-muted); cursor: pointer; }
  .tab[aria-current="page"] { color: var(--fg); }
  .stop { cursor: default; padding: 0 var(--size-1); }
  /* Press (system v2): the glyph presses to .92 under the finger and springs back. */
  @media (prefers-reduced-motion: no-preference) { .tab > :global(.glyph) { transition: scale var(--motion-lift) var(--ease-spring); } .tab:active > :global(.glyph) { scale: 0.92; transition-duration: var(--motion-fast); } }
  .tab[aria-current="page"] span { font-weight: 500; text-decoration: underline; text-decoration-thickness: 2px; text-underline-offset: 4px; }
  :global(.more-scrim) { position: fixed; inset: 0; z-index: var(--z-dialog); animation: dim-in var(--motion-dim) var(--ease-enter) both; }
  :global(.more-scrim::before) { content: ""; position: absolute; inset: 0; background: var(--fg); opacity: 0.2; }
  :global(.more-sheet) { position: fixed; z-index: var(--z-dialog); left: 0; right: 0; bottom: 0; max-height: 85dvh; overflow-y: auto; padding: 0 var(--space-gutter) calc(var(--space-gutter) + env(safe-area-inset-bottom)); background: var(--bg-popover); border-top: 2px solid var(--fg); border-radius: var(--radius-lg) var(--radius-lg) 0 0; box-shadow: var(--shadow-ambient); }
  @media (prefers-reduced-motion: no-preference) { :global(.more-sheet) { animation: nav-sheet-in var(--motion-fill) var(--ease-enter) both; } }
  @keyframes -global-nav-sheet-in { from { translate: 0 24px; opacity: 0; } }
  .more-head { position: sticky; top: 0; display: flex; align-items: center; justify-content: space-between; height: var(--size-12); background: var(--bg-popover); }
  .more-tree { display: grid; gap: var(--size-1); }
  @media (prefers-reduced-motion: no-preference) { .more-sec { animation: nav-unfold var(--motion-fill) var(--ease-enter) both; animation-delay: calc(var(--i) * 30ms); } }
  .more-sec + .more-sec { border-top: 1px solid var(--border-subtle); }
  .more-top { display: flex; align-items: center; gap: var(--size-3); min-height: var(--row-touch); color: var(--fg); text-decoration: none; cursor: pointer; }
  .more-top[aria-current="page"], .more-top[data-in] { font-weight: 500; }
  .more-top[aria-current="page"] span { text-decoration: underline; text-decoration-thickness: 2px; text-underline-offset: 4px; }
  .more-kids { display: grid; margin: 0 0 var(--size-2) var(--size-8); }
  .more-kid { display: flex; align-items: baseline; justify-content: space-between; gap: var(--size-3); min-height: var(--row-touch); padding-top: var(--size-3); color: var(--fg-muted); text-decoration: none; cursor: pointer; }
  .more-kid[aria-current="page"] { color: var(--fg); font-weight: 500; }
  .kn { color: var(--fg-muted); }
</style>
