<!--
  Keys: the keyboard shortcuts drawn as keycaps (Guide, section 4). The rows are the shortcut sheet's own list
  (shortcutRows), plus the G chords for every sidebar screen, grouped as the sheet groups them. Each cap is a face on
  an ink base, so it reads as a key with depth; it sinks 3 px under the pointer. While this block is on screen,
  pressing a key on the keyboard sinks every cap with that label (the shortcut itself still runs as usual), so the
  operator can find a key by trying it. Reduced motion: the caps change shade instead of moving.
  Props: rows ({ group, label, keys }[]), groups (order), note (shown under the caps).
  Hooks: [data-component="Keys"], [data-cap={label}], [data-down].
-->
<script lang="ts">
  import { keyParts } from '#lib/nav/kbd';
  import { reveal } from '#lib/motion/reveal';
  import { tilt } from '#lib/motion/pointer';

  type Row = { group: string; label: string; keys: string[] };
  let { rows, groups, note }: { rows: Row[]; groups: { id: string; line: string }[]; note: string } = $props();

  let box = $state<HTMLElement>();
  let down = $state<string | null>(null);
  let seen = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  $effect(() => {
    if (!box || typeof IntersectionObserver === 'undefined') return;
    const io = new IntersectionObserver(([e]) => { seen = e.isIntersecting; });
    io.observe(box);
    return () => io.disconnect();
  });
  const labelOf = (e: KeyboardEvent) => {
    if (e.key === 'Escape') return 'Esc';
    if (e.key === 'Enter') return 'Enter';
    if (e.key === 'Meta' || e.key === 'Control') return null;
    return e.key.length === 1 ? e.key.toUpperCase() : null;
  };
  function press(e: KeyboardEvent) {
    if (!seen || e.repeat) return;
    const t = e.target as HTMLElement | null;
    if (t?.closest('input, textarea, select, [contenteditable="true"]')) return;
    const L = labelOf(e);
    if (!L) return;
    down = L;
    clearTimeout(timer);
    timer = setTimeout(() => (down = null), 260);
  }
  const caps = (k: string) => keyParts(k);
</script>

<svelte:window onkeydown={press} />

<div class="keys" data-component="Keys" bind:this={box}>
  <div class="boards">
    {#each groups as g, gi (g.id)}
      {@const list = rows.filter((r) => r.group === g.id)}
      {#if list.length}
        <section class="board" aria-labelledby={`keys-${gi}`} {@attach reveal(gi)}>
          <div class="face" use:tilt={{ max: 2 }}>
            <header class="bh">
              <h3 id={`keys-${gi}`} class="t-label">{g.id}</h3>
              <p class="t-caption muted">{g.line}</p>
            </header>
            <ul>
              {#each list as r (r.label)}
                <li class="row">
                  <span class="lbl">{r.label}</span>
                  <span class="set">
                    {#each r.keys as k, i (k)}
                      {#if i > 0}<span class="or t-caption">or</span>{/if}
                      <span class="combo"><span class="sr-only">{caps(k).join(' then ')}</span>
                        {#each caps(k) as c, j (j)}
                          {#if j > 0}<span class="then t-caption" aria-hidden="true">then</span>{/if}
                          <kbd class="cap" class:wide={c.length > 2} data-cap={c} data-down={down !== null && (c === down || c.endsWith(down)) ? '' : undefined} aria-hidden="true"><span class="top">{c}</span></kbd>
                        {/each}
                      </span>
                    {/each}
                  </span>
                </li>
              {/each}
            </ul>
          </div>
        </section>
      {/if}
    {/each}
  </div>
  <p class="note t-secondary muted">{note}</p>
</div>

<style>
  .keys { display: grid; gap: var(--size-5); }
  .boards { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 340px), 1fr)); gap: var(--size-6); align-items: start; }
  .board { display: grid; min-width: 0; }
  .face { display: grid; gap: var(--size-3); padding: var(--size-5); border: 1px solid var(--fg); border-radius: var(--radius-md); background: var(--bg-app); box-shadow: 6px 6px 0 var(--card-shadow); }
  .bh { display: grid; gap: 2px; }
  .bh h3 { margin: 0; }
  .muted { color: var(--fg-muted); }
  ul { display: grid; margin: 0; padding: 0; list-style: none; }
  .row { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--size-2) var(--size-4); min-height: 52px; padding: var(--size-2) 0; border-top: 1px solid var(--border-subtle); }
  .lbl { min-width: 0; flex: 1 1 160px; }
  .set, .combo { display: inline-flex; align-items: center; gap: var(--size-2); }
  .or, .then { color: var(--fg-muted); }
  /* The cap: an ink base with the face sitting 4 px above it; the face sinks into the base when pressed. */
  .cap { position: relative; display: inline-grid; min-width: 34px; height: 34px; padding: 0 0 4px; border: 0; background: none; color: var(--fg); font-family: var(--font-mono); font-size: var(--text-secondary); line-height: 1; }
  .cap.wide { min-width: 52px; }
  .cap::before { content: ""; position: absolute; inset: 4px 0 0; border-radius: 7px; background: var(--fg); }
  .top { position: relative; display: grid; place-items: center; padding: 0 var(--size-2); border: 1px solid var(--fg); border-radius: 7px; background: var(--bg-app); }
  @media (hover: hover) { .row:hover .top { translate: 0 3px; } }
  .cap[data-down] .top { translate: 0 3px; background: var(--bg-mark); }
  @media (prefers-reduced-motion: no-preference) {
    .top { transition: translate 120ms var(--ease-enter); }
    .board:global([data-reveal="wait"]) { opacity: 0; }
    .board:global([data-reveal="in"]) { animation: guide-rise 560ms calc(var(--i, 0) * 80ms) var(--ease-studio) both; }
  }
  @media (prefers-reduced-motion: reduce) { .row:hover .top, .cap[data-down] .top { translate: none; } .row:hover .top { background: var(--bg-mark); } }
</style>
