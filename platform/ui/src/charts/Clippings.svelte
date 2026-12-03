<!--
  Clippings: the newest notes since the operator last looked, as up to three newspaper clippings stacked at slight
  angles (Newsprint). Pointing at the card fans them out so each one can be read; an unread note carries a small
  red mark. The text is the note's own sentence, clamped to two lines; the full list is in the pop-out panel.
  Props: items ({ text, unread }[], newest first; at most three are shown).
Shared by platform/ui (decision D23): the quiet line is a prop (quietWord).
-->
<script lang="ts">
  let { items, quietWord = 'Nothing new since you looked.' }: { items: { text: string; unread?: boolean }[]; quietWord?: string } = $props();
  const shown = $derived(items.slice(0, 3).reverse()); // the newest is drawn last, on top
</script>

<div class="pile" data-component="Clippings" style:--n={shown.length}>
  {#each shown as c, i (i)}
    <p class="slip" style:--k={i - (shown.length - 1)} class:unread={c.unread}>{c.text}</p>
  {:else}
    <p class="slip quiet" style:--k={0}>{quietWord}</p>
  {/each}
</div>

<style>
  .pile { position: relative; height: 112px; }
  .slip {
    position: absolute; left: 0; right: 12%; bottom: 0; margin: 0; padding: 10px 12px 10px 14px;
    background: var(--bg-subtle); border: 1px solid var(--border); border-radius: var(--radius-xs);
    font-family: var(--font-micro); font-size: var(--text-micro); line-height: var(--text-micro-lh); color: var(--fg);
    display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden;
    transform-origin: 20% 100%;
    /* --k is 0 for the top (newest) clipping and -1, -2 for the ones under it. */
    translate: calc(var(--k) * -6px) calc(var(--k) * 14px);
    rotate: calc(var(--k) * 2.5deg);
  }
  .slip:last-child { background: var(--bg-app); box-shadow: var(--card-offset, 0px) var(--card-offset, 0px) 0 var(--card-shadow), var(--shadow-card, none); }
  .slip.unread::before { content: ""; position: absolute; left: 5px; top: 13px; width: 4px; height: 4px; border-radius: var(--radius-pill); background: var(--fg-danger); }
  .quiet { color: var(--fg-muted); }
  @media (hover: hover) and (prefers-reduced-motion: no-preference) {
    .slip { transition: translate 260ms var(--ease-studio), rotate 260ms var(--ease-studio); }
    :global(.pop:hover) .slip { translate: calc(var(--k) * 10px) calc(var(--k) * 34px); rotate: calc(var(--k) * -1.5deg); }
  }
</style>
