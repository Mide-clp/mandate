<!--
  CaseChips: the Home stage on a phone (docs/design/wireframes/home.md section 4; TODO item 9). The queue as one strip
  of coin chips above the case, the strongest first: each chip the name and its evidence score, an ink dot when it
  is unread. The chosen chip turns solid ink and settles with a small pop; the strip scrolls sideways inside
  itself and keeps the chosen chip in view. Left and Right move between chips (one tab stop, roving); a chip press or
  a swipe across the case (onstep from the page) turns the case. Chips deal in one by one on arrival (nav-unfold);
  reduced motion shows them at once.
  A chip whose verb is in flight goes muted (data-deciding) at once; a verb that failed prints its reason under the strip.
  Props: rows (Decision[]), selected (kind:id key), onpick(row, dir), unread(row), deciding (kind:id in flight),
  errors (reason per kind:id).
  Hooks: [data-component="CaseChips"], [data-rows] on the strip, [data-row] on each chip (kind:id), aria-pressed on the
  chosen one, [data-error-for] on a failure line.
-->
<script lang="ts">
  import type { Decision } from '#lib/api';
  let { rows, selected, onpick, unread, deciding = null, errors = {} }: { rows: Decision[]; selected: string | null; onpick: (row: Decision, dir: number) => void; unread?: (r: Decision) => boolean; deciding?: string | null; errors?: Record<string, string> } = $props();
  const keyOf = (r: Decision) => `${r.kind}:${r.entity_id}`;
  const at = $derived(Math.max(0, rows.findIndex((r) => keyOf(r) === selected)));
  let strip = $state<HTMLElement>();

  $effect(() => {
    void at; void rows.length;
    const b = strip?.querySelectorAll<HTMLElement>('button[data-row]')[at];
    if (!b) return;
    b.scrollIntoView?.({ block: 'nearest', inline: 'center', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
  });
  function key(e: KeyboardEvent, i: number) {
    const d = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
    if (!d) return;
    e.preventDefault();
    const j = Math.max(0, Math.min(rows.length - 1, i + d));
    if (j === i) return;
    onpick(rows[j], d);
    strip?.querySelectorAll<HTMLElement>('button[data-row]')[j]?.focus();
  }
  const name = (r: Decision) => r.label ?? r.title ?? r.entity_id;
</script>

<div class="chips" role="group" aria-label="Waiting on you, strongest evidence first" data-component="CaseChips" data-rows bind:this={strip}>
  {#each rows as r, i (keyOf(r))}
    <button type="button" class="chip" data-row={keyOf(r)} data-deciding={deciding === keyOf(r) ? 'true' : undefined} aria-pressed={i === at} tabindex={i === at ? 0 : -1} style:--i={i}
      onclick={() => onpick(r, i >= at ? 1 : -1)} onkeydown={(e) => key(e, i)}>
      {#if unread?.(r)}<span class="dot" aria-hidden="true"></span><span class="sr-only">Unread: </span>{/if}
      <span class="nm">{name(r)}</span>
      {#if typeof r.score === 'number'}<span class="t-data sc">{Math.round(r.score)}</span>{/if}
    </button>
  {/each}
</div>
{#each rows.filter((r) => errors[keyOf(r)]) as r (keyOf(r))}
  <p class="error t-caption" role="status" data-error-for={keyOf(r)}>{name(r)}: {errors[keyOf(r)]}</p>
{/each}

<style>
  .chips { position: relative; display: flex; gap: var(--size-2); margin: 0 calc(var(--space-gutter) * -1); padding: var(--size-1) var(--space-gutter) var(--size-3); overflow-x: auto; scrollbar-width: none; scroll-padding: 0 var(--space-gutter); }
  .chips::-webkit-scrollbar { display: none; }
  .chip { position: relative; z-index: 1; display: inline-flex; align-items: center; gap: var(--size-2); flex: none; min-height: var(--row-touch); padding: 0 var(--size-4); border: 1px solid var(--border); border-radius: var(--radius-pill); color: var(--fg); white-space: nowrap; cursor: pointer; }
  .chip[aria-pressed="true"] { border-color: var(--fg); background: var(--fg); color: var(--bg-app); }
  .nm { font-weight: 500; }
  .chip[data-deciding="true"] { color: var(--fg-muted); }
  .chip[data-deciding="true"][aria-pressed="true"] { color: var(--bg-app); opacity: 0.6; }
  .error { margin: 0 0 var(--size-2); color: var(--fg-danger); }
  .sc { color: var(--fg-muted); }
  .chip[aria-pressed="true"] .sc { color: inherit; opacity: 0.8; }
  .dot { width: 6px; height: 6px; border-radius: var(--radius-pill); background: currentColor; }
  @media (prefers-reduced-motion: no-preference) {
    .chip[aria-pressed="true"] { animation: nav-fly var(--motion-base) var(--ease-spring) both; }
    .chip { animation: nav-unfold var(--motion-fill) var(--ease-enter) both; animation-delay: calc(var(--i) * 40ms); }
    .chip:active { scale: 0.96; }
  }
</style>
