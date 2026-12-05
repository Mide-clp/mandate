<!-- S16 Check this every hour (/watch/{address}, HANDOFF S16 and the 5 Dec rows): from a Squads check-up to a team
     Mandate checks every hour, in four steps. 1 Sign in: Mandate asks Solana for the Squads' members (notmember
     otherwise). 2 Choose rules: suggested from the check-up, each with where it stands today, limits editable inside
     what the core allows. 3 Add the agent's key: its address, Proposer only, the steps in Squads, then waiting, added
     or toomuch, read from Solana every minute. 4 Watching: rules in force, outside their limit now, where fixes go,
     Open Home (nokey when started without the key). A plain wallet (kind=wallet) goes to Holdings. Mandate changes
     nothing on Solana here: the team adds the key in Squads themselves, and no private key is ever asked for. -->
<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { app } from '$lib/state/app.svelte';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import Help from '$lib/ui/Help.svelte';
  import StatusPill from '$lib/ui/StatusPill.svelte';
  import { ApiError } from '$lib/api';
  import { hhmm, plural } from '$lib/format';
  import { keep, joinAnd } from '$lib/checkup';
  import {
    getAgentKey, getWatch, keepWatched, saveWatch, stateAt, STATE_WORDS, watched as keptWatched,
    type AgentKey, type Watch, type Watched, type WatchRule
  } from '$lib/watch';

  const FIXED = 'Mandate only ever proposes; a person approves in Squads.';
  const address = $derived((page.params.address ?? '').trim());
  const q = $derived(page.url.searchParams);
  const from = $derived({ checkup: q.get('checkup'), share: q.get('share') });
  const urlStep = $derived(Math.max(1, Math.min(4, +(q.get('step') || 1))));
  const teamQ = $derived(q.get('team'));
  const nokey = $derived(q.get('state') === 'nokey');

  let w = $state<Watch | null>(null);
  let err = $state<{ line: string; sub: string } | null>(null);
  let loading = $state(true);
  // step 2: each rule's switch and its limit box
  let keepOn = $state<Record<string, boolean>>({});
  let box = $state<Record<string, string>>({});
  let saving = $state(false);
  let saveErr = $state('');
  let done = $state<Watched | null>(null);
  // step 3
  let key = $state<AgentKey | null>(null);
  let keyErr = $state('');
  let copied = $state(false);

  const short = $derived(w?.short || (address.length > 11 ? address.slice(0, 4) + '…' + address.slice(-4) : address));
  const teamId = $derived(teamQ ?? (w?.team && !w.team.demo && w.team.has_rules ? String(w.team.id) : null));
  // which step shows: what the core says comes first, the address bar second
  const step = $derived.by(() => {
    if (!w || w.kind !== 'squads' || w.team?.demo) return 1;
    if (!w.signed_in || w.member !== true) return 1;
    if (teamId) return urlStep >= 4 ? 4 : 3;
    return 2;
  });
  const NAMES = ['Sign in', 'Choose rules', "Add the agent's key", 'Watching'];

  function href(s: number, extra: Record<string, string | null> = {}) {
    const p = new URLSearchParams();
    if (from.checkup) p.set('checkup', from.checkup);
    if (from.share) p.set('share', from.share);
    if (s > 1) p.set('step', String(s));
    const t = extra.team ?? teamId;
    if (t && s >= 3) p.set('team', t);
    if (extra.state) p.set('state', extra.state);
    return keep(`/watch/${encodeURIComponent(address)}?${p}`);
  }
  const checkupHref = $derived(
    from.share ? keep(`/r/${encodeURIComponent(from.share)}`) : from.checkup ? keep(`/checkup/${encodeURIComponent(from.checkup)}`) : keep(`/checkup?a=${encodeURIComponent(address)}`)
  );

  async function load() {
    loading = true;
    err = null;
    try {
      const r = await getWatch(address, from);
      // a plain wallet has no key step: it goes to its Holdings (M3)
      if (r.kind === 'wallet' && (r.address || !from.share)) return goto(keep(`/wallet/${encodeURIComponent(r.address ?? address)}`), { replaceState: true });
      w = r;
      for (const x of r.rules) {
        if (!(x.id in keepOn)) keepOn[x.id] = x.on;
        if (!(x.id in box)) box[x.id] = String(x.input.value);
      }
      return r;
    } catch (e) {
      err = { line: 'Mandate could not open this step just now.', sub: e instanceof ApiError ? e.sentence : 'Nothing was saved. Try again in a minute.' };
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    if (q.get('kind') === 'wallet') {
      goto(keep(`/wallet/${encodeURIComponent(address)}`), { replaceState: true });
      return;
    }
  });
  // a new address, or signing in or out, asks the core again
  $effect(() => {
    void address;
    void app.wallet;
    untrack(() => {
      if (q.get('kind') !== 'wallet') load();
    });
  });

  function signIn() {
    app.openSignIn('choose', undefined, {
      kicker: 'Check this every hour',
      chooseSay: `Choose a wallet that signs for Squads ${short}.`,
      onSigned: async () => {
        const r = await load();
        if (!r || r.member !== true) return null; // the page says why: not a member
        if (r.team && !r.team.demo && r.team.has_rules) return { say: 'You are signed in. This wallet is a signer of this Squads, and Mandate already checks it.', next: { label: "Add the agent's key", href: href(3, { team: String(r.team.id) }) } };
        return { say: 'You are signed in. This wallet is a signer of this Squads.', next: { label: 'Choose your rules', href: href(2) } };
      }
    });
  }

  // ---- step 2 ----
  const limitOf = (r: WatchRule): number | null => {
    if (!r.input.editable) return r.limit;
    const v = Number(box[r.id]);
    if (!Number.isFinite(v) || box[r.id]?.trim() === '' || v < r.input.min || v > r.input.max) return null;
    return v;
  };
  const coreLimit = (r: WatchRule) => {
    const v = limitOf(r);
    return v == null ? null : r.input.editable ? v / r.input.scale : v;
  };
  const kept = $derived((w?.rules ?? []).filter((r) => keepOn[r.id]));
  const bad = $derived(kept.filter((r) => limitOf(r) == null));
  const keepWords = $derived(!kept.length ? 'Choose at least one rule' : kept.length === 1 ? 'Keep this rule' : `Keep these ${kept.length} rules`);
  const limitText = (r: WatchRule) => {
    const v = coreLimit(r);
    if (v == null) return '';
    if (r.unit === 'share') return `${+(v * 100).toFixed(1)}%`;
    if (r.unit === 'months') return plural(v, 'month', 'months');
    if (r.unit === 'days') return plural(v, 'day', 'days');
    return String(v);
  };
  const stateNow = (r: WatchRule) => {
    const v = coreLimit(r);
    return v == null ? r.state : stateAt(r, v);
  };

  async function save() {
    if (!w || !kept.length || bad.length || saving) return;
    saving = true;
    saveErr = '';
    try {
      const r = await saveWatch(w.address ?? address, from, kept.map((x) => ({ id: x.id, limit: limitOf(x) ?? x.input.value })));
      done = r;
      keepWatched(r);
      await goto(href(3, { team: String(r.team.id) }));
      await app.refresh();
    } catch (e) {
      saveErr = e instanceof ApiError ? e.sentence : 'Mandate could not save your rules just now. Nothing was saved. Try again.';
    } finally {
      saving = false;
    }
  }

  // ---- step 3: the agent's key, read from Solana every minute ----
  async function poll(t: string) {
    try {
      key = await getAgentKey(t);
      keyErr = '';
    } catch (e) {
      // a 429 keeps the last answer; the next minute asks again
      if (!(e instanceof ApiError && e.status === 429)) keyErr = e instanceof ApiError ? e.sentence : 'Mandate could not ask Solana just now. It tries again in a minute.';
    }
  }
  $effect(() => {
    const t = teamId;
    if (!t || step < 3) return;
    poll(t);
    if (step !== 3) return;
    const id = setInterval(() => poll(t), 60_000);
    return () => clearInterval(id);
  });
  $effect(() => {
    const t = teamId;
    if (t) untrack(() => { if (!done) done = keptWatched(t); });
  });
  async function copyKey() {
    if (!key?.address) return;
    await navigator.clipboard?.writeText(key.address).catch(() => {});
    copied = true;
    setTimeout(() => (copied = false), 4000);
  }
  const alsoWords = (a: string[]) => joinAnd(a.map((p) => (p === 'vote' ? 'approve' : p === 'execute' ? 'carry out' : p)));
  const people = $derived(w?.members ?? 0);
</script>

<svelte:head><meta name="robots" content="noindex" /><meta name="referrer" content="no-referrer" /></svelte:head>

<PublicFrame title="Check this every hour · Mandate">
  <Screen title="Check this every hour" sample={false}
    verdict="Have Mandate check this Squads every hour."
    sub="Squads {short}. When a rule breaks, the agent proposes a fix and your signers approve or reject it in Squads. {FIXED}">
    <div class="wz">
      <ol class="steps" aria-label="Step {step} of 4">
        {#each NAMES as nm, i (nm)}
          <li class:done={i + 1 < step} class:cur={i + 1 === step} aria-current={i + 1 === step ? 'step' : undefined}><i>{#if i + 1 < step}<Icon name="check" />{:else}{i + 1}{/if}</i><span>{nm}</span></li>
        {/each}
      </ol>

      {#if loading && !w}
        <section class="card" aria-busy="true"><div class="in"><span class="skel" style="width:50%;height:20px"></span><span class="skel" style="width:80%;height:14px"></span></div></section>
      {:else if err}
        <section class="card"><div class="in">
          <div class="waitl bad"><Icon name="alert" /><span><b>{err.line}</b> {err.sub}</span></div>
          <div class="acts2"><button class="btn" onclick={load}><Icon name="refresh" />Try again</button><a class="btn alt" href={checkupHref}><Icon name="left" />Back to the check-up</a></div>
        </div></section>
      {:else if w?.team?.demo}
        <!-- the sample Squads is the example team, already checked every hour -->
        <section class="card"><div class="in">
          <h2>This is the sample Squads</h2>
          <p class="say">Mandate already checks it every hour, as the example team. Its rules and the agent's key are in place, so you can see each step done.</p>
          <div class="acts2"><a class="btn lg" href={keep(`/t/${w.team.id}?from=checkup`)}><Icon name="sheet" />See the example team after the fix</a><a class="btn alt" href={keep('/')}><Icon name="look" />Check your own Squads</a></div>
        </div></section>
      {:else if w?.kind === 'none' || w?.kind === 'wallet'}
        <section class="card"><div class="in">
          <div class="waitl bad"><Icon name="alert" /><span><b>Solana has no Squads at this address.</b> Only a Squads can be checked every hour with the agent's key. A plain wallet has its holdings page instead.</span></div>
          <div class="acts2"><a class="btn" href={checkupHref}><Icon name="left" />Back to the check-up</a></div>
        </div></section>

      <!-- ---- 1. Sign in ---- -->
      {:else if step === 1 && w?.signed_in && w.member === false}
        <section class="card"><div class="in">
          <div class="waitl bad"><Icon name="alert" /><span><b>This wallet is not a member of Squads <span class="addr">{short}</span>.</b></span></div>
          <p class="say">You signed in with <span class="addr">{w.wallet_short}</span>. Solana lists {plural(people, 'member', 'members')} for this Squads, and it is not one of them. Only a member can ask Mandate to check it, so nobody can set rules for a treasury they do not sign for.</p>
          <div class="acts2"><button class="btn" onclick={signIn}><Icon name="wallet" />Sign in with another wallet</button>
            <a class="btn alt" href={from.share ? checkupHref : from.checkup ? keep(`/checkup/${encodeURIComponent(from.checkup)}?share=1`) : checkupHref}><Icon name="link" />Send the check-up to a signer</a></div>
        </div></section>
      {:else if step === 1}
        <section class="card"><div class="in">
          <h2>Sign in with a wallet that signs for this Squads</h2>
          <p class="say">Mandate then asks Solana for the members of this Squads. If your wallet is one of them, you can choose the rules. You sign a message, not a transaction. No key, no fee.</p>
          <div class="acts2">
            {#if w?.signed_in}<button class="btn lg" onclick={load}><Icon name="refresh" />Check my membership again</button>
            {:else}<button class="btn lg" onclick={signIn}><Icon name="wallet" />Sign in with a Solana wallet</button>{/if}
            <a class="btn alt" href={checkupHref}><Icon name="left" />Back to the check-up</a></div>
        </div></section>

      <!-- ---- 2. Choose rules ---- -->
      {:else if step === 2 && w}
        {#if !w.checkup}
          <section class="card"><div class="in">
            <div class="waitl ok"><Icon name="check" /><span>You are signed in. Solana lists <span class="addr">{w.wallet_short}</span> as a signer of this Squads.</span></div>
            <h2>Run the check-up first</h2>
            <p class="say">Mandate suggests rules from a check-up of this Squads, and there is none from the last day. It takes about a minute and changes nothing.</p>
            <div class="acts2"><a class="btn lg" href={keep(`/checkup?a=${encodeURIComponent(w.address ?? address)}`)}><Icon name="look" />Check this Squads</a></div>
          </div></section>
        {:else}
          <section class="card">
            <div class="in">
              <div class="waitl ok"><Icon name="check" /><span>You are signed in. Solana lists <span class="addr">{w.wallet_short}</span> as a signer of this Squads.</span></div>
              <h2>Choose your rules</h2>
              <p class="say">Mandate suggests these from the check-up of {w.checkup.as_of_words}. Each shows where it stands today. A rule is broken after 3 checks in a row outside its limit. Then the agent looks into it and may propose a fix.</p>
            </div>
            <div class="rl" role="table" aria-label="Suggested rules">
              <div class="r h" role="row"><span role="columnheader">Keep</span><span role="columnheader">Rule</span><span role="columnheader">Limit</span><span role="columnheader">Today</span></div>
              {#each w.rules as r (r.id)}
                {@const st = stateNow(r)}
                {@const sw = STATE_WORDS[st]}
                <div class="r" class:off={!keepOn[r.id]} role="row">
                  <div role="cell"><button class="sw" role="switch" aria-checked={!!keepOn[r.id]} aria-label="Keep {r.name}" onclick={() => (keepOn[r.id] = !keepOn[r.id])}></button></div>
                  <div role="cell"><b>{r.name}</b><span class="tx">{r.input.editable ? r.before + (limitText(r) || '…') + r.after : r.before}</span>
                    {#if st === 'out'}<p class="nb">Outside its limit now. If it still is on the next 3 checks, it is broken and the agent looks into it.</p>
                    {:else if (st === 'unknown' || st === 'not_checked') && r.why}<p class="nb">{r.why}</p>{/if}
                    {#if keepOn[r.id] && r.input.editable && limitOf(r) == null}<p class="nb bad">The limit is from {r.input.min} to {r.input.max}{r.input.suffix === '%' ? '%' : ' ' + r.input.suffix}.</p>{/if}
                  </div>
                  <div role="cell" class="lim2">
                    {#if r.input.editable}
                      <input type="number" inputmode="decimal" aria-label="Limit for {r.name}" min={r.input.min} max={r.input.max} step={r.input.step} value={box[r.id]} oninput={(e) => (box[r.id] = e.currentTarget.value)} aria-invalid={limitOf(r) == null} disabled={!keepOn[r.id]} /><span>{r.input.suffix}</span>
                    {:else}<span>None allowed</span>{/if}
                  </div>
                  <div role="cell" class="nowc">{#if r.now != null}<span class="v">{r.now_words}</span>{/if}<StatusPill text={sw[0]} kind={sw[1]} /></div>
                </div>
              {/each}
            </div>
            <div class="in" style="padding-top:6px">
              {#if saveErr}<div class="waitl bad" role="alert"><Icon name="alert" /><span>{saveErr}</span></div>{/if}
              <div class="acts2"><button class="btn lg" onclick={save} disabled={!kept.length || bad.length > 0 || saving} aria-busy={saving}><Icon name="check" />{saving ? 'Saving your rules' : keepWords}</button><span class="hint">You can change a rule or its limit later, on your team's Home.</span></div>
            </div>
          </section>
        {/if}

      <!-- ---- 3. Add the agent's key ---- -->
      {:else if step === 3}
        {@const st = key?.state ?? 'waiting'}
        <section class="card"><div class="in">
          <h2>Add the agent's key to your Squads</h2>
          <p class="say">The agent proposes fixes with its own key. In Squads it needs Proposer and nothing else. Adding it is a change to your Squads, so your signers approve it there like any other. Mandate changes nothing in your Squads itself.</p>
          <div class="key"><div><span class="addr mono">{key?.address ?? done?.agent.address ?? w?.team?.agent ?? 'Waiting for the address'}</span><small>The agent's address for this Squads, made by Mandate. It holds no money, and you never need its private key.</small></div>
            <button class="btn alt sm" onclick={copyKey} disabled={!key?.address}><Icon name="link" />{copied ? 'Copied' : 'Copy the address'}</button></div>
          <div class="perm">
            <div><b><Icon name="check" />Propose</b><span class="muted">Squads calls this Proposer. Turn it on.</span></div>
            <div><b><Icon name="cross" />Approve</b><span class="muted">Squads calls this Voter. Leave it off.</span></div>
            <div><b><Icon name="cross" />Carry out</b><span class="muted">Squads calls this Executor. Leave it off.</span></div>
          </div>
          <ol class="how">
            <li>In Squads, open Settings, then Members, and choose Add member.</li>
            <li>Paste the agent's address and give it Proposer only.</li>
            <li>Your signers approve the change in Squads. {#if w?.threshold && w.signers}Signers who must approve stay at {w.threshold} of {w.signers}: the agent is not counted.{:else}The agent is not counted as a signer.{/if}</li>
          </ol>
          <div aria-live="polite">
            {#if keyErr}
              <div class="waitl"><Icon name="clock" /><span>{keyErr}</span></div>
            {:else if st === 'added'}
              <div class="waitl ok"><Icon name="check" /><span><b>The agent's key is a member, with Proposer only.</b> Checked on Solana at {hhmm(key?.at)} UTC.</span></div>
            {:else if st === 'toomuch'}
              <div class="waitl bad"><Icon name="alert" /><span><b>The agent's key can also {alsoWords(key?.can_also ?? [])}.</b> That is more than it needs.{#if !key?.perms.includes('initiate')} It cannot propose yet.{/if} {FIXED} To be safe, change it to Proposer only in Squads. Mandate looks again every minute.</span></div>
            {:else}
              <div class="waitl"><Icon name="clock" /><span><b>Waiting for Squads.</b> The agent's key is not a member yet. Mandate looks on Solana every minute; you can leave this page.</span></div>
            {/if}
          </div>
          <div class="acts2">
            {#if st === 'added' || (st === 'toomuch' && key?.perms.includes('initiate'))}<a class="btn lg" href={href(4)}><Icon name="check" />See what Mandate checks</a>
            {:else}<a class="btn lg alt" href={href(4, { state: 'nokey' })}>Start without the key</a><span class="hint">Mandate checks your rules and messages you, but proposes nothing until the key is added.</span>{/if}
          </div>
        </div></section>

      <!-- ---- 4. Watching ---- -->
      {:else if step === 4}
        {@const noKey = nokey || (key != null && key.state !== 'added' && !(key.state === 'toomuch' && key.perms.includes('initiate')))}
        <section class="card"><div class="in">
          <div class="waitl ok"><Icon name="check" /><span><b>Mandate is checking this Squads every hour.</b> The first check is running now.</span></div>
          <div class="sum">
            <div><span class="lab">Rules <Help label="Rules" /></span><span class="big">{done ? `${done.rules} in force` : 'In force'}</span></div>
            <div><span class="lab">Outside its limit now <Help label="Outside its limit now" /></span><span class="big">{done ? done.outside.length : '…'}</span>
              {#if done?.outside.length}<span class="muted">{done.outside.map((o) => `${o.name}, at ${o.now}, limit ${o.limit}`).join('; ')}</span>{/if}</div>
            <div><span class="lab">Fixes <Help label="Fixes" /></span><span class="big">{noKey ? 'Not yet' : 'Proposed in Squads'}</span><span class="muted">{noKey ? "Add the agent's key to have fixes proposed" : 'Your signers approve or reject them there'}</span></div>
          </div>
          <p class="say">If a rule stays outside its limit for 3 checks in a row, it is broken. The agent then looks into it and proposes a fix for your signers. <span class="fixed">{FIXED}</span></p>
          <div class="acts2"><a class="btn lg" href={keep(`/t/${teamId}`)}><Icon name="sheet" />Open Home</a>{#if noKey}<a class="btn alt" href={href(3)}><Icon name="key" />Add the agent's key</a>{/if}</div>
        </div></section>
      {/if}
    </div>
  </Screen>
</PublicFrame>

<style>
  /* S16, from the prototype's watch.html */
  .wz { max-width: 920px; display: grid; gap: var(--s4); }
  .steps { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; list-style: none; margin: 0; padding: 0; }
  .steps li { display: grid; grid-template-columns: 28px 1fr; gap: 10px; align-items: center; padding: 10px 12px; border-radius: var(--r-lg); background: var(--field); box-shadow: var(--sh-card); font-size: 14px; color: var(--ink-soft); }
  .steps li i { width: 28px; height: 28px; border-radius: 50%; display: grid; place-items: center; font: 600 13px var(--f-form); font-style: normal; box-shadow: inset 0 0 0 2px var(--edge); }
  .steps li.done i { background: var(--accent); color: var(--on-accent); box-shadow: none; }
  .steps li.done i :global(svg) { width: 14px; height: 14px; }
  .steps li.cur { color: var(--ink); font-weight: 600; box-shadow: inset 0 0 0 2px var(--accent), var(--sh-card); }
  .steps li.cur i { background: var(--accent-tint); color: var(--accent-ink); box-shadow: none; }
  .card { background: var(--field); border-radius: var(--r-xl); box-shadow: var(--sh-card); }
  .card .in { padding: 18px 20px 20px; display: grid; gap: 14px; }
  .card h2 { font: 600 19px/1.3 var(--f-form); letter-spacing: -0.01em; margin: 0; }
  .say { max-width: 68ch; margin: 0; }
  .acts2 { display: flex; gap: 8px; flex-wrap: wrap; align-items: center; }
  .acts2 .hint { font-size: 13px; color: var(--ink-faint); }
  .rl { display: grid; }
  .rl .r { display: grid; grid-template-columns: 40px minmax(0, 1fr) 150px 150px; gap: 14px; align-items: center; padding: 14px 20px; border-top: 1px solid var(--rule); }
  .rl .r.h { border-top: 0; padding-top: 0; padding-bottom: 8px; font-size: 13px; color: var(--ink-faint); font-weight: 500; }
  .rl .r.off > div:not(:first-child) { opacity: 0.55; }
  .rl b { font-weight: 600; display: block; }
  .rl .tx { color: var(--ink-soft); font-size: 14px; line-height: 1.45; }
  .rl .nb { font-size: 13px; color: var(--ink-faint); margin: 4px 0 0; line-height: 1.45; }
  .rl .nb.bad { color: var(--stamp); }
  .lim2 { display: flex; align-items: center; gap: 6px; }
  .lim2 input { width: 72px; height: 36px; border: 1px solid var(--edge); border-radius: 8px; padding: 0 10px; text-align: right; background: var(--field); color: var(--ink); }
  .lim2 input[aria-invalid='true'] { border-color: var(--stamp); }
  .lim2 span { font-size: 14px; color: var(--ink-soft); }
  .nowc { display: grid; gap: 4px; justify-items: start; }
  .nowc .v { font-weight: 600; }
  .key { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 10px; align-items: center; background: var(--stock); border-radius: var(--r-lg); padding: 12px 14px; }
  .key .addr { font-size: 15px; overflow-wrap: anywhere; }
  .key small { display: block; color: var(--ink-faint); font-size: 13px; margin-top: 2px; font-family: var(--f-form); }
  ol.how { margin: 0; padding-left: 20px; display: grid; gap: 8px; line-height: 1.5; }
  .perm { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; }
  .perm div { background: var(--stock); border-radius: var(--r-lg); padding: 10px 12px; display: grid; gap: 4px; font-size: 14px; }
  .perm div b { display: flex; gap: 8px; align-items: center; font-weight: 600; }
  .perm div b :global(svg) { width: 15px; height: 15px; }
  .waitl { display: flex; gap: 10px; align-items: center; padding: 12px 14px; border-radius: var(--r-lg); background: var(--warn-tint); }
  .waitl.ok { background: var(--accent-tint); }
  .waitl.bad { background: var(--stamp-tint); }
  .waitl :global(svg) { width: 18px; height: 18px; flex: none; }
  .sum { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; }
  .sum div { background: var(--stock); border-radius: var(--r-lg); padding: 12px 14px; display: grid; gap: 4px; }
  .sum .big { font: 600 22px/1.2 var(--f-form); letter-spacing: -0.02em; }
  .fixed { font-weight: 600; }
  .skel { display: block; }
  @media (max-width: 1023px) {
    .steps { gap: 4px; }
    .steps li { grid-template-columns: 1fr; justify-items: center; text-align: center; padding: 8px 4px; font-size: 12px; gap: 4px; }
    .card .in { padding: 14px; }
    .rl .r { grid-template-columns: 40px minmax(0, 1fr); padding: 12px 14px; gap: 8px 10px; }
    .rl .r.h { display: none; }
    .rl .r > :nth-child(3), .rl .r > :nth-child(4) { grid-column: 2; }
    .perm, .sum { grid-template-columns: minmax(0, 1fr); }
    .key { grid-template-columns: minmax(0, 1fr); }
  }
</style>
