<!-- Keeping a check-up as rules. A member of the Squads chooses the rules and their limits, each shown with where it
     stands at the check-up, and says what happens when one breaks. Nothing here moves money or changes the Squads. -->
<script lang="ts">
  import { untrack } from 'svelte';
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { ApiError, api, send, teamPath } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import { every, firstCheck, short } from '$lib/format';
  import { getWatch, saveWatch, stateAt, type Watch, type WatchRule } from '$lib/watch';
  import { FIXED, forgetTeams, keptCheckup } from '$lib/squads/team';
  import Mark from '$lib/kit/Mark.svelte';
  import Icon from '$lib/kit/Icon.svelte';
  import Foot from '$lib/kit/Foot.svelte';

  const address = $derived((page.params.address ?? '').trim());
  const back = $derived(`/check/${encodeURIComponent(address)}`);
  const hourly = $derived(every(app.mode?.check_minutes));

  let w = $state<Watch | null>(null);
  let err = $state('');
  let loading = $state(true);
  let keepOn = $state<Record<string, boolean>>({});
  let box = $state<Record<string, string>>({});
  let propose = $state(true);
  let saving = $state(false);
  let saveErr = $state('');

  async function load() {
    loading = true;
    err = '';
    try {
      const r = await getWatch(address, { checkup: keptCheckup(address) });
      if (r.kind === 'wallet') return void goto(`/wallet/${encodeURIComponent(r.address ?? address)}`, { replaceState: true });
      // a Squads that already has rules is the team's own page
      if (r.team?.has_rules) return void goto(`/check/${encodeURIComponent(r.address ?? address)}`, { replaceState: true });
      w = r;
      for (const x of r.rules) {
        if (!(x.id in keepOn)) keepOn[x.id] = x.on;
        if (!(x.id in box)) box[x.id] = String(x.input.value);
      }
      return r;
    } catch (e) {
      err = e instanceof ApiError ? e.sentence : 'Nothing was saved. Try again in a minute.';
    } finally {
      loading = false;
    }
  }
  $effect(() => {
    void address;
    void app.wallet;
    untrack(load);
  });

  function signIn() {
    app.openSignIn('choose', {
      chooseSay: `Choose a wallet that is a member of Squads ${short(address)}.`,
      onSigned: async () => {
        await load();
        return null;
      }
    });
  }

  const limitOf = (r: WatchRule): number | null => {
    if (!r.input.editable) return r.limit;
    const v = Number(box[r.id]);
    if (!Number.isFinite(v) || !box[r.id]?.trim() || v < r.input.min || v > r.input.max) return null;
    return v;
  };
  const coreLimit = (r: WatchRule) => {
    const v = limitOf(r);
    return v == null ? null : r.input.editable ? v / r.input.scale : v;
  };
  const stateNow = (r: WatchRule) => {
    const v = coreLimit(r);
    return v == null ? r.state : stateAt(r, v);
  };
  const rules = $derived(w?.rules ?? []);
  const kept = $derived(rules.filter((r) => keepOn[r.id]));
  const bad = $derived(kept.filter((r) => limitOf(r) == null));
  const member = $derived(w?.kind === 'squads' && w.signed_in && w.member === true);
  const head = $derived(!kept.length ? 'Choose at least one rule to keep.' : kept.length === 1 ? `Keep this rule, checked ${hourly}.` : `Keep these ${kept.length} rules, checked ${hourly}.`);
  const unit = (r: WatchRule) => (r.input.suffix === '%' ? '%' : ' ' + r.input.suffix);

  async function save() {
    if (!w || !kept.length || bad.length) return;
    saving = true;
    saveErr = '';
    try {
      const done = await saveWatch(w.address ?? address, { checkup: keptCheckup(address) }, kept.map((r) => ({ id: r.id, limit: limitOf(r)! })));
      // "Only tell us here": proposing is switched off for the team, with the same switch its rules page shows
      if (!propose) await api(teamPath(done.team.id, 'controls/propose'), send('PUT', { paused: true })).catch(() => {});
      forgetTeams();
      await app.refresh();
      goto(`/check/${encodeURIComponent(w.address ?? address)}`);
    } catch (e) {
      saveErr = e instanceof ApiError ? e.sentence : 'The rules were not saved. Try again.';
    } finally {
      saving = false;
    }
  }
</script>

<svelte:head><title>Keep it checked · Mandate</title><meta name="robots" content="noindex, nofollow" /></svelte:head>

{#snippet eyebrow()}<p class="eyebrow"><a href={back}>Squads check-up</a> · <span class="mono">{short(address)}</span> · keep it checked</p>{/snippet}

{#if loading && !w}
  <p class="wait">Opening…</p>
{:else if err || !w}
  <header class="ph">{@render eyebrow()}<h1 class="h1">Mandate could not open this just now.</h1><p class="lede">{err}</p><p class="acts"><button class="btn go" onclick={load}>Try again</button><a class="btn" href={back}>Back to the check-up</a></p></header>
  <Foot />
{:else if !w.signed_in}
  <header class="ph">
    {@render eyebrow()}
    <h1 class="h1">A member of this Squads signs in to keep its rules.</h1>
    <p class="lede">Mandate asks Solana who the members of this Squads are. Signing in is a message signed with your wallet. It is not a transaction and moves nothing.</p>
    <p class="acts"><button class="btn go lg" onclick={signIn}>Sign in with your wallet</button><a class="btn lg" href={back}>Not now</a></p>
    <p class="fixed-line fl">{FIXED}</p>
  </header>
  <Foot />
{:else if w.kind === 'none'}
  <header class="ph">{@render eyebrow()}<h1 class="h1">Solana has no Squads at this address.</h1><p class="lede">Rules are kept for a Squads. Check that all of the address was copied from the Squads app, under Settings.</p><p class="acts"><a class="btn go" href="/check">Check another address</a></p></header>
  <Foot />
{:else if !member}
  <header class="ph">
    {@render eyebrow()}
    <h1 class="h1">This wallet is not a member of this Squads.</h1>
    <p class="lede">You are signed in as <span class="mono">{w.wallet_short ?? short(app.wallet)}</span>.{#if w.members} Solana lists {w.members} {w.members === 1 ? 'member' : 'members'} of this Squads, and this wallet is not one of them.{/if} Only a member can keep the check-up as rules. Anyone can read the check-up.</p>
    <p class="acts"><a class="btn go" href={back}>Back to the check-up</a></p>
  </header>
  <Foot />
{:else}
  <header class="ph">
    {@render eyebrow()}
    <h1 class="h1">{head}</h1>
    <p class="lede">The limits start from the check-up and common practice. Change any of them now or later. Nothing here moves money or changes your Squads.</p>
  </header>
  {#if !w.checkup}<p class="err" role="status"><b>There is no check-up of this Squads from the last day.</b> The rules start from one. <a href={back}>Run the check-up</a>, then come back.</p>{/if}
  <section class="sec">
    <header><h2 class="h2">The rules Mandate will check</h2><span class="by">A rule breaks after 3 checks in a row outside its limit</span></header>
    <ul class="rows keep">
      {#each rules as r (r.id)}
        {@const s = stateNow(r)}
        <li>
          <label><input type="checkbox" bind:checked={keepOn[r.id]} aria-label="Keep this rule" /></label>
          <span class="r">
            {#if r.input.editable}{r.before}<input class="num" bind:value={box[r.id]} inputmode="decimal" aria-label={`Limit: ${r.name}`} aria-invalid={keepOn[r.id] && limitOf(r) == null ? 'true' : undefined} disabled={!keepOn[r.id]} />{unit(r)}{r.after}
            {:else}{r.before}{/if}
            <small>{#if keepOn[r.id] && limitOf(r) == null}The limit is from {r.input.min} to {r.input.max}{unit(r)}.{:else if r.now_words}Now: {r.now_words}{s === 'out' ? '. This rule starts outside its limit.' : ''}{:else if r.why}{r.why}{/if}</small>
          </span>
          {#if s === 'holds'}<Mark st="holds" word="Within limit now" />
          {:else if s === 'out'}<Mark st="out" word="Outside its limit now" />
          {:else if s === 'unknown'}<Mark st="unknown" word="Could not check" />
          {:else}<span class="mk unknown"><Icon name="clock" />{firstCheck(app.mode?.check_minutes)}</span>{/if}
        </li>
      {/each}
    </ul>
  </section>
  <section class="sec">
    <header><h2 class="h2">When a rule breaks</h2></header>
    <ul class="rows keep2">
      <li><label><input type="radio" name="fx" checked={propose} onchange={() => (propose = true)} /> <b>Propose a fix in our Squads</b></label><span class="muted">Mandate makes a key for your team. A signer adds it to your Squads as a proposer, in Squads. That key can propose and nothing else: it cannot sign, send or change signers.</span></li>
      <li><label><input type="radio" name="fx" checked={!propose} onchange={() => (propose = false)} /> <b>Only tell us here</b></label><span class="muted">Mandate checks and shows what broke on this page. It proposes nothing and needs nothing added to your Squads.</span></li>
    </ul>
    {#if saveErr}<p class="err" role="alert">{saveErr}</p>{/if}
    <p class="acts">
      <button class="btn go lg" disabled={saving || !kept.length || bad.length > 0 || !w.checkup} onclick={save}>{saving ? 'Saving…' : kept.length === 1 ? 'Keep this rule' : 'Keep these rules'}</button>
      <a class="btn lg" href={back}>Not now</a>
    </p>
    <p class="note">You are signed in as <span class="mono">{w.wallet_short ?? short(app.wallet)}</span>, a member of this Squads. Keeping rules is not a transaction. The first check starts when you keep them.</p>
    <p class="fixed-line fl">{FIXED}</p>
  </section>
  <Foot />
{/if}

<style>
  .acts { margin-top: 24px; display: flex; gap: 10px; flex-wrap: wrap; }
  .fl { margin-top: 14px; }
  .keep > li { grid-template-columns: 24px minmax(0, 1fr) 190px; align-items: center; }
  .keep .r { font: 400 18px/1.5 var(--serif); }
  .keep small { display: block; font: 400 13px var(--sans); color: var(--ink-3); }
  .keep input.num { width: 58px; height: 36px; margin: 0 4px; border: 1.5px solid var(--ink); border-radius: 6px; background: var(--sheet); color: var(--ink); font: 600 16px var(--sans); text-align: center; }
  .keep input.num:disabled { border-color: var(--rule-2); color: var(--ink-2); background: var(--sunk); }
  .keep input.num[aria-invalid='true'] { border-color: var(--red); }
  .keep input[type='checkbox'], .keep2 input { width: 18px; height: 18px; accent-color: var(--green); vertical-align: -3px; }
  .keep2 > li { grid-template-columns: 300px minmax(0, 1fr); }
  @media (max-width: 860px) {
    .keep2 > li { grid-template-columns: 1fr; gap: 4px; }
    .keep > li { grid-template-columns: 24px minmax(0, 1fr); }
    .keep > li > :global(.mk) { grid-column: 2; }
  }
</style>
