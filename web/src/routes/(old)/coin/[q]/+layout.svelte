<!-- The coin page, /coin/{id} (a ticker or a mint): one read of GET /api/coin/{q} for all four tabs. The head (the
     coin's name, the verdict and its sub line, one primary action only when a condition broke), the meta line, the
     tabs with their counts, the tab, the panel (one fact or one condition; a bottom sheet on phone) and the footer.
     States: ready, writing, limit, thin and none (only Facts is open); dead (fails the market or listing rule, not researched), not_found and not_solana. -->
<script lang="ts">
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { Evidence, setEvidence } from '$lib/state/evidence.svelte';
  import type { FactFull } from '$lib/types';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import { short } from '$lib/format';
  import { ApiError } from '$lib/api';
  import { explorerTx } from '$lib/coin';
  import { getDesk, condLine, saidLower, ddt, ddy, dd, FOOT, type Desk } from '$lib/desk';
  import { CoinView, setCoinView } from '$lib/coinpage/view.svelte';
  import FactPanel from '$lib/coinpage/FactPanel.svelte';
  import CondPanel from '$lib/coinpage/CondPanel.svelte';
  import FactsTab from '$lib/coinpage/FactsTab.svelte';
  import '$lib/coinpage/coin.css';

  let { children } = $props();
  const q = $derived((page.params.q ?? '').trim());
  // svelte-ignore state_referenced_locally
  const ev = new Evidence('/api/coins/none/');
  setEvidence(ev);
  const v = new CoinView();
  setCoinView(v);

  $effect(() => {
    const want = q;
    v.q = want;
    v.loading = true;
    v.d = null;
    v.err = null;
    getDesk(want).then(
      (r) => {
        if (want !== q) return;
        v.d = r;
        if (r.facts_base) ev.team = r.facts_base;
        register(r);
        v.loading = false;
      },
      (e) => {
        if (want !== q) return;
        v.err = { line: 'Mandate could not open this coin just now.', sub: e instanceof ApiError && e.sentence ? e.sentence : 'Try again in a minute.' };
        v.loading = false;
      }
    );
  });

  // A number read from a stored answer with no stored fact opens the same way, under its negative fact number.
  function register(r: Desk) {
    for (const f of r.facts) {
      if (f.id || !f.response_hash) continue;
      ev.register({ id: -f.n, name: f.key, label: f.label, subject_label: r.symbol || short(r.mint), value: null, text_value: f.display, unit: '', display: f.display,
        as_of: f.as_of ?? '', source: 'coingecko', endpoint: f.where ?? null, fetched_at: f.as_of, response_hash: f.response_hash, json_path: null,
        formula: null, worked: null, parents: [], slot: null } as FactFull);
    }
  }

  const d = $derived(v.d);
  // a coin opened from a wallet carries the symbol the wallet showed (?as=BET), so an address never stands in for its name
  const hint = $derived((page.url.searchParams.get('as') ?? '').trim().slice(0, 16));
  const sym = $derived(d?.symbol || hint || (d?.mint ? short(d.mint) : q.length > 20 ? short(q) : q.toUpperCase().replace(/^\$/, '')));
  const found = $derived(!!d && d.state !== 'not_found' && d.state !== 'not_solana' && d.state !== 'dead');
  const busy = $derived(!!d && found && d.state !== 'ready');
  const title = $derived(found && d ? `${sym}${d.name ? ' · ' + d.name : ''}` : sym);
  const note = $derived(d?.note ?? null);
  const call = $derived(note?.call ?? null);
  const broken = $derived(d?.conditions.filter((c) => c.state === 'broken') ?? []);
  const fatal = $derived(broken.find((c) => c.severity === 'fatal' && call && !call.stands) ?? null);
  const tab = $derived.by(() => {
    const r = page.route.id ?? '';
    return r.includes('/facts') ? 'facts' : r.includes('/conditions') ? 'conditions' : r.includes('/calls') ? 'calls' : 'call';
  });

  const verdict = $derived.by(() => {
    if (v.err) return v.err.line;
    if (!d) return `Opening ${sym}.`;
    switch (d.state) {
      case 'not_found': return `Mandate cannot find a Solana coin called ${sym}.`;
      case 'not_solana': return `${sym} is not a coin on Solana.`;
      case 'dead': return d.line ?? `Mandate does not research ${sym}.`;
      case 'writing': return `Mandate is writing its note on ${sym}. It takes about a minute.`;
      case 'thin': return `Mandate found too few facts on ${sym} to write a note.`;
      case 'limit': case 'none': return `Mandate has the facts on ${sym}, and no note yet.`;
    }
    if (fatal && call?.off_since) return `Mandate's call on ${sym} no longer stands. A condition it depends on broke on ${dd(call.off_since)}.`;
    if (call) return `Mandate says ${sym} will end the week ${saidLower(call)}.`;
    return `Mandate's note on ${sym}.`;
  });
  const sub = $derived.by(() => {
    if (v.err) return v.err.sub;
    if (!d) return '';
    switch (d.state) {
      case 'not_found': return "Check the spelling, or paste the coin's address instead. Your wallet shows the address beside the coin.";
      case 'dead': return deadSub(d);
      case 'not_solana': return 'Mandate only writes about coins on Solana. Paste a Solana coin\'s address, or look up another coin.';
      case 'writing': return 'The facts are in, and you can read them now. The call, the case for and against, and the conditions appear here when the note is written. You can leave and come back.';
      case 'thin': return 'A note needs numbers Mandate can check again every day. The facts it did find are below, with what it could not check.';
      case 'limit': return `${d.line ?? ''} The facts below are ready now.`.trim();
      case 'none': return 'The facts below are ready now.';
    }
    if (fatal) {
      const k = fatal.checks[fatal.checks.length - 1];
      return `${fatal.text.replace(/\.$/, '')}: it was ${k?.display ?? fatal.now} on ${fatal.persistence} ${fatal.persistence === 1 ? 'check' : 'checks'} in a row, and the limit is ${fatal.limit_text}. The call was "${saidLower(call)}".`;
    }
    return [note?.headline ?? '', condLine(d.conditions)].filter(Boolean).join(' ');
  });
  const first = $derived(fatal ?? broken[0] ?? null);

  function deadSub(x: NonNullable<typeof d>): string {
    const r = x.rules;
    if (x.rule === 'delisted' || !r) return 'CoinGecko onchain no longer lists it.';
    const usd = (n: number) => '$' + Math.round(n).toLocaleString('en-US');
    const t = x.trades_24h ?? 0;
    return `${t} ${t === 1 ? 'trade' : 'trades'} in the last 24 hours (Mandate needs ${r.min_trades_24h}) and ${usd(x.pool_usd ?? 0)} in its pools (it needs ${usd(r.min_pool_usd)}).`;
  }

  const TABS = [['call', 'The call', ''], ['facts', 'Facts', '/facts'], ['conditions', 'Conditions', '/conditions'], ['calls', 'Past calls', '/calls']] as const;
  const count = (t: string) => (!d || busy ? 0 : t === 'facts' ? d.facts.length : t === 'conditions' ? d.conditions.length : t === 'calls' ? d.versions.length : 0);

  const panelTitle = $derived.by(() => {
    if (!v.panel || !d) return 'Detail';
    if (v.panel.kind === 'fact') return `Fact ${v.panel.n}`;
    return `Condition ${v.panel.n} of ${d.conditions.length}`;
  });
  function closePanel() {
    if ((page.route.id ?? '').endsWith('/conditions/[n]')) goto(`${v.base}/conditions`, { noScroll: true, keepFocus: true });
    v.panel = null;
  }
</script>

<svelte:head><meta name="robots" content="noindex" /></svelte:head>

{#snippet actions()}
  {#if first}
    <a class="btn lg" href={`${v.base}/conditions/${first.n}`}><Icon name="look" />See what broke</a>
  {:else if d && !found}
    <a class="btn lg" href="/"><Icon name="look" />Look up another coin</a>
  {/if}
{/snippet}

{#snippet panel()}
  <div class="coinp cpanel">
    {#if v.panel?.kind === 'fact'}<FactPanel n={v.panel.n} />{:else if v.panel?.kind === 'cond'}<CondPanel n={v.panel.n} />{/if}
  </div>
{/snippet}

<PublicFrame title="{title} · Mandate">
  <Screen {title} pin={!!first || (!!d && !found)} {verdict} {sub}
    acts={first || (d && !found) ? actions : undefined}
    panel={v.panel && d ? panel : undefined} {panelTitle} panelKey={v.panel ? `${v.panel.kind}${v.panel.n}` : null} onclose={closePanel}>
    <div class="coinp">
      {#if v.loading}
        <section class="sheet" aria-busy="true"><div class="sk"><span class="skel" style="width:40%;height:20px"></span><span class="skel" style="width:70%;height:14px"></span><span class="skel" style="height:40px"></span></div></section>
      {:else if d && d.state === 'dead'}
        {#if d.rules}<p class="muted" style="max-width:62ch">Mandate researches a coin only while it has a live market on CoinGecko onchain: at least {d.rules.min_trades_24h} trades in the last 24 hours and ${Math.round(d.rules.min_pool_usd).toLocaleString('en-US')} in its pools.</p>{/if}
      {:else if d && !found}
        <p class="muted" style="max-width:62ch">Mandate looks a coin up by its name or its address, and needs two sources to agree on which coin it is. A name that only looks similar is never used.</p>
      {:else if d}
        <div class="meta">
          {#if d.price}<span>Price <b>{d.price.display}</b></span>{/if}
          {#if d.vs_bench_7d && !busy}<span>Last 7 days <b>{d.vs_bench_7d.words}</b></span>{/if}
          <span>Address <span class="addr">{short(d.mint)}</span></span>
          {#if note}
            <span>Note written {ddt(note.written_at)} · version {note.version}{#if note.tx} · fingerprint on Solana <a class="fp" href={explorerTx(note.tx)} target="_blank" rel="noopener noreferrer">{short(note.tx)}</a>{:else if note.fingerprint} · fingerprint not on Solana yet{/if}</span>
            {#if note.version > 1}<a href={`${v.base}/calls`}>Earlier versions ({note.version - 1})</a>{/if}
          {:else if d.facts_at}
            <span>Facts gathered {ddt(d.facts_at)}</span>
          {/if}
        </div>
        <nav class="tabs" aria-label={sym}>
          {#each TABS as [id, label, path] (id)}
            {#if busy && id !== 'facts'}
              <span class="tab" aria-disabled="true" style="opacity:.5">{label}</span>
            {:else}
              <a class="tab" href={v.base + path} aria-current={(busy ? 'facts' : tab) === id ? 'page' : undefined}>{label}{#if count(id)} <span class="ct" class:bad={id === 'conditions' && broken.length > 0}>{count(id)}</span>{/if}</a>
            {/if}
          {/each}
        </nav>
        {#if busy}<FactsTab />{:else}{@render children()}{/if}
        <p class="foot5">{FOOT}<br />{#if d.record_since}Mandate's record on {sym} starts on {ddy(d.record_since)}.{:else}Mandate has written no note on {sym} yet.{/if} Mandate writes its notes with AI, from the facts on this page only, and code checks every number in them.</p>
      {/if}
    </div>
  </Screen>
</PublicFrame>

<style>
  .sk { display: grid; gap: 10px; padding: 18px; }
</style>
