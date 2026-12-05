<!-- The coin page, /coin/{id} (a ticker or a mint): one read of GET /api/coins/{q} for all four tabs. The head (the
     coin, the core's sentence and sub, one action), the address and times, then the tabs: The call, Facts, Conditions,
     Past calls. States: note, measures (no call yet: its numbers now), writing, not_found, not_solana. Every number
     opens where it came from, in the coin's own scope (facts_base). -->
<script lang="ts">
  import { page } from '$app/state';
  import { Evidence, setEvidence } from '$lib/state/evidence.svelte';
  import type { FactFull } from '$lib/types';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import { short, day, hhmm } from '$lib/format';
  import { ApiError } from '$lib/api';
  import { getCoin, conditionHref, type CoinPage } from '$lib/coin';
  import CoinTabs from '$lib/coinpage/CoinTabs.svelte';
  import { CoinView, setCoinView } from '$lib/coinpage/view.svelte';
  import { measureId } from '$lib/coinpage/facts';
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
    v.p = null;
    v.err = null;
    getCoin(want).then(
      (r) => {
        if (want !== q) return;
        v.p = r;
        if (r.facts_base) ev.team = r.facts_base;
        registerMeasures(r);
        v.loading = false;
      },
      (e) => {
        if (want !== q) return;
        v.err = { line: 'Mandate could not open this coin just now.', sub: e instanceof ApiError && e.sentence ? e.sentence : 'Try again in a minute.' };
        v.loading = false;
      }
    );
  });

  // A number the daily collection or this page took from CoinGecko has no stored fact: it is registered here with a
  // negative id, so it opens the same way, with its CoinGecko answer.
  function registerMeasures(r: CoinPage) {
    r.measures.forEach((m, i) => {
      if (m.why || !m.response_hash) return;
      ev.register({ id: measureId(i), name: m.id, label: m.label, subject_label: r.symbol || short(r.mint), value: m.value, text_value: m.text ?? null, unit: m.unit, display: m.display,
        as_of: m.as_of ?? '', source: 'coingecko', endpoint: m.endpoint ?? null, fetched_at: m.as_of, response_hash: m.response_hash, json_path: m.json_path ?? null,
        formula: m.how ?? null, worked: null, parents: [], slot: null } as FactFull);
    });
  }

  const p = $derived(v.p);
  const sym = $derived(p?.symbol || (p?.mint ? short(p.mint) : q.toUpperCase()));
  const note = $derived(p?.note ?? null);
  const found = $derived(!!p && p.state !== 'not_found' && p.state !== 'not_solana');
  const title = $derived(found && p ? `${sym}${p.name ? ' · ' + p.name : ''}` : sym);
  const brokenN = $derived(note?.conditions.find((c) => c.state === 'broken')?.n);
  const written = (iso: string | null) => (iso ? `${day(iso)}, ${hhmm(iso)} UTC` : '');
  const tab = $derived.by(() => {
    const r = page.route.id ?? '';
    return r.endsWith('/facts') ? 'facts' : r.endsWith('/conditions') ? 'conditions' : r.endsWith('/calls') ? 'calls' : 'call';
  });
</script>

<svelte:head><meta name="robots" content="noindex" /></svelte:head>

{#snippet actions()}
  {#if brokenN != null}
    <a class="btn lg" href={conditionHref(q, brokenN)}><Icon name="look" />See what changed</a>
  {:else if found}
    <a class="btn lg alt" href="/wallet"><Icon name="wallet" />Check a wallet that holds {sym}</a>
  {:else if p || v.err}
    <a class="btn lg alt" href="/"><Icon name="look" />Look up another coin</a>
  {/if}
{/snippet}

<PublicFrame title="{title} · Mandate">
  <Screen {title} pin={!!p}
    verdict={v.err ? v.err.line : p ? p.sentence : `Opening ${q.toUpperCase()}.`}
    sub={v.err ? v.err.sub : p ? p.sub : ''}
    acts={p || v.err ? actions : undefined}>
    {#if v.loading}
      <section class="sheet" aria-busy="true"><div class="sk"><span class="skel" style="width:40%;height:20px"></span><span class="skel" style="width:70%;height:14px"></span><span class="skel" style="height:40px"></span></div></section>
    {:else if p && !found}
      <p class="muted" style="max-width:62ch">Mandate only writes about coins on Solana it can check on CoinGecko. It looks at holders, the share of the 10 largest wallets, money in pools, trading and price.</p>
    {:else if p}
      <div class="meta">
        <span>Address <span class="addr">{short(p.mint)}</span></span>
        {#if note?.written_at}<span>Written {written(note.written_at)}</span>{:else if p.measures_at}<span>Checked {written(p.measures_at)}</span>{/if}
        <span>Data by CoinGecko API</span>
      </div>
      <CoinTabs {q} cur={tab} />
      <div class="coinp">{@render children()}</div>
      <p class="faint" style="font-size:13px;margin-top:var(--s4)">Times are UTC · Data by CoinGecko API{#if note} · Mandate writes its notes with AI, and code checks every number in them against CoinGecko{/if}</p>
    {/if}
  </Screen>
</PublicFrame>

<style>
  .meta { display: flex; flex-wrap: wrap; gap: 6px 16px; align-items: center; font-size: 13px; color: var(--ink-soft); margin: -8px 0 var(--s4); }
  .meta .addr { font-size: 12px; }
  .sk { display: grid; gap: 10px; padding: 18px; }
</style>
