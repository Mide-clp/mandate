<!--
  AskBox: Ask Mandate on the asset page (migration 0062). A question box, four starter questions that fill it, an
  optional second asset to compare with (searched among the assets on record), and Fresh web research, on by default.
  Above Ask, the cost in one line: about what a question of this shape costs, from today's Asks budget, and never more
  than its cap; it changes with the toggle and the compare choice. Nothing runs or spends until Ask is pressed. When
  Asks are off, or the budget cannot pay for one question, the box stays and a plain line says why, with the way to
  Settings; Ask is then unavailable with that reason.
  Props: quote (GET /api/subjects/{id}/asks quote, null while it loads), assets (the ones you may compare with, this
  asset left out), open (a question about this asset is still being answered), name (the asset, for the copy), onask
  (resolves true once queued, and the box clears).
  Hooks: [data-component="AskBox"], [data-cost], [data-asks-off], [data-starter], [data-compare-picked].
-->
<script lang="ts">
  import { who } from '#lib/mandate/me.svelte';
  import { session } from '#lib/api/session.svelte';
  import Button from '#lib/components/Button.svelte';
  import Toggle from '#lib/screens/settings/controls/Toggle.svelte';
  import { STARTERS, shapeOf, usd, type AskInput, type AskQuote } from './asks';

  type Pick = { id: string; name: string; kind: string };
  let { quote, assets, open = false, name, onask }: {
    quote: AskQuote | null; assets: Pick[]; open?: boolean; name: string; onask: (input: AskInput) => Promise<boolean>;
  } = $props();

  const MAX = 1000;
  const uid = $props.id();
  let question = $state('');
  let fresh = $state(true);
  let picked = $state<Pick | null>(null);
  let find = $state('');
  let pending = $state(false);
  let box = $state<HTMLTextAreaElement>();
  let finder = $state<HTMLInputElement>();

  const length = $derived(question.trim().length);
  const estimate = $derived(quote ? quote.estimates[shapeOf(fresh, !!picked)] ?? null : null);
  const cap = $derived(quote ? (fresh ? quote.cap_fresh_usd : quote.cap_usd) : null);
  const left = $derived(quote && quote.left_usd !== null && quote.budget_usd !== null ? `; ${usd(quote.left_usd)} of ${usd(quote.budget_usd)} left today` : '');
  // People never see what a question costs before it runs or what is left of a day's allowance: one neutral line.
  const limit = $derived(session.asksLimit ?? 5);
  const used = $derived(session.asksToday !== null && session.asksToday >= limit);
  const cost = $derived(used ? `You have asked ${limit} questions today. Ask again after 00:00 UTC.` : who.admin ? `A wallet can ask ${limit} questions a day.` : '');
  $effect(() => { void left; void cap; });
  const where = $derived(quote && (quote.budget_usd !== null && (quote.budget_usd <= 0 || (quote.left_usd ?? 0) < quote.cap_usd)) ? '/research/platform/settings#controls' : '/research/platform/settings#asks');
  const matches = $derived.by(() => {
    const q = find.trim().toLowerCase();
    if (!q) return [];
    return assets.filter((a) => a.name.toLowerCase().includes(q)).slice(0, 6);
  });
  const why = $derived(
    used ? `You have asked ${limit} questions today. Ask again after 00:00 UTC.`
      : !quote ? (who.admin ? 'Reading whether a question can be asked.' : 'One moment.')
      : !quote.ready ? (quote.enabled === false ? 'Mandate is not taking questions right now.' : 'Mandate is not taking questions right now. Ask again after 00:00 UTC.')
      : open ? `A question about ${name} is still being answered; ask the next one once it lands.`
      : !length ? 'Type a question first.'
      : length > MAX ? `Shorten the question to ${MAX.toLocaleString('en-US')} characters or fewer.`
      : undefined,
  );

  function starter(key: string, text: string) {
    question = text;
    if (key === 'compare' && !picked) queueMicrotask(() => finder?.focus());
    else queueMicrotask(() => box?.focus());
  }
  function choose(a: Pick) { picked = a; find = ''; }
  async function ask() {
    if (why || pending) return;
    pending = true;
    try {
      const ok = await onask({ question: question.trim(), compare_subject_id: picked?.id, fresh });
      if (ok) { question = ''; picked = null; }
    } finally { pending = false; }
  }
</script>

<div class="ask" data-component="AskBox">
  {#if quote && !quote.ready}
    <p class="t-body off" data-asks-off>Mandate is not taking questions right now.{quote?.enabled === false ? '' : ' Ask again after 00:00 UTC.'}{#if who.admin}{' '}<a href={where}>Open Settings</a>{/if}</p>
  {/if}
  <div class="field">
    <div class="lab">
      <label class="t-label" for={`${uid}-q`}>Your question about {name}</label>
      <span class="t-caption count" class:over={length > MAX}>{length.toLocaleString('en-US')} of {MAX.toLocaleString('en-US')}</span>
    </div>
    <textarea id={`${uid}-q`} bind:this={box} class="q t-body" rows="3" bind:value={question} aria-describedby={`${uid}-cost`}
      placeholder="For example: compare the upside with the downside risk"></textarea>
  </div>
  <div class="starters" role="group" aria-label="Starter questions">
    {#each STARTERS as s (s.key)}
      <button type="button" class="chip t-secondary" data-starter={s.key} onclick={() => starter(s.key, who.admin ? s.text : s.plain ?? s.text)}>{s.label}</button>
    {/each}
  </div>
  <div class="opts">
    <div class="cmp">
      <label class="t-label" for={`${uid}-c`}>Compare with</label>
      {#if picked}
        <p class="picked t-body" data-compare-picked>{picked.name} <Button variant="link" onclick={() => (picked = null)}>Remove</Button></p>
      {:else}
        <input id={`${uid}-c`} bind:this={finder} class="find t-body" type="search" autocomplete="off" placeholder="Search your coins"
          bind:value={find} aria-describedby={`${uid}-ch`} />
        <span class="t-caption hint" id={`${uid}-ch`}>Optional: a second coin to set against this one.</span>
        {#if find.trim()}
          <ul class="hits" aria-label={who.admin ? 'Matching assets' : 'Matching coins'}>
            {#each matches as a (a.id)}
              <li><button type="button" class="hit t-body" onclick={() => choose(a)}>{a.name}<span class="t-caption kind">{a.kind}</span></button></li>
            {:else}
              <li class="t-secondary none">{who.admin ? 'No asset on record matches.' : 'None of your coins match.'}</li>
            {/each}
          </ul>
        {/if}
      {/if}
    </div>
    <div class="fresh">
      <Toggle label="Fresh web research" checked={fresh} onchange={(v) => (fresh = v)} />
      <span class="t-caption">{who.admin ? (fresh ? 'At most two web searches, then the stored data.' : 'Only what is already stored.') : fresh ? `Also checks the latest news on ${name}.` : `Uses Mandate's research on ${name} only.`}</span>
    </div>
  </div>
  <div class="foot">
    <p class="t-secondary cost" id={`${uid}-cost`} data-cost={estimate ?? undefined}>{cost}</p>
    {#if who.known && !who.wallet}<Button variant="primary" onclick={() => { location.href = '/?signin=1'; }}>Sign in to ask</Button>
    {:else}<Button variant="primary" pending={pending} pendingLabel="Asking..." unavailable={why} onclick={ask}>Ask</Button>{/if}
  </div>
</div>

<style>
  .ask { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-4); padding: var(--size-4); border: 1px solid var(--border); border-radius: var(--radius-lg); background: var(--bg-app); min-width: 0; }
  .off { margin: 0; padding: var(--size-3) var(--size-4); border-left: 3px solid var(--border-strong); background: var(--bg-subtle); border-radius: var(--radius-md); }
  .off a { color: var(--fg); text-decoration: underline; text-underline-offset: 3px; }
  .off a:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .field { display: grid; gap: var(--size-2); }
  .lab { display: flex; justify-content: space-between; align-items: baseline; gap: var(--size-3); }
  .count { color: var(--fg-muted); }
  .count.over { color: var(--fg-danger); }
  .q { width: 100%; min-height: calc(var(--size-8) * 3); padding: var(--size-2) var(--size-3); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg); resize: vertical; }
  .q:focus-visible, .find:focus-visible { outline: 2px solid var(--ring); outline-offset: 1px; }
  .starters { display: flex; flex-wrap: wrap; gap: var(--size-2); }
  .chip { min-height: var(--size-8); padding: 0 var(--size-3); border: 1px solid var(--border); border-radius: var(--radius-pill); background: var(--bg-subtle); color: var(--fg); cursor: pointer; }
  .chip:hover { border-color: var(--border-strong); }
  .chip:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  @media (width < 1024px) { .chip { min-height: var(--row-touch, 44px); } }
  .opts { display: grid; gap: var(--size-4); grid-template-columns: minmax(0, 1fr); }
  @media (width >= 1024px) { .opts { grid-template-columns: minmax(0, 3fr) minmax(0, 2fr); align-items: start; } }
  .cmp { display: grid; gap: var(--size-2); min-width: 0; position: relative; }
  .find { height: var(--size-8); padding: 0 var(--size-3); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg); width: 100%; }
  @media (width < 1024px) { .find { height: var(--row-touch, 44px); } }
  .hint { color: var(--fg-muted); }
  .picked { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); margin: 0; }
  .hits { display: grid; margin: 0; padding: 0; list-style: none; border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); }
  .hit { display: flex; justify-content: space-between; gap: var(--size-3); width: 100%; min-height: var(--size-8); padding: var(--size-1) var(--size-3); text-align: left; color: var(--fg); cursor: pointer; border-bottom: 1px solid var(--border-subtle); }
  .hit:hover { background: var(--bg-subtle); }
  .hit:focus-visible { outline: 2px solid var(--ring); outline-offset: -2px; }
  .kind { color: var(--fg-muted); }
  .none { padding: var(--size-2) var(--size-3); margin: 0; }
  .fresh { display: grid; gap: var(--size-1); justify-items: start; }
  .fresh .t-caption { color: var(--fg-muted); }
  .foot { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--size-3); padding-top: var(--size-3); border-top: 1px solid var(--border-subtle); }
  .cost { margin: 0; color: var(--fg); }
</style>
