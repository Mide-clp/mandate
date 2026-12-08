<!-- Rules and Suggestions for a visitor who is not a member of a kept team.
     Signed out, or with a wallet that Solana does not list as a member: one line, "Sign in with a member wallet to keep rules".
     For a member of a Squads that nobody keeps yet, both pages offer a choice of rules to keep.
     Suggestions also lists the team's own proposals from Solana, for every visitor. -->
<script lang="ts">
  import { app } from '$lib/state/app.svelte';
  import { short, every } from '$lib/format';
  import { getMembers, MEMBER_ONLY, type Members } from './one';
  import { FIXED } from './team';
  import ChainProposals from './ChainProposals.svelte';
  import Foot from '$lib/kit/Foot.svelte';

  let { address, place }: { address: string; place: 'rules' | 'suggestions' } = $props();
  const base = $derived(`/check/${encodeURIComponent(address)}`);
  let m = $state<Members | null | undefined>(undefined);
  $effect(() => {
    const a = address;
    const w = app.wallet ?? '';
    m = undefined;
    if (!app.signedIn) return void (m = null);
    getMembers(a, w).then((x) => a === address && (m = x), () => a === address && (m = null));
  });
  const member = $derived(!!m?.you_member);
  const title = $derived(place === 'rules' ? 'Rules' : 'Suggestions');
</script>

{#if m === undefined}
  <p class="wait">Opening the {title.toLowerCase()}…</p>
{:else if member}
  <header class="ph">
    <p class="eyebrow">{title} · <span class="mono">{short(address)}</span></p>
    <h1 class="h1">{place === 'rules' ? 'Mandate checks nothing for this team yet.' : 'Mandate suggests nothing for this team yet.'}</h1>
    <p class="lede">{place === 'rules' ? '' : 'Mandate suggests a change when a rule the team keeps breaks. '}As a member you can choose rules from the check-up for Mandate to check {every(app.mode?.check_minutes)}. You sign a message to keep them; it is not a transaction and moves nothing.</p>
    <p class="act"><a class="btn go" href={`${base}/keep`}>Choose rules to keep</a><a class="btn" href={`${base}/checkup`}>Open the check-up</a></p>
    <p class="fixed-line fx">{FIXED}</p>
  </header>
  {#if place === 'suggestions'}<ChainProposals {address} />{/if}
  <Foot />
{:else}
  <header class="ph">
    <p class="eyebrow">{title} · <span class="mono">{short(address)}</span></p>
    <h1 class="h1">{place === 'rules' ? `${MEMBER_ONLY}.` : 'Sign in with a member wallet to see Mandate’s suggestions.'}</h1>
    <p class="lede">{app.signedIn ? 'The wallet you signed in with is not a member of this Squads.' : 'Rules and suggestions are for the members of this Squads.'} {place === 'rules' ? 'Anyone can read its Overview, Check-up, Treasury research, Members and Activity.' : 'Anyone can read the team’s own proposals in Squads, below.'}</p>
    <p class="act">
      <button class="btn go" onclick={() => app.openSignIn()}>{app.signedIn ? 'Sign in with another wallet' : 'Sign in with your wallet'}</button>
      <a class="btn" href={`${base}/members`}>See its members</a>
    </p>
  </header>
  {#if place === 'suggestions'}<ChainProposals {address} />{/if}
  <Foot />
{/if}

<style>
  .act { margin-top: 20px; display: flex; gap: 10px; flex-wrap: wrap; }
  .fx { margin-top: 18px; }
</style>
