<!-- Squads, with no address: one field and "Check this Squads".
     Signed in, one list, Your Squads. Each row says what it is: a member's Squads with rules, a member's Squads with no rules yet, or one saved by you.
     Squads with rules come first, with what needs a signer on top. Then Check another Squads.
     The page never jumps to one team. A Squads checked here goes into Your Squads.
     A person can hide a member's Squads from these lists. Hiding stops nothing for the team.
     A person can remove a saved Squads. Hidden Squads are listed at the foot. -->
<script lang="ts">
  import { goto } from '$app/navigation';
  import { app } from '$lib/state/app.svelte';
  import { NOT_READING, looksLikeAddress, readsAddresses, resolve } from '$lib/checkup';
  import { every, hhmm, plural, short, usd } from '$lib/format';
  import { FIXED, getPolicy, getSuggestions, myTeams, openSuggestions, type Suggestion, type TeamAt } from '$lib/squads/team';
  import type { Policy } from '$lib/types';
  import Icon from '$lib/kit/Icon.svelte';
  import Mark from '$lib/kit/Mark.svelte';
  import Foot from '$lib/kit/Foot.svelte';
  import RemoveSquads from '$lib/squads/RemoveSquads.svelte';
  import { mine, gradeLine, checkedOn, type MySquad } from '$lib/squads/mine.svelte';
  import { tick } from 'svelte';

  let addr = $state('');
  let bad = $state(false);
  let going = $state(false);
  let field = $state<HTMLInputElement | null>(null);
  const live = $derived(readsAddresses(app.mode));

  type Row = TeamAt & { policy: Policy | null; fix: Suggestion | null };
  let teams = $state<Row[] | null>(null);
  $effect(() => {
    void app.wallet;
    void app.me?.teams?.length;
    if (!app.signedIn || !app.me?.teams?.length) {
      teams = [];
      return;
    }
    teams = null;
    myTeams()
      .then((ts) => Promise.all(ts.map(async (t) => {
        const [p, pr] = await Promise.allSettled([getPolicy(t.id), getSuggestions(t.id)]);
        return { ...t, policy: p.status === 'fulfilled' ? p.value : null, fix: pr.status === 'fulfilled' ? (openSuggestions(pr.value)[0] ?? null) : null };
      })))
      .then((rows) => {
        teams = rows.sort((a, b) => rank(a) - rank(b));
      }, () => (teams = []));
  });
  const broken = (r: Row) => (r.policy?.lines ?? []).filter((l) => l.state === 'breached').length;
  const outside = (r: Row) => (r.policy?.lines ?? []).filter((l) => l.state === 'tripping').length;
  const rank = (r: Row) => (r.fix ? 0 : broken(r) ? 1 : outside(r) ? 2 : 3);
  // A team that the person hid shows only under the hidden ones.
  const shownTeams = $derived((teams ?? []).filter((t) => !mine.isHidden(t.treasury.multisig)));
  const n = $derived(shownTeams.length);
  const waiting = $derived(shownTeams.filter((t) => t.fix).length);
  const NUM = ['No', 'One', 'Two', 'Three', 'Four', 'Five'];
  const head = $derived(
    `You are a member of ${plural(n, 'Squads', 'Squads')} on Mandate.` + (waiting ? ` ${NUM[waiting] ?? waiting} ${waiting === 1 ? 'has' : 'have'} a change suggested.` : '')
  );

  // Your Squads (signed in): saved Squads and the wallet's teams, each with its newest check-up.
  $effect(() => {
    void app.wallet;
    mine.load();
  });
  // A team kept on Mandate shows above, with its rules. The rest show here.
  const yours = $derived(mine.shown.filter((s) => !(teams ?? []).some((t) => t.treasury.multisig === s.multisig)));
  const hiddenList = $derived(mine.hiddenOnes);
  let showHidden = $state(false);
  let unhideSaid = $state('');
  async function unhide(s: MySquad) {
    unhideSaid = await mine.hide(s.multisig, false);
  }
  // A kept team's row, in the form that the Hide confirmation takes.
  const asMine = (t: Row): MySquad => mine.of(t.treasury.multisig) ?? { multisig: t.treasury.multisig, name: t.name, saved: false, member: true, team_id: t.id, vault: t.treasury.vault ?? '', vault_total_usd: null, line: '', checkup: null, added_at: '' };
  let naming = $state<string | null>(null);
  let removing = $state<string | null>(null);
  let newName = $state('');
  let nameSaid = $state('');
  let saving = $state(false);
  let nameField = $state<HTMLInputElement | null>(null);
  async function rename(s: MySquad) {
    removing = null;
    naming = s.multisig;
    newName = s.name;
    nameSaid = '';
    await tick();
    nameField?.focus();
  }
  async function saveName(e: Event) {
    e.preventDefault();
    if (!naming || saving) return;
    saving = true;
    nameSaid = await mine.save(naming, newName.slice(0, 24));
    saving = false;
    if (!nameSaid) naming = null;
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    const v = addr.trim();
    if (!looksLikeAddress(v)) {
      bad = true;
      field?.focus();
      return;
    }
    bad = false;
    going = true;
    const r = await resolve(v);
    going = false;
    // A plain wallet is not a Squads. The check-up page says there is nothing to check, and offers its coins.
    if (r && (r.kind === 'mint' || r.kind === 'coin')) goto(`/coin/${encodeURIComponent(r.id || v)}`);
    else {
      if (!r || r.kind === 'squads' || r.kind === 'vault') mine.keep(v);
      goto(`/check/${encodeURIComponent(v)}`);
    }
  }
</script>

<svelte:head><title>Squads · Mandate</title></svelte:head>

{#snippet ask()}
  <form class="field" novalidate onsubmit={submit}>
    <input bind:this={field} bind:value={addr} name="a" aria-label="Squads address" placeholder="Squads address" autocomplete="off" spellcheck="false" aria-invalid={bad ? 'true' : undefined} oninput={() => bad && looksLikeAddress(addr.trim()) && (bad = false)} />
    <button class="btn go lg" type="submit" disabled={going || !live}>Check this Squads</button>
  </form>
  {#if bad}<p class="err" role="alert"><b>That is not a whole address.</b> A Solana address is 32 to 44 letters and numbers. Check that all of it was copied.</p>{/if}
  {#if !live}<p class="err" role="status">{NOT_READING.field}</p>{/if}
{/snippet}

{#snippet keptRow(t: Row)}
  {@const b = broken(t)}
  {@const o = outside(t)}
  {@const lines = t.policy?.lines ?? []}
  {@const href = `/check/${encodeURIComponent(t.treasury.multisig)}`}
  <div class="my" class:brk={b > 0}>
    <a class="r" {href}>{#if t.name}<b>{t.name}</b><small class="mono">{short(t.treasury.multisig)}</small>{:else}<b class="mono">{short(t.treasury.multisig)}</b>{/if}</a>
    <span>
      {#if !lines.length}<span class="muted">Not checked as rules</span>
      {:else if b}<Mark st="broken" word={`${plural(b, 'rule', 'rules')} broken`} />
      {:else if o}<Mark st="out" word={`${plural(o, 'rule', 'rules')} outside ${o === 1 ? 'its' : 'their'} limit`} />
      {:else}<Mark st="holds" word="Every rule within its limit" />{/if}
      {#if t.fix}<small>A change is suggested: {t.fix.title.replace(/\.?$/, '.')}</small>{/if}
      <small class="what">{lines.length ? `You are a member · rules checked ${every(app.mode?.check_minutes)}` : 'You are a member · no rules yet'}{lines.length && t.policy?.last_check ? ` · last at ${hhmm(t.policy.last_check.at)} UTC` : ''}{t.policy?.vault_total_usd != null ? ` · ${usd(t.policy.vault_total_usd)}` : ''}</small>
    </span>
    <span class="acts2">
      <a class="btn sm" {href}>Open</a>
      <button class="btn sm" onclick={() => rename(asMine(t))}>Rename</button>
      <button class="btn sm" onclick={() => ((naming = null), (removing = 't:' + t.treasury.multisig))}>Hide from my list</button>
    </span>
  </div>
  {#if naming === t.treasury.multisig}
    <form class="field nm" onsubmit={saveName}>
      <input bind:this={nameField} bind:value={newName} maxlength="24" aria-label="A name for this Squads" placeholder="A name, like Treasury" />
      <button class="btn go" disabled={saving}>{saving ? 'Saving…' : 'Save'}</button>
      <button class="btn" type="button" onclick={() => (naming = null)}>Cancel</button>
    </form>
    {#if nameSaid}<p class="err" role="alert">{nameSaid}</p>{/if}
  {/if}
  {#if removing === 't:' + t.treasury.multisig}<div class="rmw"><RemoveSquads s={asMine(t)} onclose={() => (removing = null)} /></div>{/if}
{/snippet}

{#snippet mySquads()}
  {#if app.signedIn && (shownTeams.length || yours.length || hiddenList.length)}
    <section class="sec">
      <header><h2 class="h2">Your Squads</h2><span class="by">{shownTeams.length ? 'What needs a signer comes first' : 'Saved by you, or with your wallet as a member'}</span></header>
      <div class="rows mine">
        {#each shownTeams as t (t.id)}{@render keptRow(t)}{/each}
        {#each yours as s (s.multisig)}
          <div class="my">
            <a class="r" href={`/check/${encodeURIComponent(s.multisig)}`}>{#if s.name}<b>{s.name}</b><small class="mono">{short(s.multisig)}</small>{:else}<b class="mono">{short(s.multisig)}</b>{/if}</a>
            <span>
              {#if s.checkup}<a href={`/check/${encodeURIComponent(s.multisig)}`}>{s.checkup.sentence || gradeLine(s)}</a><small>{checkedOn(s)}</small>{:else}<span class="muted">Not checked yet</span>{/if}
              <small class="what">{s.member ? 'You are a member · no rules yet' : 'Saved by you'}</small>
            </span>
            <span class="acts2">
              <a class="btn sm" href={`/check/${encodeURIComponent(s.multisig)}`}>Open</a>
              <button class="btn sm" onclick={() => rename(s)}>Rename</button>
              <button class="btn sm" onclick={() => ((naming = null), (removing = s.multisig))}>{s.member ? 'Hide from my list' : 'Remove'}</button>
            </span>
          </div>
          {#if naming === s.multisig}
            <form class="field nm" onsubmit={saveName}>
              <input bind:this={nameField} bind:value={newName} maxlength="24" aria-label="A name for this Squads" placeholder="A name, like Treasury" />
              <button class="btn go" disabled={saving}>{saving ? 'Saving…' : 'Save'}</button>
              <button class="btn" type="button" onclick={() => (naming = null)}>Cancel</button>
            </form>
            {#if nameSaid}<p class="err" role="alert">{nameSaid}</p>{/if}
          {/if}
          {#if removing === s.multisig}<div class="rmw"><RemoveSquads {s} onclose={() => (removing = null)} /></div>{/if}
        {/each}
        {#if !shownTeams.length && !yours.length}<p class="muted none">Every Squads of yours is hidden.</p>{/if}
      </div>
      {#if hiddenList.length}
        <button class="lk showh" aria-expanded={showHidden} onclick={() => (showHidden = !showHidden)}>{showHidden ? 'Hide the hidden Squads' : `Show hidden Squads (${hiddenList.length})`}</button>
        {#if showHidden}
          <div class="rows mine hid">
            {#each hiddenList as s (s.multisig)}
              <div class="my">
                <a class="r" href={`/check/${encodeURIComponent(s.multisig)}`}>{#if s.name}<b>{s.name}</b><small class="mono">{short(s.multisig)}</small>{:else}<b class="mono">{short(s.multisig)}</b>{/if}</a>
                <span class="muted">Hidden from your list. Its rules keep being checked for the other members.</span>
                <span class="acts2"><button class="btn sm" onclick={() => unhide(s)}>Show in my list</button></span>
              </div>
            {/each}
          </div>
          {#if unhideSaid}<p class="err" role="alert">{unhideSaid}</p>{/if}
        {/if}
      {/if}
    </section>
  {/if}
{/snippet}

{#if teams === null}
  <p class="wait">Opening your Squads…</p>
{:else if n}
  <header class="ph">
    <p class="eyebrow">Squads · signed in as <span class="mono">{short(app.wallet)}</span></p>
    <h1 class="h1">{head}</h1>
    <p class="lede">Mandate checks {n === 1 ? 'its' : "each team's"} rules {every(app.mode?.check_minutes)}. When a rule breaks it suggests a change, and a member proposes and approves it in Squads.</p>
  </header>
  {@render mySquads()}
  <section class="sec">
    <header><h2 class="h2">Check another Squads</h2></header>
    {@render ask()}
    <p class="note">Anyone can read a check-up. Only a member can keep it as rules.</p>
    <p class="fixed-line fl">{FIXED}</p>
  </section>
  <Foot />
{:else}
  <header class="ph">
    <p class="eyebrow">Squads · for a team's treasury</p>
    <h1 class="h1">Check who must sign and what your team holds.</h1>
    <p class="lede">Paste your Squads address. Mandate reads it from Solana and checks four things. They are who must sign, what is in the treasury, how long the stablecoins last, and what two bad market days would have cost.</p>
    {@render ask()}
    <p class="note">In the Squads app the address is under Settings. You do not sign in, and Mandate never asks for a key.</p>
    <p class="fixed-line fl">{FIXED}</p>
  </header>
  {@render mySquads()}
  <section class="sec">
    <header><h2 class="h2">After the check-up</h2></header>
    <ul class="rows after">
      <li><b>Rules, checked {every(app.mode?.check_minutes)}</b><span class="muted">A member signs in and keeps the check-up as rules. A rule breaks only after 3 checks in a row outside its limit.</span></li>
      <li><b>A change, suggested</b><span class="muted">When a rule breaks, Mandate suggests the change with the exact values to enter in Squads. A member proposes it there and your signers approve it or leave it. Mandate holds no key.</span></li>
      <li><b>Its coins</b><span class="muted">Each coin in the treasury opens its note: the facts, the case for and against, and what would prove it wrong.</span></li>
    </ul>
  </section>
  <Foot />
{/if}

<style>
  .lk { background: none; border: 0; padding: 0; font: inherit; color: var(--ink-2); text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
  .showh { margin-top: 12px; font-size: 14px; }
  .none { padding: 12px 0; }
  .hid { margin-top: 8px; }
  .fl { margin-top: 18px; }
  .sec .field { margin-top: 16px; }
  .after > li { grid-template-columns: 220px 1fr; }
  .mine .my.brk { background: var(--red-wash); box-shadow: -12px 0 0 var(--red-wash), 12px 0 0 var(--red-wash); }
  .mine :global(.mk) { white-space: normal; }
  .mine small.what { color: var(--ink-2); margin-top: 4px; }
  .mine .my { display: grid; grid-template-columns: 220px minmax(0, 1fr) auto; gap: 16px; align-items: center; padding: 14px 0; border-bottom: 1px solid var(--rule); }
  .mine .r { color: inherit; text-decoration: none; }
  .mine .r b { font: 500 20px var(--serif); display: block; }
  .mine .r b.mono { font: 600 16px var(--mono); }
  .mine small { display: block; font-size: 13px; color: var(--ink-3); margin-top: 2px; }
  .mine .acts2 { display: flex; gap: 8px; flex-wrap: wrap; }
  .mine .nm { display: flex; gap: 8px; flex-wrap: wrap; margin: 8px 0; }
  .mine .nm input { flex: 1 1 220px; min-width: 0; }
  .mine .rmw { max-width: 520px; }
  @media (max-width: 860px) {
    .after > li, .mine .my { grid-template-columns: minmax(0, 1fr); gap: 6px; }
    /* In a stack, the field keeps its height. */
    .field input { flex: none; }
    .mine .my.brk { box-shadow: -20px 0 0 var(--red-wash), 20px 0 0 var(--red-wash); }
  }
</style>
