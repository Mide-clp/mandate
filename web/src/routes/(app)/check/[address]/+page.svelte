<!-- A Squads address. A team Mandate already checks, opened by one of its members, is the watching view: the fix
     waiting for signatures, the rules and what happened. Anything else is the check-up, which anyone can read. -->
<script lang="ts">
  import { page } from '$app/state';
  import { app } from '$lib/state/app.svelte';
  import { whatIs } from '$lib/lookup';
  import { getPolicy, teamAt, type TeamAt } from '$lib/squads/team';
  import type { Policy } from '$lib/types';
  import Checkup from '$lib/squads/Checkup.svelte';
  import Watching from '$lib/squads/Watching.svelte';

  const address = $derived((page.params.address ?? '').trim());
  let found = $state<{ address: string; team: TeamAt | null; policy: Policy | null } | null>(null);
  $effect(() => {
    const a = address;
    void app.wallet;
    void app.me?.teams?.length;
    found = null;
    // a vault's address waits for the layout to move the link to its Squads' address, so no check-up starts twice
    whatIs(a)
      .catch(() => null)
      .then((r) => (r?.kind === 'squads' && r.id && r.id !== a ? new Promise<never>(() => {}) : teamAt(a)))
      .then(async (t) => ({ address: a, team: t, policy: t ? await getPolicy(t.id).catch(() => null) : null }))
      .then((f) => a === address && (found = f), () => a === address && (found = { address: a, team: null, policy: null }));
  });
</script>

{#if !found || found.address !== address}
  <p class="wait">Opening this Squads…</p>
{:else if found.team && found.policy?.lines.length}
  <Watching team={found.team} policy={found.policy} />
{:else}
  <Checkup {address} />
{/if}
