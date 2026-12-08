<!-- Members of one Squads, read from Solana, for every visitor.
     Each member shows its address, its permissions, and its last signature for this team.
     Then the threshold, the time lock, and who can change the settings. -->
<script lang="ts">
  import { page } from '$app/state';
  import { app } from '$lib/state/app.svelte';
  import { ApiError } from '$lib/api';
  import { short } from '$lib/format';
  import { getMembers, type Members } from '$lib/squads/one';
  import Foot from '$lib/kit/Foot.svelte';

  const address = $derived((page.params.address ?? '').trim());
  let m = $state<Members | null>(null);
  let err = $state('');
  let turn = $state(0);
  $effect(() => {
    const a = address;
    void turn;
    m = null;
    err = '';
    getMembers(a, app.wallet ?? '', true).then((x) => a === address && (m = x), (e) => a === address && (err = e instanceof ApiError && e.sentence ? e.sentence : 'Mandate could not read the members from Solana just now.'));
  });
  // When each member last signed can still be read in the background. Ask again every 3 seconds, for up to a minute.
  $effect(() => {
    if (!m?.signed_pending) return;
    const a = address;
    let n = 0;
    const id = setInterval(() => {
      if (++n > 20) return clearInterval(id);
      getMembers(a, app.wallet ?? '', true, true).then((x) => a === address && !x.signed_pending && ((m = x), clearInterval(id)), () => {});
    }, 3_000);
    return () => clearInterval(id);
  });
  let copied = $state('');
  async function copy(k: string) {
    await navigator.clipboard?.writeText(k).catch(() => {});
    copied = k;
    setTimeout(() => copied === k && (copied = ''), 1600);
  }
</script>

<svelte:head><title>Members of {m?.name || short(address)} · Mandate</title><meta name="robots" content="noindex, nofollow" /></svelte:head>

{#if err}
  <header class="ph"><p class="eyebrow">Members · <span class="mono">{short(address)}</span></p><h1 class="h1">{err.split(/(?<=\.)\s+/)[0]}</h1><p class="lede">Nothing was changed.</p><p class="act"><button class="btn go" onclick={() => turn++}>Try again</button></p></header>
  <Foot />
{:else if !m}
  <header class="ph" aria-busy="true"><p class="eyebrow">Members · <span class="mono">{short(address)}</span></p><h1 class="h1"><span class="skel h" aria-hidden="true"></span><span class="vh">Reading the members</span></h1><p class="lede">Reading the members and their signatures from Solana…</p></header>
  <div class="skrows" aria-hidden="true">{#each [0, 1, 2] as i (i)}<div><span class="skel" style="width:{[30, 24, 34][i]}%"></span><span class="skel" style="width:{[22, 28, 18][i]}%"></span></div>{/each}</div>
{:else}
  <header class="ph">
    <p class="eyebrow">Members · <span class="mono">{short(m.multisig)}</span> · {m.read_words.replace(/^Read/, 'read')}</p>
    <h1 class="h1">{m.sentence}</h1>
    <p class="lede">Only these members can propose, approve and carry out in this Squads. Mandate is not one of them: it holds no key.</p>
  </header>
  <section class="sec">
    <header><h2 class="h2">Every member</h2><span class="by">{m.history_words}</span></header>
    <ul class="rows mem">
      {#each m.members as x (x.address)}
        <li>
          <span class="who">
            <button class="mono addr" title="Copy the whole address" onclick={() => copy(x.address)}>{short(x.address)}</button>
            {#if x.you}<span class="tag">You</span>{/if}
            {#if copied === x.address}<small role="status">Copied</small>{/if}
          </span>
          <span class="can"><b>{x.permission_words}</b></span>
          <span class="last">{x.last_signed_words}</span>
        </li>
      {/each}
    </ul>
  </section>
  <section class="sec">
    <header><h2 class="h2">How it signs</h2></header>
    <dl class="kv">
      <dt>Threshold</dt><dd>{m.threshold} of the {m.voters} who can approve must approve a proposal.</dd>
      <dt>Time lock</dt><dd>{m.time_lock_words}</dd>
      <dt>Settings</dt><dd>{m.settings_words}</dd>
    </dl>
    <p class="note">Members and settings are changed in the Squads app, by the members. Mandate only reads them.</p>
  </section>
  <Foot />
{/if}

<style>
  .act { margin-top: 20px; display: flex; gap: 10px; flex-wrap: wrap; }
  .mem > li { grid-template-columns: minmax(0, 1.1fr) minmax(0, 1.4fr) 200px; align-items: start; padding: 18px 0; }
  .who { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
  .addr { font-size: 15px; background: none; border: 0; padding: 0; color: var(--ink); cursor: copy; text-decoration: underline dotted var(--rule-2); text-underline-offset: 4px; }
  .tag { font: 600 11.5px/1 var(--sans); padding: 4px 7px; border-radius: 4px; border: 1px solid var(--rule-2); color: var(--ink-2); }
  .who small { color: var(--ink-3); font-size: 12.5px; }
  .can b { font: 500 18px/1.3 var(--serif); display: block; }
  .last { color: var(--ink-2); font-size: 14.5px; text-align: right; }
  .kv { display: grid; grid-template-columns: 160px minmax(0, 1fr); margin: 0; }
  .kv dt, .kv dd { padding: 14px 0; border-bottom: 1px solid var(--rule); margin: 0; }
  .kv dt { color: var(--ink-3); font-size: 14px; }
  .kv dd { font: 400 17px/1.45 var(--serif); }
  @media (max-width: 860px) {
    .mem > li { grid-template-columns: 1fr; gap: 6px; }
    .last { text-align: left; }
    .kv { grid-template-columns: 1fr; }
    .kv dt { border-bottom: 0; padding-bottom: 0; }
  }
</style>
