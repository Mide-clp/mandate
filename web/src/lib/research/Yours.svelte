<!-- Yours: the one part of a coin's page that differs by person. What this wallet holds, whether the coin is on its
     list, and its own questions with their answers. Everything outside this section is the same for everyone. -->
<script lang="ts">
  import { ApiError } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import { getList, addToList, removeFromList } from '$lib/list';
  import { getHoldings, lastVisit } from '$lib/holdings';
  import { usd, pct } from '$lib/format';
  import { dd, ddt } from '$lib/desk';
  import { getAsks, getSession, postAsk, type Ask, type Session } from './api';
  import { safeUrl } from './words';

  let { sym, mint, subjectId, anyway = false, onanyway }: { sym: string; mint: string; subjectId: string | null; anyway?: boolean; onanyway?: () => void } = $props();

  let held = $state<{ value: number | null; share: number | null } | null | undefined>(undefined);
  let onList = $state<{ since: string } | null | undefined>(undefined);
  let busy = $state(false);
  let said = $state('');
  let asks = $state<Ask[]>([]);
  let open = $state(true);
  let sess = $state<Session | null>(null);
  let text = $state('');
  let fresh = $state(false);
  let asking = $state(false);
  let askSaid = $state('');
  let input = $state<HTMLInputElement>();
  let timer: ReturnType<typeof setTimeout> | undefined;
  const since = $derived(app.wallet ? lastVisit(app.wallet) : null);
  const used = $derived(sess?.asks_limit != null && sess.asks_today != null && sess.asks_today >= sess.asks_limit);

  function loadAsks(id: string) {
    clearTimeout(timer);
    getAsks(id).then(
      (l) => {
        if (id !== subjectId) return;
        asks = l.asks ?? [];
        open = l.quote ? l.quote.enabled && l.quote.ready : true;
        // an answer being written arrives on its own
        if (asks.some((a) => a.status === 'queued' || a.status === 'running')) timer = setTimeout(() => loadAsks(id), 8000);
      },
      () => {}
    );
  }
  $effect(() => {
    const w = app.wallet, m = mint, id = subjectId;
    held = undefined;
    onList = undefined;
    asks = [];
    if (!w || !m) return;
    getHoldings(w, null).then(
      (h) => {
        const row = [...h.judged, ...h.listed].find((x) => x.mint === m);
        held = row ? { value: row.value_usd, share: row.share } : null;
      },
      () => (held = null)
    );
    getList().then((l) => { const row = l.rows.find((x) => x.mint === m); onList = row ? { since: row.added_at } : null; }, () => (onList = null));
    getSession().then((s) => (sess = s), () => {});
    if (id) loadAsks(id);
    return () => clearTimeout(timer);
  });

  async function list(add: boolean) {
    if (busy) return;
    busy = true;
    said = '';
    try {
      const l = add ? await addToList(mint) : await removeFromList(mint);
      const row = l.rows.find((x) => x.mint === mint);
      onList = row ? { since: row.added_at } : null;
    } catch (e) {
      said = e instanceof ApiError && e.sentence ? e.sentence : 'Your list was not changed. Try again in a minute.';
    }
    busy = false;
  }
  async function ask() {
    const q = text.trim();
    if (!q || !subjectId) return input?.focus();
    asking = true;
    askSaid = '';
    try {
      await postAsk(subjectId, q, fresh);
      text = '';
      askSaid = 'Question sent. The answer will appear here.';
      loadAsks(subjectId);
      getSession().then((s) => (sess = s), () => {});
    } catch (e) {
      askSaid = e instanceof ApiError && e.status === 429 ? 'You can ask again after 00:00 UTC.' : 'Mandate could not take the question just now. Try again in a minute.';
    }
    asking = false;
  }
  const stateOf = (a: Ask) => (a.status === 'done' && a.answer ? 'done' : a.status === 'failed' || a.status === 'cancelled' ? 'unfinished' : 'working');
</script>

<section class="sec yours" id="yours" aria-label="Yours">
  <header><h2 class="h2">Yours</h2><span class="by">{app.signedIn ? 'Only you see this part' : 'For a signed-in wallet'}</span></header>
  {#if !app.signedIn}
    <div class="keepit"><span>Sign in with your wallet to see what you hold of {sym}, keep it on your list and ask your own questions. The research on this page is the same either way.</span><button class="btn" onclick={() => app.openSignIn()}>Sign in with your wallet</button></div>
  {:else}
    <dl class="mine">
      <div><dt>Your holding</dt><dd>
        {#if held === undefined}<span class="faint">Reading your wallet…</span>
        {:else if held && held.value != null}<b>{usd(held.value)}</b> of {sym}{held.share != null ? `, ${pct(held.share)} of your wallet` : ''}{#if since}<small>You were last here on {ddt(since)}.</small>{/if}
        {:else}You hold no {sym} in this wallet.{/if}
      </dd></div>
      <div><dt>Your list</dt><dd>
        {#if onList === undefined}<span class="faint">Reading your list…</span>
        {:else if onList}On your list since {dd(onList.since)}. <button class="lk" disabled={busy} onclick={() => list(false)}>Remove</button>
        {:else}Not on your list. <button class="lk" disabled={busy} onclick={() => list(true)}>Add to my list</button>{/if}
        {#if said}<small role="alert">{said}</small>{/if}
      </dd></div>
      {#if anyway}<div><dt>Research it anyway</dt><dd>Mandate leaves {sym} out for its thin market. <button class="lk" onclick={() => onanyway?.()}>Ask for it to be researched</button><small>It counts as one of your requests for the day.</small></dd></div>{/if}
    </dl>
    {#if subjectId}
      <h3 class="sub">Your questions about {sym}</h3>
      {#if used}
        <p class="muted">You can ask again after 00:00 UTC.</p>
      {:else if !open}
        <p class="muted">Mandate cannot take questions just now. Try again later.</p>
      {:else}
        <div class="ask">
          <div class="f"><input bind:this={input} bind:value={text} type="text" maxlength="1000" aria-label="Your question about {sym}" placeholder="What do you want to know about {sym}?" onkeydown={(e) => e.key === 'Enter' && ask()} /><button class="btn go" disabled={asking} onclick={ask}>{asking ? 'Sending…' : 'Ask'}</button></div>
          <div class="st">
            {#each ['What would break the case?', `Is now a good time to buy ${sym}?`, 'What changed this week?'] as s (s)}<button class="chip" onclick={() => ((text = s), input?.focus())}>{s}</button>{/each}
            <label class="fresh"><input type="checkbox" bind:checked={fresh} /> Also check the latest news on {sym}</label>
          </div>
          {#if askSaid}<p class="said" role="status">{askSaid}</p>{/if}
          <p class="note">Only you see your questions and their answers. An answer takes about a minute and never changes the research.</p>
        </div>
      {/if}
      {#if !asks.length}<p class="muted none">You have not asked about {sym} yet.</p>{/if}
      {#each asks as a (a.id)}
        {@const st = stateOf(a)}
        <div class="answer" id="ask-{a.id}">
          <p class="q">{a.question}</p>
          <p class="faint asked">You asked {ddt(a.created_at)}{a.fresh ? ' · with the latest news' : ''}</p>
          {#if st === 'working'}<p class="muted">Mandate is working on your answer. It will appear here.</p>
          {:else if st === 'unfinished'}<p class="muted">Mandate could not answer this question. Ask it again.</p>
          {:else if a.answer}
            <p class="a">{a.answer.answer}</p>
            {#if a.answer.would_change?.length}<h4>What would change this answer</h4><ul>{#each a.answer.would_change as w, j (j)}<li>{w}</li>{/each}</ul>{/if}
            {#if a.answer.sources?.length}<h4>Sources</h4><ul>{#each a.answer.sources as s, j (j)}<li>{s.claim} <span class="faint">{#if safeUrl(s.url)}<a href={safeUrl(s.url)} target="_blank" rel="noopener noreferrer">{s.source}</a>{:else}{s.source}{/if}{s.date ? ', ' + s.date : ''}</span></li>{/each}</ul>{/if}
            {#if a.answer.gaps?.length}<h4>What Mandate could not find</h4><ul>{#each a.answer.gaps as g, j (j)}<li>{g}</li>{/each}</ul>{/if}
          {/if}
        </div>
      {/each}
    {/if}
  {/if}
</section>

<style>
  .yours { background: var(--sunk); border-top: 2px solid var(--ink); border-radius: 0 0 var(--r) var(--r); padding: 4px 20px 22px; margin-top: 36px; scroll-margin-top: 80px; }
  .yours > header { border-bottom-color: var(--rule-2); padding-top: 12px; }
  .mine { margin: 6px 0 0; }
  .mine > div { display: grid; grid-template-columns: 150px minmax(0, 1fr); gap: 16px; padding: 12px 0; border-bottom: 1px solid var(--rule); }
  .mine dt { color: var(--ink-2); font-size: 14px; }
  .mine dd { margin: 0; font-size: 15.5px; }
  .mine small { display: block; color: var(--ink-2); font-size: 13.5px; margin-top: 2px; }
  .lk { background: none; border: 0; padding: 0; font: inherit; color: var(--green); cursor: pointer; text-decoration: underline; text-underline-offset: 3px; }
  .keepit { display: flex; gap: 16px; align-items: center; justify-content: space-between; padding: 16px 0 0; }
  .keepit span { max-width: 62ch; color: var(--ink-2); }
  .sub { font: 600 13px var(--sans); color: var(--ink-2); margin: 22px 0 0; }
  .ask { margin-top: 12px; }
  .ask .f { display: flex; gap: 8px; }
  .ask .f input { flex: 1; height: 44px; padding: 0 14px; border: 1px solid var(--rule-2); border-radius: var(--r); background: var(--sheet); color: var(--ink); font: inherit; min-width: 0; }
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
  .answer ul { margin: 0; padding-left: 18px; color: var(--ink-2); font-size: 14.5px; line-height: 1.6; }
  @media (max-width: 860px) {
    .yours { padding: 4px 14px 18px; }
    .mine > div { grid-template-columns: 1fr; gap: 2px; }
    .keepit { flex-direction: column; align-items: flex-start; }
    .ask .f { flex-direction: column; }
  }
</style>
