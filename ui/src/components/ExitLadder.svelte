<!-- copy-lint-ignore-file: a trading desk part (paper trades, AI cost) that no Long Tail app renders yet. -->
<!--
  ExitLadder: shows prices as rungs against a reference (for example, an exit plan).
  There is one rung for each price, with the highest at the top.
  Each rung has its label, its price, an optional note (how much to sell) and the distance from the price now.
  The price now is an ink marker between the two rungs around it.
  A reached rung gets a tick in the up colour, with its word.
  Read-only use: a desk shows the price path after entry (5 m, 15 m, 1 h, 4 h, 24 h), with the entry as the reference.
  With onsave, the operator can edit the plan: label, price and share for each rung, add, remove, Save or Cancel.
  It is a plan only. It does not sell anything.
  The rungs step in from the top on first view. Reduced motion: they show at once.
  Props: rungs ({ label, price, sell? }[]), now (price now or null), ref ({ label, price }: the reference line below
  the ladder, for example the average cost or the entry), format (price words), name (what the ladder is for, for labels),
  reachedWord, foot (the line below the ladder), onsave(rungs) (returns a promise; omit it for read-only).
  Hooks: [data-ladder], [data-rung].
-->
<script lang="ts" module>
  export type Rung = { label: string; price: number; sell?: string };
</script>

<script lang="ts">
  import { tick } from 'svelte';
  import Button from './Button.svelte';
  import Glyph from './Glyph.svelte';
  import { reveal } from '../motion/reveal';

  let { rungs: given, now, ref, format = (v: number) => String(v), name = 'this position', reachedWord = 'Reached', foot, onsave }: {
    rungs: Rung[] | null; now: number | null; ref?: { label: string; price: number } | null; format?: (v: number) => string; name?: string;
    reachedWord?: string; foot?: string; onsave?: (r: Rung[]) => Promise<unknown>;
  } = $props();
  const id = $props.id();
  const price = (v: number | null) => (v === null || !Number.isFinite(v) ? 'n/a' : format(v));
  const pct = (x: number) => `${x > 0 ? '+' : ''}${x.toFixed(Math.abs(x) < 10 ? 1 : 0)} %`;
  const rungs = $derived([...(given ?? [])].sort((a, b) => b.price - a.price));
  // The position of the price now: the index of the first rung below it. Rungs go from highest to lowest.
  const nowAt = $derived(now === null ? -1 : rungs.findIndex((r) => r.price <= now));

  let editing = $state(false);
  let draft = $state<{ label: string; price: string; sell: string }[]>([]);
  let saving = $state(false);
  let error = $state('');
  async function edit() {
    draft = rungs.length ? [...rungs].reverse().map((r) => ({ label: r.label, price: String(r.price), sell: r.sell ?? '' })) : [{ label: 'First exit', price: '', sell: '25%' }];
    editing = true; error = '';
    await tick();
    document.getElementById(`${id}-l0`)?.focus();
  }
  async function add() { draft = [...draft, { label: `Exit ${draft.length + 1}`, price: '', sell: '' }]; await tick(); document.getElementById(`${id}-l${draft.length - 1}`)?.focus(); }
  function drop(i: number) { draft = draft.filter((_, j) => j !== i); }
  async function save() {
    const clean = draft.filter((r) => r.label.trim() || r.price.trim() || r.sell.trim()).map((r) => ({ label: r.label.trim() || 'Exit', price: Number(r.price.replace(/[$,\s]/g, '')), sell: r.sell.trim() }));
    if (clean.some((r) => !Number.isFinite(r.price) || r.price <= 0)) { error = 'Every level needs a price above zero.'; return; }
    saving = true; error = '';
    try { await onsave?.(clean); editing = false; } catch (e) { error = `Could not save the plan: ${(e as Error).message}.`; } finally { saving = false; }
  }
  const away = (p: number) => (now ? ((p - now) / now) * 100 : null);
</script>

<div class="ladder" data-ladder data-component="ExitLadder">
  {#if editing}
    <div class="edit" role="group" aria-label={`Exit plan for ${name}`}>
      <div class="erow head t-label" aria-hidden="true"><span>Label</span><span>Price</span><span>Sell</span><span></span></div>
      {#each draft as r, i (i)}
        <div class="erow" data-rung-edit={i}>
          <input id={`${id}-l${i}`} class="inp" type="text" bind:value={r.label} aria-label={`Level ${i + 1} label`} maxlength="40" />
          <input class="inp num" type="text" inputmode="decimal" bind:value={r.price} aria-label={`Level ${i + 1} price`} placeholder="0.00" />
          <input class="inp num" type="text" bind:value={r.sell} aria-label={`Level ${i + 1} share to sell`} placeholder="25%" maxlength="12" />
          <Button variant="ghost" size="sm" glyph="x" iconOnly aria-label={`Remove level ${i + 1}`} onclick={() => drop(i)}>Remove</Button>
        </div>
      {/each}
      {#if error}<p class="t-caption err" role="alert">{error}</p>{/if}
      <div class="acts">
        <Button variant="neutral" size="sm" glyph="plus" onclick={add}>Add a level</Button>
        <Button variant="primary" size="sm" pending={saving} pendingLabel="Saving..." onclick={save}>Save the plan</Button>
        <Button variant="link" size="sm" onclick={() => { editing = false; error = ''; }}>Cancel</Button>
      </div>
    </div>
  {:else}
    {#if rungs.length}
      <ol class="rungs" {@attach reveal(0)}>
        {#each rungs as r, i (r.label + r.price)}
          {@const hit = now !== null && now >= r.price}
          {@const a = away(r.price)}
          {#if i === nowAt}<li class="now" style:--i={i}><span class="t-label">Now</span><span class="t-data">{price(now)}</span></li>{/if}
          <li class="rung" class:hit data-rung={r.label} style:--i={i}>
            <span class="lbl">{#if hit}<Glyph name="check" label="reached" />{/if}{r.label}</span>
            <span class="t-data">{price(r.price)}</span>
            {#if r.sell !== undefined}<span class="t-data sell">sell {r.sell || 'n/a'}</span>{/if}
            <span class="t-caption away">{hit ? reachedWord : a === null ? 'n/a' : `${pct(a)} away`}</span>
          </li>
        {/each}
        {#if nowAt === -1 && now !== null}<li class="now" style:--i={rungs.length}><span class="t-label">Now</span><span class="t-data">{price(now)}</span></li>{/if}
      </ol>
      {#if ref || foot}<p class="t-caption muted">{#if ref}{ref.label} {price(ref.price)}.{/if} {foot ?? ''}</p>{/if}
    {:else}
      <p class="t-secondary muted">{foot ?? `No exit plan for ${name} yet.`}</p>
    {/if}
    {#if onsave}<div class="acts"><Button variant="neutral" size="sm" glyph={rungs.length ? 'text' : 'plus'} onclick={edit}>{rungs.length ? 'Edit the plan' : 'Draft an exit plan'}</Button></div>{/if}
  {/if}
</div>

<style>
  .ladder { display: grid; gap: var(--size-3); min-width: 0; }
  .muted { color: var(--fg-muted); }
  .err { color: var(--fg-danger); margin: 0; }
  p { margin: 0; }
  .rungs { margin: 0; padding: 0 0 0 var(--size-4); list-style: none; border-left: 2px solid var(--rule-color, var(--border-subtle)); display: grid; }
  .rung, .now { position: relative; display: grid; grid-template-columns: minmax(0, 1fr) auto; column-gap: var(--size-3); row-gap: 2px; padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  .rung::before { content: ""; position: absolute; left: calc(-1 * var(--size-4) - 6px); top: calc(var(--size-2) + 6px); width: 10px; height: 2px; background: var(--fg); }
  .lbl { display: inline-flex; align-items: center; gap: 4px; font-weight: 500; min-width: 0; overflow-wrap: anywhere; }
  .sell, .away { color: var(--fg-muted); }
  .away { text-align: right; }
  .hit .lbl, .hit .away { color: var(--fg-success); }
  .now { grid-template-columns: auto auto; justify-content: start; gap: var(--size-2); align-items: baseline; padding: 6px var(--size-2); margin-left: calc(-1 * var(--size-4) - 1px); background: var(--fg); color: var(--bg-app); border-bottom: 0; border-radius: 0 var(--radius-md) var(--radius-md) 0; }
  .edit { display: grid; gap: var(--size-2); }
  .erow { display: grid; grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr) minmax(0, 0.8fr) auto; gap: var(--size-2); align-items: center; }
  .head { color: var(--fg-muted); }
  .inp { width: 100%; min-width: 0; height: var(--size-8); padding: 0; border: 0; border-bottom: 1px solid var(--border); background: transparent; color: var(--fg); font: inherit; outline: none; border-radius: 0; }
  .num { font-family: var(--font-figure); font-size: var(--text-secondary); }
  .inp:focus-visible { border-bottom: 2px solid var(--fg); outline: 2px solid var(--ring); outline-offset: 2px; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--size-2); align-items: center; }
  @media (prefers-reduced-motion: no-preference) {
    .rungs:global([data-reveal="in"]) > li { animation: rung-in 360ms calc(var(--i, 0) * 50ms) var(--ease-studio) backwards; }
  }
  @keyframes -global-rung-in { from { opacity: 0; translate: -8px 0; } }
  @media (width < 1024px) { .inp { height: var(--row-touch); } }
</style>
