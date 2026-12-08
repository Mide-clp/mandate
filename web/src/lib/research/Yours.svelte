<!-- Yours: the only part of a coin's page that is different for each person.
     It shows what this wallet holds, the coin's place in its team's Squads treasury, and if the coin is on its list.
     It also shows the wallet's questions and their answers. All other sections are the same for everyone. -->
<script lang="ts">
  import { api, ApiError } from '$lib/api';
  import { limitOf, resetWords } from '$lib/limits';
  import { app } from '$lib/state/app.svelte';
  import { addToList, removeFromList } from '$lib/list';
  import { lastVisit, getHoldings, readWords } from '$lib/holdings';
  import { myTeams } from '$lib/squads/team';
  import { usd, pct as pct1 } from '$lib/format';
  import { ddt } from '$lib/desk';
  import type { AskSource } from './api';
  import { citeRefs, safeUrl, tidy } from './words';
  import { dd } from '$lib/desk';
  import Icon from '$lib/kit/Icon.svelte';
  import { ART } from './iso';
  import { DIVE, dives } from './dives.svelte';
  import PatternHit from './PatternHit.svelte';

  const cap1 = (t: string) => t.charAt(0).toUpperCase() + t.slice(1);
  /** A share, as the app prints it: 100%, 40%, 12.5%. */
  const pct = (v: number | null | undefined) => pct1(v).replace(/\.0%$/, '%');
  /** An amount of coins. From 1: two decimals. Below 1: two significant figures, so 0.0004 SOL never shows as 0 SOL. */
  const amt = (n: number) => n >= 1 || n === 0 ? n.toLocaleString('en-US', { maximumFractionDigits: 2 }) : n.toLocaleString('en-US', { maximumSignificantDigits: 2 });
  let { sym, mint, subjectId, anyway = false, onanyway, band = false, suggested = [], perDay = null, closed = '', canDive = false, diveAgain = '', few = false }: { sym: string; mint: string; subjectId: string | null; anyway?: boolean; onanyway?: () => void; band?: boolean; suggested?: string[]; perDay?: number | null; closed?: string; canDive?: boolean; diveAgain?: string; few?: boolean } = $props();
  const chips = $derived(suggested.length ? suggested.slice(0, 3) : ['What would break the case?', 'What changed this week?']);

  type MyAsk = { id: string; state: 'working' | 'done' | 'unfinished' | string; question: string; asked_at: string; fresh: boolean; answer: string | null; would_change?: string[] | null; sources?: AskSource[] | null; answer_sources?: AskSource[] | null; gaps?: string[] | null;
    /** While working: how long the answer takes, or when Mandate tries again after a busy moment. */
    line?: string | null; retry_at?: string | null };
  /** One wallet's own data on a coin. It comes from one read and is never kept or shared. */
  type Mine = {
    mint: string; held: { amount?: number | null; value_usd: number | null; share: number | null; read_at: string | null } | null; on_list: boolean;
    /** The time of the wallet's last read from Solana, held or not. */
    read_at?: string | null;
    treasuries?: { team_id: number | string; team_name: string; squads_address: string; amount: number | null; value_usd: number | null; share: number | null; read_at: string | null; line?: string | null }[] | null;
    asks: MyAsk[] | null; asks_today: number | null; asks_limit: number | null; anyway: { state: 'writing' | 'ready' | 'stopped' | string; asked_at: string } | null;
  };
  let mine = $state<Mine | null | undefined>(undefined); // undefined while it is read, null when the read stopped
  let onList = $state(false);
  let busy = $state(false);
  let said = $state('');
  let text = $state('');
  let fresh = $state(false);
  let asking = $state(false);
  let askSaid = $state('');
  let input = $state<HTMLInputElement>();
  let timer: ReturnType<typeof setTimeout> | undefined;
  const since = $derived(app.wallet ? lastVisit(app.wallet) : null);
  const asks = $derived(mine?.asks ?? []);
  const used = $derived(mine?.asks_limit != null && mine.asks_today != null && mine.asks_today >= mine.asks_limit);

  /** The coin's place in each Squads treasury of the signed-in wallet's teams. */
  type InTeam = { id: number; name: string; squads: string; value: number | null; share: number | null; readAt: string | null; ok: boolean; tie?: string; amount?: number | null };
  let teams = $state<InTeam[] | undefined>(undefined);
  const inTeams = $derived((teams ?? []).filter((t) => t.ok && t.value != null));
  function loadTeams(m: string) {
    myTeams().then(async (ts) => {
      const rows = await Promise.all(ts.map((t) => getHoldings(t.treasury.vault, null).then(
        (h): InTeam => {
          const row = [...h.judged, ...h.listed].find((x) => x.mint === m);
          const out = h.left_out?.find((x) => x.mint === m);
          const value = row?.value_usd ?? out?.value_usd ?? null;
          return { id: t.id, name: t.name, squads: t.treasury.multisig, value, share: row?.share ?? (value != null && h.total_usd ? value / h.total_usd : null), readAt: h.read_at, ok: true };
        },
        (): InTeam => ({ id: t.id, name: t.name, squads: t.treasury.multisig, value: null, share: null, readAt: null, ok: false })
      )));
      if (m === mint) teams = rows;
    }, () => { if (m === mint) teams = []; });
  }
  function load(m: string) {
    clearTimeout(timer);
    api<Mine>(`/api/coin/${encodeURIComponent(m)}/mine`).then(
      (x) => {
        if (m !== mint) return;
        mine = x;
        onList = !!x.on_list;
        // The read includes the treasuries that Mandate already read. The page reads each other treasury, one team at a time.
        if (x.treasuries?.length) teams = x.treasuries.map((t) => ({ id: Number(t.team_id), name: t.team_name, squads: t.squads_address, value: t.value_usd, share: t.share, readAt: t.read_at, ok: true, tie: t.line ?? '', amount: t.amount }));
        else if (teams === undefined) loadTeams(m);
        // An answer or a note in progress shows when it is ready, without a reload.
        if ((x.asks ?? []).some((a) => a.state === 'working') || x.anyway?.state === 'writing') timer = setTimeout(() => load(m), 8000);
      },
      () => { if (m === mint && mine === undefined) mine = null; }
    );
  }
  $effect(() => {
    const w = app.wallet, m = mint, on = app.signedIn;
    mine = undefined;
    teams = undefined;
    if (!w || !m || !on) return;
    load(m);
    return () => clearTimeout(timer);
  });

  async function list(add: boolean) {
    if (busy) return;
    busy = true;
    said = '';
    try {
      const l = add ? await addToList(mint) : await removeFromList(mint);
      onList = l.rows.some((x) => x.mint === mint);
    } catch (e) {
      said = e instanceof ApiError && e.sentence ? e.sentence : 'Your list was not changed. Try again in a minute.';
    }
    busy = false;
  }
  /* A request for a deep dive on a coin with none. The answer's own line says what happened. */
  let diving = $state(false);
  let diveSaid = $state('');
  let queued = $state(false); // once taken, the line stands in for the button
  /** A source's date, as the page prints dates. A date already in words stays as it is. */
  const day = (x: string) => (/^\d{4}-\d\d-\d\d/.test(x) ? dd(x) : x);
  async function dive() {
    if (diving) return;
    diving = true;
    diveSaid = '';
    const x = await dives.start(mint);
    if (x.state === 'sign_in') app.openSignIn();
    diveSaid = x.line;
    queued = x.state === 'queued';
    diving = false;
  }
  $effect(() => { if (canDive || diveAgain) { dives.ask(); if (app.signedIn) dives.count(); } });
  async function ask() {
    const q = text.trim();
    if (!q) return input?.focus();
    asking = true;
    askSaid = '';
    try {
      const sent = await api<{ status?: string; state?: string } | null>(`/api/coin/${encodeURIComponent(mint)}/asks`, { method: 'POST', body: JSON.stringify({ question: q, fresh }) });
      text = '';
      // A question with an answer from today comes back done. Its answer shows at once, with no wait line.
      askSaid = (sent?.status ?? sent?.state) === 'done' ? '' : 'Question sent. The answer will appear here.';
      load(mint);
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) app.openSignIn();
      askSaid = e instanceof ApiError && e.status === 429 ? `You've reached today's limit for questions. More questions at ${resetWords(limitOf(e).resets_at)}.` : e instanceof ApiError && e.sentence ? e.sentence : 'Mandate could not take the question just now. Try again in a minute.';
    }
    asking = false;
  }
</script>

{#snippet chip(s: AskSource)}
  {@const label = (s.source.length > 34 ? s.source.slice(0, 32).trimEnd() + '…' : s.source) + (s.date ? ' · ' + day(s.date) : '')}
  {' '}{#if safeUrl(s.url)}<a class="cite" href={safeUrl(s.url)} target="_blank" rel="noopener noreferrer" title={s.source}><span class="vh">(</span>{label}<span class="vh">)</span></a>{:else}<span class="cite" title={s.source}><span class="vh">(</span>{label}<span class="vh">)</span></span>{/if}
{/snippet}

{#snippet diveCtl()}
  {#if !canDive && diveAgain}<span class="dv"><button class="btn go" disabled>{DIVE.go}</button>{#if dives.leftWords}<span class="left">{dives.leftWords}</span>{/if}<span class="said">{diveAgain}</span></span>
  {:else if !dives.open}<span class="faint">{dives.line}</span>
  {:else if dives.spent && !queued}<span class="faint">{DIVE.none}</span>
  {:else}<span class="dv">{#if !queued}<button class="btn go" disabled={diving} onclick={dive}>{diving ? DIVE.busy : DIVE.go}</button>{#if dives.leftWords}<span class="left">{dives.leftWords}</span>{/if}{/if}{#if diveSaid}<span class="said" role="status">{diveSaid}</span>{/if}</span>{/if}
{/snippet}

{#snippet questions()}
      <h3 class="sub">Your questions about {sym}</h3>
      {#if used}
        <p class="muted">You've reached today's limit for questions. More questions at {resetWords()}.</p>
      {:else}
        <div class="ask">
          <div class="f"><input bind:this={input} bind:value={text} type="text" maxlength="1000" aria-label="Your question about {sym}" placeholder="What do you want to know about {sym}?" onkeydown={(e) => e.key === 'Enter' && ask()} /><button class="btn go" disabled={asking} onclick={ask}>{asking ? 'Sending…' : 'Ask'}</button></div>
          <div class="st">
            {#each chips as s (s)}<button class="chip" onclick={() => ((text = s), input?.focus())}>{s}</button>{/each}
            <label class="fresh"><input type="checkbox" bind:checked={fresh} /> Also check the latest news on {sym}</label>
          </div>
          {#if askSaid}<p class="said" role="status">{askSaid}</p>{/if}
          <p class="note">Only you see your questions and their answers. An answer takes about a minute and never changes the research.{perDay ? ` A wallet can ask ${perDay} questions a day.` : ''}</p>
        </div>
      {/if}
      {#if mine && !asks.length}<p class="muted none">You have not asked about {sym} yet.</p>{/if}
      {#each asks as a (a.id)}
        <div class="answer" id="ask-{a.id}">
          <p class="q">{a.question}</p>
          <p class="faint asked">You asked {ddt(a.asked_at)}{a.fresh ? ' · with the latest news' : ''}</p>
          {#if a.state === 'done' && a.answer}
            <p class="a">{#each citeRefs(a.answer, a.sources) as part, k (k)}{#if 'text' in part}{part.text}{:else}{@render chip(part.src)}{/if}{/each}{#each a.answer_sources ?? [] as s, k (k)}{@render chip(s)}{/each}</p>
            {#if a.would_change?.length}<h4>What would change this answer</h4><ul>{#each a.would_change as w, j (j)}<li>{w}</li>{/each}</ul>{/if}
            {#if a.sources?.length}<h4>Sources</h4><ul>{#each a.sources as s, j (j)}<li>{tidy(s.claim)} <span class="faint">{#if safeUrl(s.url)}<a href={safeUrl(s.url)} target="_blank" rel="noopener noreferrer">{s.source}</a>{:else}{s.source}{/if}{s.date ? ', ' + day(s.date) : ''}</span></li>{/each}</ul>{/if}
            {#if a.gaps?.length}<h4>What Mandate could not find</h4><ul>{#each a.gaps as g, j (j)}<li>{g}</li>{/each}</ul>{/if}
          {:else if a.state === 'working'}<p class="muted">{a.retry_at ? `Mandate was busy, so it tries again at ${resetWords(a.retry_at)}.` : a.line || 'Mandate is answering. It usually takes about a minute.'} The answer appears here.</p>
          {:else}<p class="muted">Mandate could not answer this question. Ask it again.</p>
          {/if}
        </div>
      {/each}
{/snippet}

{#if band}
<section class="yours2" id="yours" aria-labelledby="h-yours">
  <header><h2 id="h-yours">Yours</h2><span class="only"><Icon name="wallet" />{app.signedIn ? 'Only you see this part' : 'For a signed-in wallet'}</span></header>
  {#if !app.signedIn}
    <div class="out"><span aria-hidden="true">{@html ART.wallet()}</span><p style="max-width:56ch;color:var(--ink-2)">Sign in with your wallet to see what you and your team's Squads treasury hold of {sym}. You can keep it on your list and ask your own questions. The research above is the same either way.</p><button class="btn go" onclick={() => app.openSignIn()}>Sign in with your wallet</button></div>
  {:else if mine === null}
    <div class="out" role="alert" style="grid-template-columns:minmax(0,1fr) auto"><p>Mandate could not read what is yours on {sym} just now.</p><button class="btn" onclick={() => ((mine = undefined), load(mint))}>Try again</button></div>
  {:else}
    <div class="cards" aria-busy={mine === undefined}>
      <div class="card"><p class="lab">Your holding</p>
        {#if mine === undefined}<p class="v faint">Reading your wallet…</p>
        {:else if mine.held && mine.held.value_usd != null}<p class="v">{usd(mine.held.value_usd)} of {sym}</p><p>{mine.held.amount != null ? `${amt(mine.held.amount)} ${sym}. ` : ''}{mine.held.share != null ? `${pct(mine.held.share)} of your wallet.` : ''}</p><p>{cap1(readWords(mine.held.read_at ?? mine.read_at))}.</p>
        {:else}<p class="v">You hold no {sym} in this wallet.</p><p>{mine.read_at ? `As ${readWords(mine.read_at)}.` : `${cap1(readWords(null))}.`}</p>{/if}
      </div>
      <div class="card"><p class="lab">Your list</p>
        {#if mine === undefined}<p class="v faint">Reading your list…</p>
        {:else}<p class="v">{onList ? 'On your list.' : 'Not on your list.'}</p><p><button class="lk" disabled={busy} onclick={() => list(!onList)}>{onList ? 'Remove from my list' : 'Add to my list'}</button></p>{/if}
        {#if said}<p role="alert">{said}</p>{/if}
      </div>
      {#each inTeams as t (t.id)}
        <div class="card team"><p class="lab">In your team's treasury</p><p class="v">{usd(t.value)} of {sym} in {t.name}</p>
          <p>{t.amount != null ? `${amt(t.amount)} ${sym}. ` : ''}{t.share != null ? `${pct(t.share)} of its treasury. ` : ''}{t.tie ?? ''}</p>
          <p><a href="/check/{t.squads}/coins">Open {t.name}'s treasury research</a></p>{#if t.readAt}<p>Read on {ddt(t.readAt)}.</p>{/if}</div>
      {:else}
        {#if teams !== undefined && (app.me?.teams?.length ?? 0) > 0}<div class="card"><p class="lab">Your teams</p><p class="v">None of your teams holds {sym}.</p><p><a href="/check">Open Squads</a></p></div>{/if}
      {/each}
      {#if mine?.anyway}
        <div class="card"><p class="lab">Research it anyway</p><p class="v">{mine.anyway.state === 'writing' ? `Mandate is researching ${sym} for you.` : mine.anyway.state === 'ready' ? 'The research you asked for is on this page.' : 'The research you asked for did not finish.'}</p>
          <p>You asked on {ddt(mine.anyway.asked_at)}. {#if mine.anyway.state !== 'writing' && mine.anyway.state !== 'ready'}<button class="lk" onclick={() => onanyway?.()}>Ask again</button>{/if}</p></div>
      {/if}
    </div>
    <PatternHit {mint} />
    {#if canDive || diveAgain}<div class="askbox"><h3 class="sub">A deep dive on {sym}</h3><p style="margin:10px 0 4px">{@render diveCtl()}</p></div>{/if}
    {#if closed}<div class="askbox"><h3 class="sub">Your questions about {sym}</h3><p class="faint" style="margin-top:8px">{closed}</p></div>{:else if subjectId}<div class="askbox">{@render questions()}</div>{/if}
  {/if}
</section>
{:else}
<section class="sec yours" id="yours" aria-label="Yours">
  <header><h2 class="h2">Yours</h2><span class="by">{app.signedIn ? 'Only you see this part' : 'For a signed-in wallet'}</span></header>
  {#if !app.signedIn}
    <div class="keepit"><span>Sign in with your wallet to see what you and your team's Squads treasury hold of {sym}. You can keep it on your list and ask your own questions. The research on this page is the same either way.</span><button class="btn" onclick={() => app.openSignIn()}>Sign in with your wallet</button></div>
  {:else}
    {#if mine === null}
      <div class="keepit" role="alert"><span>Mandate could not read what is yours on {sym} just now.</span><button class="btn" onclick={() => ((mine = undefined), load(mint))}>Try again</button></div>
    {:else}
    <dl class="mine" aria-busy={mine === undefined}>
      <div><dt>Your holding</dt><dd>
        {#if mine === undefined}<span class="faint">Reading your wallet…</span>
        {:else if mine.held && mine.held.value_usd != null}<b>{usd(mine.held.value_usd)}</b> of {sym}{mine.held.amount != null ? ` (${amt(mine.held.amount)} ${sym})` : ''}{mine.held.share != null ? `, ${pct(mine.held.share)} of your wallet` : ''}<small>{cap1(readWords(mine.held.read_at ?? mine.read_at))}.{since ? ` You were last here on ${ddt(since)}.` : ''}</small>
        {:else}You hold no {sym} in this wallet{mine.read_at ? `, as ${readWords(mine.read_at)}` : ''}.{/if}
      </dd></div>
      <div><dt>Your list</dt><dd>
        {#if mine === undefined}<span class="faint">Reading your list…</span>
        {:else if onList}On your list. <button class="lk" disabled={busy} onclick={() => list(false)}>Remove</button>
        {:else}Not on your list. <button class="lk" disabled={busy} onclick={() => list(true)}>Add to my list</button>{/if}
        {#if said}<small role="alert">{said}</small>{/if}
      </dd></div>
      {#each (teams ?? []).filter((t) => t.ok && t.value != null) as t (t.id)}
        <div><dt>In your team's treasury</dt><dd>
          <b>{usd(t.value)}</b> of {sym} in {t.name}{t.share != null ? `, ${pct(t.share)} of its treasury` : ''}
          {#if t.tie}<small>{t.tie}</small>{/if}
          <small><a class="lk" href="/check/{t.squads}/coins">Open {t.name}'s treasury research</a>{t.readAt ? ` · read on ${ddt(t.readAt)}` : ''}</small>
        </dd></div>
      {/each}
      {#if mine?.anyway}
        <div><dt>Research it anyway</dt><dd>
          {#if mine.anyway.state === 'writing'}Mandate is researching {sym} for you. It will appear on this page.
          {:else if mine.anyway.state === 'ready'}The research you asked for is on this page.
          {:else}The research you asked for did not finish. <button class="lk" onclick={() => onanyway?.()}>Ask again</button>{/if}
          <small>You asked on {ddt(mine.anyway.asked_at)}.</small>
        </dd></div>
      {:else if anyway}<div><dt>Research it anyway</dt><dd>Mandate leaves {sym} out for its thin market. <button class="lk" onclick={() => onanyway?.()}>Ask for it to be researched</button><small>It counts as one of your requests for the day.</small></dd></div>{/if}
      {#if canDive || diveAgain}
        <div><dt>A deep dive on {sym}</dt><dd>
          {#if few && dives.open && !queued && !dives.spent}<small class="few">Mandate has few facts on {sym}, so a deep dive may find little.</small>{/if}
          {@render diveCtl()}
        </dd></div>
      {/if}
    </dl>
    <PatternHit {mint} />
    {/if}
    {#if subjectId}{@render questions()}{/if}
  {/if}
</section>
{/if}

<style>
  .yours { background: var(--sunk); border-top: 2px solid var(--ink); border-radius: 0 0 var(--r) var(--r); padding: 4px 20px 22px; margin-top: 36px; scroll-margin-top: 80px; }
  .yours > header { border-bottom-color: var(--rule-2); padding-top: 12px; }
  .mine { margin: 6px 0 0; }
  .mine > div { display: grid; grid-template-columns: 150px minmax(0, 1fr); gap: 16px; padding: 12px 0; border-bottom: 1px solid var(--rule); }
  .mine dt { color: var(--ink-2); font-size: 14px; }
  .mine dd { margin: 0; font-size: 15.5px; }
  .mine .few { margin: 0 0 10px; color: var(--ink-3); }
  .dv { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; }
  .dv .left { color: var(--ink-3); font-size: 14px; }
  /* The research is fresh. The button stays in view, grey, until a new request is possible. */
  .dv .btn:disabled { background: var(--sunk); border-color: var(--rule); color: var(--ink-3); cursor: not-allowed; }
  .mine small { display: block; color: var(--ink-2); font-size: 13.5px; margin-top: 2px; }
  .lk { background: none; border: 0; padding: 0; font: inherit; color: var(--green); cursor: pointer; text-decoration: underline; text-underline-offset: 3px; }
  .keepit { display: flex; gap: 16px; align-items: center; justify-content: space-between; padding: 16px 0 0; }
  .keepit span { max-width: 62ch; color: var(--ink-2); }
  .sub { font: 600 13px var(--sans); color: var(--ink-2); margin: 22px 0 0; }
  .askbox .sub { font: 600 12px var(--sans); letter-spacing: 0.08em; text-transform: uppercase; color: var(--ink-3); margin: 0; }
  .ask { margin-top: 12px; }
  .ask .f { display: flex; gap: 8px; }
  .ask .f input { flex: 1; height: 44px; min-height: 44px; padding: 0 14px; border: 1px solid var(--rule-2); border-radius: var(--r); background: var(--sheet); color: var(--ink); font: inherit; min-width: 0; }
  .ask .f input:focus { outline: 0; border-color: var(--ink); box-shadow: 0 0 0 3px var(--green-wash); }
  .ask .st { display: flex; gap: 8px; flex-wrap: wrap; margin-top: 10px; align-items: center; }
  .fresh { display: inline-flex; gap: 6px; align-items: center; font-size: 14px; color: var(--ink-2); margin-left: 4px; }
  .said { margin-top: 10px; font-size: 14.5px; }
  .none { margin-top: 14px; }
  .answer { margin-top: 20px; padding: 18px 0 0; border-top: 1px solid var(--rule-2); scroll-margin-top: 80px; }
  .answer .q { font: 600 15px var(--sans); }
  .answer .asked { font-size: 13px; }
  .answer .a { font: 400 17px/1.55 var(--serif); margin-top: 8px; max-width: 68ch; white-space: pre-line; }
  .answer h4 { font: 600 13px var(--sans); color: var(--ink-2); margin: 16px 0 4px; }
  .cite { display: inline-block; margin-left: 5px; padding: 0 7px; border: 1px solid var(--rule-2); border-radius: 999px; font: 500 12px/20px var(--sans); color: var(--ink-2); vertical-align: 2px; text-decoration: none; white-space: nowrap; max-width: 100%; overflow: hidden; text-overflow: ellipsis; }
  a.cite:hover { color: var(--ink); border-color: var(--ink-3); }
  .answer ul { margin: 0; padding-left: 18px; color: var(--ink-2); font-size: 14.5px; line-height: 1.6; }
  @media (max-width: 860px) {
    .yours { padding: 4px 14px 18px; }
    .mine > div { grid-template-columns: 1fr; gap: 2px; }
    .keepit { flex-direction: column; align-items: flex-start; }
    .ask .f { flex-direction: column; }
  }
</style>
