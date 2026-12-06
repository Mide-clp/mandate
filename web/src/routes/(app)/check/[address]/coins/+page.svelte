<!-- Treasury research: the holdings page, for a Squads treasury. Every coin the treasury holds that is worth
     researching, with its note and conditions; each row opens the one shared coin page. Read by the Squads
     address (GET /api/squads/{address}/coins); for a kept team a coin tied to a broken rule or a waiting proposal
     comes first. -->
<script lang="ts">
  import { page } from '$app/state';
  import { app } from '$lib/state/app.svelte';
  import { looksLikeAddress } from '$lib/checkup';
  import { whatIs } from '$lib/lookup';
  import { FIXED, teamAt } from '$lib/squads/team';
  import { kept } from '$lib/squads/kept.svelte';
  import { short } from '$lib/format';
  import WalletPage from '$lib/kit/WalletPage.svelte';
  import TeamBar from '$lib/squads/TeamBar.svelte';
  import Foot from '$lib/kit/Foot.svelte';

  const address = $derived((page.params.address ?? '').trim());
  const base = $derived(`/check/${encodeURIComponent(address)}`);
  let vault = $state('');
  let squads = $state('');
  let name = $state('');
  let st = $state<'opening' | 'slow' | 'ready' | 'none' | 'failed'>('opening');
  let turn = $state(0);
  $effect(() => {
    const a = address;
    void app.wallet;
    void turn;
    st = 'opening';
    vault = '';
    const slow = setTimeout(() => st === 'opening' && (st = 'slow'), 3000);
    (async () => {
      if (!looksLikeAddress(a)) return void (st = 'none');
      const t = await teamAt(a).catch(() => null);
      if (a !== address) return;
      if (t) {
        vault = t.treasury.vault;
        squads = t.treasury.multisig;
        name = t.name;
        return void (st = 'ready');
      }
      // not a member's team: Mandate says what the address is; a Squads has a treasury to read
      const r = await whatIs(a);
      if (a !== address) return;
      if (!r) return void (st = 'failed');
      if (r.kind !== 'squads') return void (st = 'none');
      vault = a;
      squads = a;
      name = '';
      st = 'ready';
    })().catch(() => a === address && (st = 'failed')).finally(() => clearTimeout(slow));
    return () => clearTimeout(slow);
  });
  const isKept = $derived(kept.of(address));
</script>

<svelte:head><title>Treasury research{name ? ` of ${name}` : ''} · Mandate</title><meta name="robots" content="noindex, nofollow" /></svelte:head>

{#if st === 'ready' && vault}
  {#if isKept === false}<TeamBar address={squads || address} kept={false} cur="coins" />{/if}
  <WalletPage address={vault} treasury={name || 'this Squads'} squads={squads || address} />
  {#if isKept}
    <section class="sec">
      <header><h2 class="h2">When a coin's condition breaks</h2></header>
      <p class="prose">Mandate says so here and under Now. A proposal comes from a broken rule of the team: when the rules allow it, Mandate works out a fix and proposes it in Squads. {FIXED}</p>
    </section>
  {/if}
{:else if st === 'opening' || st === 'slow'}
  <header class="ph" aria-busy="true"><p class="eyebrow">Treasury research · <span class="mono">{short(address)}</span></p><h1 class="h1"><span class="skel h" aria-hidden="true"></span><span class="vh">Opening the treasury</span></h1><p class="lede say" role="status">{st === 'slow' ? 'Reading this treasury from Solana…' : ''}</p></header>
  <div class="skrows" aria-hidden="true">{#each [0, 1, 2, 3] as i (i)}<div><span class="skel" style="width:{[18, 24, 15, 21][i]}%"></span><span class="skel" style="width:{[42, 35, 48, 30][i]}%"></span></div>{/each}</div>
{:else}
  <header class="ph">
    <p class="eyebrow"><a href="/check?all=1">Squads</a> · Treasury research · <span class="mono">{short(address)}</span></p>
    {#if st === 'none'}
      <h1 class="h1">There is no Squads treasury at this address.</h1>
      <p class="lede">Treasury research is for a Squads. For a wallet, enter its address under Your coins.</p>
      <p class="act"><a class="btn" href={base}>Open the check-up</a><a class="btn" href="/check?all=1">Check another address</a></p>
    {:else}
      <h1 class="h1">Mandate could not read this treasury just now.</h1>
      <p class="lede">Nothing was changed.</p>
      <p class="act"><button class="btn go" onclick={() => turn++}>Try again</button><a class="btn" href={base}>Open the check-up</a></p>
    {/if}
  </header>
  <Foot />
{/if}

<style>
  .say { min-height: 1.5em; }
  .act { margin-top: 20px; display: flex; gap: 10px; flex-wrap: wrap; }
</style>
