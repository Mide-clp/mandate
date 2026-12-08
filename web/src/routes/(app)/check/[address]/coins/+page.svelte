<!-- Treasury research: the holdings page for a Squads treasury (GET /api/squads/{address}/coins).
     It shows each coin of the treasury with enough value for research, with its note and conditions.
     Each row opens the shared coin page.
     For a kept team, a coin with a broken rule or an open suggestion comes first. -->
<script lang="ts">
  import { page } from '$app/state';
  import { app } from '$lib/state/app.svelte';
  import { looksLikeAddress } from '$lib/checkup';
  import { squadsOf } from '$lib/lookup';
  import { teamAt } from '$lib/squads/team';
  import { short } from '$lib/format';
  import WalletPage from '$lib/kit/WalletPage.svelte';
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
      // Not a member's team: its members say if it is a Squads. That spends no lookup.
      const id = await squadsOf(a);
      if (a !== address) return;
      if (id === undefined) return void (st = 'failed');
      if (id === null) return void (st = 'none');
      vault = id;
      squads = id;
      name = '';
      st = 'ready';
    })().catch(() => a === address && (st = 'failed')).finally(() => clearTimeout(slow));
    return () => clearTimeout(slow);
  });
</script>

<svelte:head><title>Treasury research{name ? ` of ${name}` : ''} · Mandate</title><meta name="robots" content="noindex, nofollow" /></svelte:head>

{#if st === 'ready' && vault}
  <!-- For every visitor, the team's address is at the top of the page. The page reads the coins by this address. -->
  <WalletPage address={squads || address} treasury={name || 'this Squads'} squads={squads || address} />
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
