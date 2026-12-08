<!-- Your pattern shows only on the signed-in wallet's own page.
     It shows the exit that would have made the most on your trades of the last 6 months, and how sure that is.
     It also shows the coins you hold that meet it now, each with a sale to sign. -->
<script lang="ts">
  import { getPattern, type Pattern, type Hit } from '$lib/pattern';
  import { ddt } from '$lib/desk';
  import SaleSheet from './SaleSheet.svelte';

  let { address }: { address: string } = $props();
  let p = $state<Pattern | null>(null);
  let failed = $state(false);
  let open = $state<Hit | null>(null);
  let timer: ReturnType<typeof setTimeout> | undefined;

  function load(a: string, fresh: boolean) {
    getPattern(a, fresh).then(
      (x) => {
        if (a !== address) return;
        p = x;
        failed = false;
        // The read of the trades takes a few minutes. The pattern then shows without a reload.
        if (x.state === 'reading') timer = setTimeout(() => load(a, true), 20000);
      },
      () => { if (a === address) failed = true; }
    );
  }
  $effect(() => {
    const a = address;
    p = null;
    load(a, false);
    return () => clearTimeout(timer);
  });
  const dates = $derived(p?.from && p?.to ? `${new Date(p.from).toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })} to ${new Date(p.to).toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })}` : '');
</script>

{#if p && p.state !== 'sign_in'}
  <section class="sec pat" id="pattern" aria-labelledby="pat-h">
    <header><h2 class="h2" id="pat-h">Your pattern</h2>{#if p.found_at && p.state !== 'reading'}<span class="by">Found {ddt(p.found_at)}</span>{/if}</header>
    <p class="lead" class:wait={p.state === 'reading'} role={p.state === 'reading' ? 'status' : undefined}>{p.sentence}</p>
    {#if p.state === 'ready' && p.sure_line}<p class="sure">{p.sure_line}</p>{/if}
    {#if p.sub}<p class="faint">{p.sub}</p>{/if}
    {#if p.state === 'ready'}
      {#if p.others?.length}
        <details class="others"><summary>The next best ways of selling{dates ? `, on your buys from ${dates}` : ''}</summary>
          <ul>{#each p.others as o (o.key)}<li><span>{o.words[0].toUpperCase() + o.words.slice(1)}</span><b>{o.say}</b></li>{/each}</ul>
        </details>
      {/if}
      {#if p.hits.length}
        <div class="hits">
          {#each p.hits as h (h.mint)}
            <div class="hit">
              <span><b>{h.heading}</b><small>{h.line}</small></span>
              <button class="btn go" onclick={() => (open = h)}>Prepare the sale</button>
            </div>
          {/each}
        </div>
      {:else}
        <p class="faint">None of the coins you hold meets your pattern now. When one does, or a condition on one breaks, Mandate prepares the sale here for you to sign.</p>
      {/if}
      <p class="note">This is what would have happened on your past trades. It does not promise the same next time. Mandate prepares the change; you approve it in your own wallet.</p>
    {/if}
  </section>
{:else if failed}
  <section class="sec pat" id="pattern"><header><h2 class="h2">Your pattern</h2></header><p class="faint">Mandate could not open your pattern just now. Try again in a minute.</p></section>
{/if}
{#if open}<SaleSheet mint={open.mint} heading={open.heading} onclose={() => (open = null)} />{/if}

<style>
  .pat { margin-top: 28px; }
  .pat .lead { font: 400 19px/1.45 var(--serif); padding: 14px 0 4px; max-width: 70ch; }
  .pat .lead.wait { font: 400 16px/1.5 var(--sans); color: var(--ink-2); }
  .pat .sure { color: var(--ink-2); font-size: 15px; }
  .pat .faint { color: var(--ink-2); font-size: 14.5px; margin-top: 8px; max-width: 86ch; }
  .others { margin-top: 12px; }
  .others summary { cursor: pointer; color: var(--ink-2); font-size: 14.5px; }
  .others ul { list-style: none; padding: 0; margin: 8px 0 0; }
  .others li { display: flex; justify-content: space-between; gap: 16px; padding: 8px 0; border-bottom: 1px solid var(--rule); max-width: 640px; }
  .hits { margin-top: 14px; }
  .hit { display: flex; gap: 16px; align-items: center; justify-content: space-between; flex-wrap: wrap; padding: 12px 0; border-top: 1px solid var(--rule); }
  .hit:last-child { border-bottom: 1px solid var(--rule); }
  .hit small { display: block; color: var(--ink-2); font-size: 14px; }
</style>
