<!-- The card a coin shows when the person has opened the day's new coins (limit-blocks-new-coins): the coin's logo,
     name and short address, which limit and how many, when it opens again in their own time, and the next step:
     Add to my list signed in (a coin on the list is theirs, so it opens), Sign in signed out. Nothing else about the
     coin. The same card on the coin page, the open page and anywhere a new coin is refused. -->
<script lang="ts">
  import { ApiError } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import { short } from '$lib/format';
  import { addToList } from '$lib/list';
  import type { Limit } from '$lib/limits';
  import Resets from './Resets.svelte';

  export type LimitCoin = { mint?: string | null; symbol?: string | null; name?: string | null; image?: string | null };
  let { limit, coin = null, q = '', onAdded }: { limit: Limit; coin?: LimitCoin | null; q?: string; onAdded?: () => void } = $props();

  const long = $derived(q.length > 20);
  const named = $derived(coin?.name || coin?.symbol || (long ? '' : q.toUpperCase().replace(/^\$/, '')));
  const addr = $derived(coin?.mint || (long ? q : ''));
  const img = $derived(coin?.image && /^https:\/\//.test(coin.image) ? coin.image : '');
  let adding = $state(false);
  let said = $state('');
  async function add() {
    if (adding) return;
    adding = true;
    said = '';
    try {
      await addToList(coin?.mint || q);
      onAdded?.();
    } catch (e) {
      said = e instanceof ApiError && e.sentence ? e.sentence : 'Mandate could not add it just now. Try again in a minute.';
    }
    adding = false;
  }
</script>

<section class="limit" aria-labelledby="h-limit">
  <div class="who">
    {#if img}<img src={img} alt="" width="48" height="48" />{:else}<span class="logo" aria-hidden="true">{(named || '?').slice(0, 1)}</span>{/if}
    <div><h1 class="h1" id="h-limit">{named || 'Unnamed coin'}{#if coin?.symbol && coin.name && coin.symbol !== coin.name}<span class="sym">{coin.symbol}</span>{/if}</h1>{#if addr}<p class="mono faint">{short(addr)}</p>{/if}</div>
  </div>
  <p class="lede">{limit.of ? `You have opened ${limit.of.toLocaleString('en-US')} new coins today, the most for a day.` : 'You have opened as many new coins today as a day allows.'} {named || 'This coin'} is new to you. It opens for you from <Resets at={limit.resets_at} />.</p>
  {#if app.signedIn}
    <p class="act"><button class="btn go" disabled={adding} onclick={add}>{adding ? 'Adding…' : 'Add to my list'}</button></p>
    <p class="note">A coin on your list is yours, so it opens whatever the limit.</p>
    {#if said}<p class="err" role="alert">{said}</p>{/if}
  {:else}
    <p class="act"><button class="btn go" onclick={() => app.openSignIn()}>Sign in for more each day</button></p>
    <p class="note">Coins you opened before still open.</p>
  {/if}
</section>

<style>
  .limit { max-width: 640px; margin: 24px 0 40px; }
  .who { display: flex; gap: 16px; align-items: center; margin-bottom: 18px; }
  .who .h1 { overflow-wrap: anywhere; }
  img, .logo { width: 48px; height: 48px; border-radius: 50%; flex: none; }
  .logo { display: grid; place-items: center; background: var(--sunk); color: var(--ink-2); font: 600 20px var(--serif); }
  .sym { font: 500 15px var(--sans); color: var(--ink-3); margin-left: 10px; letter-spacing: 0.04em; }
  .lede { margin-top: 0; }
  .act { margin-top: 20px; }
  .err { color: var(--red); margin-top: 8px; }
</style>
