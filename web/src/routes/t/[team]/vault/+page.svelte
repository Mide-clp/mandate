<!-- S05 Treasury. "What you hold": the three-figure tray, the treasury as one bar (neutral greys; only the slice over
     the limit is red), the same bar every few hours since yesterday, and one row per token. Choosing a token opens
     it in the panel with both of its prices, each opening the CoinGecko answer it came from. "Who can sign": the
     members and the agent, as read from Solana. The panel is closed until something is chosen. -->
<script lang="ts">
  import Help from '$lib/ui/Help.svelte';
  import { api, send, ApiError } from '$lib/api';
  import { getTeam } from '$lib/state/team.svelte';
  import { getEvidence } from '$lib/state/evidence.svelte';
  import { Resource } from '$lib/state/resource.svelte';
  import { useScreen } from '$lib/ui/screen.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Stage from '$lib/ui/Stage.svelte';
  import Loading from '$lib/ui/Loading.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import Fig from '$lib/ui/Fig.svelte';
  import Word from '$lib/ui/Word.svelte';
  import Seats from '$lib/ui/Seats.svelte';
  import Signature from '$lib/ui/Signature.svelte';
  import CompositionBar from '$lib/vault/CompositionBar.svelte';
  import SnapStrip from '$lib/vault/SnapStrip.svelte';
  import { usd, pct, num, hhmm, day, short, price as fmtPrice } from '$lib/format';
  import { plain, ruleName, lineKind, valueText } from '$lib/words';
  import type { Holding, Line, Snapshot, Vault } from '$lib/types';
  import '$lib/styles/screens/vault.css';

  useScreen('vault');
  const team = getTeam();
  const ev = getEvidence();
  const vault = new Resource(() => api<Vault | null>(team.path('vault')));
  const snaps = new Resource(() => api<Snapshot[]>(team.path('vault/snapshots?hours=30')));

  let tab = $state('hold');
  let sel = $state<string | null>(null);
  let who = $state<string | null>(null);
  let at = $state(-1); // index into the strip's snapshots; -1 is now
  let width = $state(800);
  let reread = $state('');

  const lines = $derived(team.policy?.lines ?? []);
  const bigRule = $derived(lines.find((l) => l.metric === 'largest_position_share') ?? null);
  const stableRule = $derived(lines.find((l) => l.metric === 'stable_share') ?? null);
  const limit = $derived(bigRule?.threshold ?? null);
  const holdings = $derived(vault.data?.holdings ?? []);
  const order = $derived(holdings.map((h) => h.symbol));
  const priced = $derived(holdings.filter((h) => h.share != null && h.share > 0));
  const big = $derived(priced.filter((h) => !h.stable).sort((a, b) => (b.share ?? 0) - (a.share ?? 0))[0] ?? null);
  const stableShare = $derived(priced.filter((h) => h.stable).reduce((a, h) => a + (h.share ?? 0), 0));
  const runId = $derived(lines.find((l) => l.open_breach)?.open_breach?.run_id ?? null);

  // the strip shows at most 7 snapshots (4 on phone), evenly spread, always ending at the latest
  const strip = $derived.by(() => {
    const all = snaps.data ?? [];
    const max = width < 600 ? 4 : 7;
    if (all.length <= max) return all;
    const out: Snapshot[] = [];
    for (let k = 0; k < max; k++) out.push(all[Math.round((k * (all.length - 1)) / (max - 1))]);
    return out;
  });
  const last = $derived(strip.length - 1);
  const atI = $derived(at < 0 || at > last ? last : at);
  const now = $derived(atI === last);
  const shown = $derived(!now && strip[atI] ? strip[atI].holdings : holdings.map((h) => ({ symbol: h.symbol, stable: h.stable, share: h.share, value_usd: h.value_usd })));

  const part = (p: number) => (p >= 0.45 && p <= 0.55 ? 'half' : p > 0.55 ? 'more than half' : p >= 0.3 && p <= 0.36 ? 'a third' : pct(p) + ' of');
  const limitPct = $derived(limit == null ? '' : Math.round(limit * 100) + '%');
  const checked = $derived(vault.data?.taken_at ? (vault.data.taken_at.slice(0, 10) === new Date().toISOString().slice(0, 10) ? `Checked ${hhmm(vault.data.taken_at)} today` : `Checked ${day(vault.data.taken_at)} ${hhmm(vault.data.taken_at)}`) : '');
  const t = $derived(team.treasury);

  function pick(sym: string) {
    ev?.close();
    sel = sym;
  }
  function pickWho(id: string) {
    ev?.close();
    who = id;
  }
  function onkey(e: KeyboardEvent) {
    if (tab === 'hold') {
      if (e.key === '[') return ((at = Math.max(0, atI - 1)), true);
      if (e.key === ']') return ((at = Math.min(last, atI + 1)), true);
      if (e.key === 'j' || e.key === 'k') {
        const i = sel ? order.indexOf(sel) : -1;
        const n = Math.max(0, Math.min(order.length - 1, i + (e.key === 'j' ? 1 : -1)));
        if (order[n]) pick(order[n]);
        return true;
      }
      if ((e.key === 'e' || e.key === 'E') && sel) {
        const h = holdings.find((x) => x.symbol === sel);
        const id = h?.price_a?.id ?? h?.price_b?.id;
        if (id != null) ev?.show(id);
        return true;
      }
    }
    if (tab === 'sign' && (e.key === 'j' || e.key === 'k')) {
      const ids = [...(t?.members ?? []).filter((m) => !m.is_agent).map((m) => m.address), 'agent'];
      const i = who ? ids.indexOf(who) : -1;
      pickWho(ids[Math.max(0, Math.min(ids.length - 1, i + (e.key === 'j' ? 1 : -1)))]);
      return true;
    }
    if ((e.key === 'r' || e.key === 'R') && team.canWrite) {
      checkAgain();
      return true;
    }
  }
  async function checkAgain() {
    reread = 'Checking Solana again';
    try {
      await api(team.path('vault/refresh'), send('POST', {}));
      await Promise.all([vault.reload(), snaps.reload(), team.load()]);
      reread = `Checked again at ${hhmm(new Date())}.`;
    } catch (e) {
      reread = e instanceof ApiError ? e.sentence : 'Solana could not be read again. Try in a minute.';
    }
  }

  function status(h: Holding): { cls: string; text: string; note?: string } {
    if (h.flag === 'prices_disagree') return { cls: '', text: 'Price uncertain', note: plain(h.flag_sentence) || 'Its two prices disagree, so your rules leave it out for now.' };
    if (h.share == null || h.flag === 'unpriced') return { cls: 'warn', text: 'No price', note: 'Left out of the total. Never counted as zero.' };
    const one = h.flag === 'one_source' ? (h.price_a ? 'One price only: its pools.' : 'One price only: the market price. Its pools gave none.') : undefined;
    if (limit != null && !h.stable && h.share > limit) return { cls: '', text: `Over your ${limitPct} limit`, note: one };
    if (one) return { cls: 'warn', text: 'One price only', note: one.replace('One price only: ', '').replace(/^./, (c) => c.toUpperCase()) };
    if (h.stable) return { cls: 'ink', text: 'Stablecoin' };
    return { cls: 'ink', text: 'Inside your limits' };
  }
  /** The rules that read a holding. */
  const reads = (h: Holding) =>
    lines.filter((l) => (l.metric === 'largest_position_share' && !h.stable) || ((l.metric === 'runway_months' || l.metric === 'stable_share' || l.metric === 'stable_peg_gap') && h.stable) || (l.metric === 'authority_live' && !h.stable) || l.metric === 'days_to_exit' || l.metric === 'top10_holder_share');
  const authority = (a: string | undefined) => (a === 'none' ? 'No one' : a === 'live' ? 'Held by a key' : 'Could not check');
  const selH = $derived(holdings.find((h) => h.symbol === sel) ?? null);
  const selM = $derived(who && who !== 'agent' ? (t?.members ?? []).find((m) => m.address === who) ?? null : null);
  const agent = $derived((t?.members ?? []).find((m) => m.is_agent) ?? null);
  const agentTooMuch = $derived(!!t && (t.agent_permissions.includes('vote') || t.agent_permissions.includes('execute')));
  const agentMissing = $derived(!!t && !agent);
  const perms = (p: string[]) => ({ propose: p.includes('initiate'), vote: p.includes('vote'), execute: p.includes('execute') });
  const gapW = 150;
  const verdictText = $derived.by(() => {
    if (vault.loading) return ' ';
    if (vault.error) return 'The treasury could not be read.';
    if (!holdings.length) return 'Your treasury is empty.';
    if (tab === 'sign' && t) return `${t.threshold} of ${t.signers} signatures needed to move money.`;
    if (!big) return 'Your treasury is all in stablecoins.';
    return `${big.symbol} is ${part(big.share ?? 0)} your treasury.`;
  });
  const verdictMore = $derived.by(() => {
    if (vault.loading || vault.error || !holdings.length) return '';
    if (tab === 'sign') return agentTooMuch ? "The agent's key can also approve. It should only propose." : agentMissing ? 'The agent is not set up in Squads yet, so it can only watch.' : 'The agent can propose a fix, never sign one.';
    if (!big || limit == null) return '';
    return (big.share ?? 0) > limit ? `Your limit for one token is ${limitPct}.` : `That is inside your ${limitPct} limit.`;
  });
</script>

<Screen
  title="Treasury"
  panelKey={tab === 'hold' ? sel : who}
  panelTitle={tab === 'hold' && selH ? `${selH.symbol} · ${selH.name}` : who === 'agent' ? 'The agent' : selM ? selM.label : 'Detail'}
  panel={(tab === 'hold' && selH) || (tab === 'sign' && who && (who === 'agent' || selM)) ? panelBody : undefined}
  onclose={() => (tab === 'hold' ? (sel = null) : (who = null))}
>
  {#snippet verdict()}{verdictText}{#if verdictMore}<br /><span class:br={tab === 'sign' && agentTooMuch}>{verdictMore}</span>{/if}{/snippet}
  {#snippet acts()}{#if runId}<a class="btn" href="/t/{team.id}/cases/{runId}">See the problem<Icon name="right" /></a>{/if}{/snippet}

  <Stage tabs={[{ id: 'hold', label: 'What you hold' }, { id: 'sign', label: 'Who can sign' }]} bind:tab foot="{checked ? checked + ' · ' : ''}Times are UTC · Data by CoinGecko API" label="Treasury" {onkey} ontab={() => ev?.close()}>
    <div bind:clientWidth={width}>
      {#if tab === 'hold'}
        {#if vault.loading}
          <div aria-busy="true" aria-label="Reading the treasury"><div class="skel" style="height:20px;width:40%;margin-bottom:14px"></div><div class="skel" style="height:72px;margin-top:26px"></div><div class="skel" style="height:40px;margin-top:40px"></div><Loading rows={4} /></div>
        {:else if vault.error}
          <p class="say">{vault.error}</p>
        {:else if !holdings.length}
          <div class="kpi" style="max-width:340px;margin-bottom:16px"><span class="lab"><Icon name="wallet" />In your treasury<Help label="In your treasury" /></span><span class="v">$0</span><span class="s"><span class="stampmark ink"><b><Help label="No tokens yet">No tokens yet</Help></b></span>{checked}</span></div>
          <p class="muted">When tokens arrive, the next hourly check prices each one and draws it here. Until then your rules have nothing to check, and nothing is counted as zero.</p>
        {:else}
          <div class="tray" aria-label="Your treasury in three numbers">
            <div class="kpi"><span class="lab"><Icon name="wallet" />In your treasury<Help label="In your treasury" /></span><span class="v">{#if now}<Fig id={vault.data?.total_fact?.id} text={usd(vault.data?.total_usd)} />{:else}{usd(strip[atI]?.total_usd)}{/if}</span><span class="s">{#if vault.data?.total_note}<span class="stampmark warn"><b><Help label={plain(vault.data.total_note)}>{plain(vault.data.total_note)}</Help></b></span>{:else}<span class="stampmark ink"><b><Help label={`${priced.length} tokens`}>{priced.length} tokens</Help></b></span>{/if}{now ? checked : 'At ' + day(strip[atI]?.at) + ' ' + hhmm(strip[atI]?.at)}</span></div>
            {#if big}
              <div class="kpi" class:bad={limit != null && (big.share ?? 0) > limit}><span class="lab"><Icon name="layers" />Biggest token<Help label="Biggest token" /></span><span class="v">{#if bigRule?.reading?.fact && bigRule.reading.fact.value != null}<Fig id={bigRule.reading.fact.id} text={pct(bigRule.reading.fact.value)} />{:else}{pct(big.share)}{/if}<small>{big.symbol}</small></span><span class="s">{#if limit != null}{#if (big.share ?? 0) > limit}<span class="stampmark"><b><Help label={`Over your ${limitPct} limit`}>Over your {limitPct} limit</Help></b></span>{:else}<span class="stampmark ok"><b><Help label={`Inside your ${limitPct} limit`}>Inside your {limitPct} limit</Help></b></span>{/if}{/if}</span></div>
            {/if}
            <div class="kpi"><span class="lab"><Icon name="dot" />Stablecoins<Help label="Stablecoins" /></span><span class="v">{#if stableRule?.reading?.fact && stableRule.reading.fact.value != null}<Fig id={stableRule.reading.fact.id} text={pct(stableRule.reading.fact.value)} />{:else}{pct(stableShare)}{/if}<small>{priced.filter((h) => h.stable).map((h) => h.symbol).join(', ')}</small></span><span class="s">{#if stableRule}{#if stableShare >= stableRule.threshold}<span class="stampmark ok"><b><Help label={`Above ${valueText(stableRule.threshold, 'share')} minimum`}>Above {valueText(stableRule.threshold, 'share')} minimum</Help></b></span>{:else}<span class="stampmark"><b><Help label={`Under ${valueText(stableRule.threshold, 'share')} minimum`}>Under {valueText(stableRule.threshold, 'share')} minimum</Help></b></span>{/if}{/if}</span></div>
          </div>
          <div class="sect"><h2>What the treasury is made of{now ? '' : ', at ' + hhmm(strip[atI]?.at)}<Help label="What the treasury is made of" /></h2><span>Each token as wide as its share</span></div>
          <CompositionBar parts={shown} {order} width={width} {limit} {sel} onpick={pick} />
          {#if strip.length > 1}
            <div class="sect sm"><h3>The same bar, every few hours since yesterday</h3><span>Select a time to see the treasury then</span></div>
            <SnapStrip snaps={strip} {order} width={width} {limit} at={atI} onpick={(i) => (at = i)} />
          {/if}
          <div class="hl" aria-label="What you hold">
            <div class="hr-h"><span>Token</span><span class="n">Value</span><span class="n">Share</span><span>Status</span><span></span></div>
            {#each holdings as h (h.symbol)}
              {@const s = status(h)}
              <div class="hr-r pick" role="button" tabindex="0" aria-pressed={sel === h.symbol} aria-label="{h.symbol}, {s.text}" onclick={() => pick(h.symbol)} onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && (pick(h.symbol), e.preventDefault())}>
                <span class="sym"><i class="dot tk{Math.min(4, order.indexOf(h.symbol) + 1)}"></i><span>{h.symbol}<small>{h.name}</small></span></span>
                <span class="n vl">{#if h.value_usd != null}{usd(h.value_usd)}{:else}<span class="none">No price</span>{/if}</span>
                <span class="n sh">{h.share != null ? pct(h.share) : 'n/a'}</span>
                <span class="nt"><span class="stampmark {s.cls}"><b><Help label={s.text}>{s.text}</Help></b></span>{#if s.note}<small>{s.note}</small>{/if}</span>
                <span class="chev"><Icon name="right" /></span>
              </div>
            {/each}
          </div>
          <div class="hr-foot"><span>{now ? `Prices at ${hhmm(vault.data?.taken_at)}.` : `The bar shows ${hhmm(strip[atI]?.at)}. The rows show now.`} Select a token to see both of its prices.</span><span>Data by CoinGecko API</span></div>
        {/if}
      {:else if !t}
        <Loading rows={4} label="Reading who can sign" />
      {:else}
        <div class="sgc-h">
          <span class="thr">{t.threshold} of {t.signers}</span>
          <span><Seats signed={0} need={t.threshold} /> <span class="muted" style="margin-left:6px">signatures needed in Squads before money moves</span></span>
          <span class="meta">{#if t.status !== 'ok'}<Word kind="unchecked" text={t.warning ? plain(t.warning) : 'Solana did not answer at the last check'} />{:else}Checked on Solana at {hhmm(t.read_at)}{/if}</span>
        </div>
        <div class="sgl" aria-label="Who can sign">
          <div class="sg-h"><span class="sgx">Signature<Help label="Signature" /></span><span>Person<Help label="Person" /></span><span class="c">Propose<Help label="Propose" /></span><span class="c">Approve<Help label="Approve" /></span><span class="c">Execute<Help label="Execute" /></span><span class="lt"></span></div>
          {#each t.members.filter((m) => !m.is_agent) as m (m.address)}
            {@const p = perms(m.permissions)}
            {@const you = m.address === team.me?.subject}
            <div class="sg-r pick" role="button" tabindex="0" aria-pressed={who === m.address} aria-label="{m.label}{you ? ', you' : ''}" onclick={() => pickWho(m.address)} onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && (pickWho(m.address), e.preventDefault())}>
              <span class="sgx"><Signature label={m.label} state="signed" /></span>
              <span class="who2"><b>{m.label}</b>{#if you} <span class="wd pen">you</span>{/if}<span class="addr">{short(m.address)}</span></span>
              <span class="c">{@render tick(p.propose)}</span><span class="c">{@render tick(p.vote)}</span><span class="c">{@render tick(p.execute)}</span><span class="last"></span>
            </div>
          {/each}
        </div>
        <div class="lim">
          <div class="lh"><b>The agent</b>{#if agentMissing}<span class="stampmark warn"><b><Help label="Not set up yet">Not set up yet</Help></b></span>{:else if agentTooMuch}<span class="stampmark"><b><Help label="Can do too much">Can do too much</Help></b></span>{:else}<span class="stampmark ok"><b><Help label="Can only propose">Can only propose</Help></b></span>{/if}</div>
          {#if agent}
            {@const ap = perms(t.agent_permissions)}
            <div class="sg-r pick" role="button" tabindex="0" aria-pressed={who === 'agent'} aria-label="The agent" onclick={() => pickWho('agent')} onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && (pickWho('agent'), e.preventDefault())}>
              <span class="sgx"><Signature label="Mandate agent" state="agent" text="Printed, never signed" /></span>
              <span class="who2"><b>{agent.label}</b><span class="addr">{short(agent.address)}</span></span>
              <span class="c">{@render tick(ap.propose)}</span><span class="c">{@render tick(ap.vote, agentTooMuch)}</span><span class="c">{@render tick(ap.execute, agentTooMuch)}</span><span class="last"></span>
            </div>
          {/if}
          <div class="says">{#if agentTooMuch}<span style="color:var(--stamp)"><b style="color:inherit">It can also approve.</b> In Squads it could pass its own fix. Mandate still only lets it propose.</span>{:else if agentMissing}<span><b>Not added in Squads.</b> It watches and writes notes. It proposes nothing.</span>{:else}<span><b>Can propose a fix.</b> Can never approve or execute one.</span>{/if}</div>
        </div>
        <div class="readline" aria-live="polite">{reread}</div>
      {/if}
    </div>
  </Stage>

  {#if !vault.loading && holdings.length}
    <div class="below"><div class="two">
      <section class="sheet" aria-label="Your rules on this treasury"><div class="bar"><span>Your rules on this treasury<Help label="Your rules on this treasury" /></span><a href="/t/{team.id}">Home</a></div>
        <div class="cls">{#each lines as l (l.id)}<a href="/t/{team.id}?rule={l.line_id}"><span class="no">{ruleName(l)}</span><span>{plain(l.sentence, lines)} <span class="faint">{l.reading?.display ?? ''}</span></span><Word kind={lineKind(l)} /></a>{/each}</div>
      </section>
      <section class="sheet" aria-label="Where the numbers come from"><div class="bar"><span>Where the numbers come from<Help label="Where the numbers come from" /></span><span class="faint" style="font-weight:400;font-size:13px">{hhmm(vault.data?.taken_at)}</span></div>
        <div class="src-r"><span>What you hold</span><span>Solana, token accounts of <span class="addr">{short(t?.vault)}</span></span></div>
        <div class="src-r"><span>Price 1, pools</span><span>CoinGecko API, onchain pools</span></div>
        <div class="src-r"><span>Price 2, market</span><span>CoinGecko API, token price</span></div>
        <div class="src-r"><span>Who can sign</span><span>Solana, Squads account <span class="addr">{short(t?.multisig)}</span></span></div>
        <div class="src-r"><span>Every answer</span><span>Kept as it arrived. Select a dotted number to open it.</span></div>
      </section>
    </div></div>
  {/if}
</Screen>

{#snippet tick(on: boolean, bad = false)}<span class="tick {on ? (bad ? 'bad' : '') : 'no'}" role="img" aria-label={on ? 'Yes' : 'No'}>{#if on}<Icon name="check" />{/if}</span>{/snippet}

{#snippet panelBody()}
  {#if tab === 'hold' && selH}
    {@const h = selH}
    {@const gap = h.gap_pct}
    {@const lim = (vault.data?.gap_limit ?? 0.03) * 100}
    <p class="muted" style="font-size:13px">Every token is priced twice, from two sources. If they disagree by more than {lim.toFixed(0)}%, your rules leave the token out until they agree.</p>
    <div class="two-p">
      <div><span class="lab">Trading pools<Help label="Trading pools" /></span><span class="v">{#if h.price_a}<Fig id={h.price_a.id} text={fmtPrice(h.price_a.value)} />{:else}<span class="none">No pool</span>{/if}</span><span class="src">{h.price_a ? 'Onchain pools' : 'No pool price at this check'}</span></div>
      <div><span class="lab">Market price<Help label="Market price" /></span><span class="v">{#if h.price_b}<Fig id={h.price_b.id} text={fmtPrice(h.price_b.value)} />{:else}<span class="none">None</span>{/if}</span><span class="src">Across exchanges</span></div>
    </div>
    <div class="gapline"><span class="faint">The two prices</span>{#if gap == null}<Word kind="unchecked" text="One price only" />{:else if gap > lim}<Word kind="breach" text="{gap.toFixed(1)}% apart" />{:else}<Word kind="holds" text="Agree within {gap.toFixed(1)}%" />{/if}</div>
    {#if gap != null}
      {@const sc = (x: number) => (Math.min(x, lim * 2) / (lim * 2)) * gapW}
      <div class="gapline"><span class="faint">Gap, limit {lim.toFixed(0)}%</span>
        <svg viewBox="0 0 {gapW} 16" width={gapW} height="16" role="img" aria-label="Gap {gap.toFixed(1)}%, limit {lim.toFixed(0)}%"><rect x="0" y="0" width={gapW} height="16" class="z-st" rx="4" /><rect x="0" y="0" width={sc(lim)} height="16" class="z-ok" rx="4" /><rect x="0" y="4" width={Math.max(4, sc(gap))} height="8" class={gap > lim ? 'i-b' : 'i-a'} rx="3" /><line x1={Math.round(sc(lim)) + 0.5} y1="0" x2={Math.round(sc(lim)) + 0.5} y2="16" class="l-k" stroke-width="1" stroke-dasharray="2 2" /><text x={Math.min(gapW - 30, Math.max(sc(gap), 2) + 5)} y="12" class={gap > lim ? 'ts' : 'tk'} style="font-weight:600">{gap.toFixed(1)}%</text></svg>
      </div>
    {/if}
    <dl class="kv">
      <dt>Held<Help label="Held" /></dt><dd><Fig id={h.amount_fact?.id} text="{num(h.amount)} {h.symbol}" /></dd>
      <dt>Value<Help label="Value" /></dt><dd>{#if h.value_usd == null}No price{:else}<Fig id={h.value_fact?.id} text={usd(h.value_usd)} />{/if}</dd>
      <dt>Share of the treasury<Help label="Share of the treasury" /></dt><dd>{h.share == null ? 'Left out' : pct(h.share)}</dd>
      {#if h.safety}
        <dt>Can be minted by<Help label="Can be minted by" /></dt><dd>{authority(h.safety.mint_authority)}</dd>
        <dt>Can be frozen by<Help label="Can be frozen by" /></dt><dd style={h.safety.freeze_authority === 'live' ? 'color:var(--warn)' : ''}>{authority(h.safety.freeze_authority)}</dd>
        {#if h.safety.top10_share != null}<dt>Ten largest holders own<Help label="Ten largest holders own" /></dt><dd><Fig id={h.safety.fact_ids?.[0]} text={pct(h.safety.top10_share)} /></dd>{/if}
      {/if}
    </dl>
    {#if reads(h).length}
      <div><div class="lab" style="margin-bottom:4px">Your rules that use it</div>
        <div class="cls">{#each reads(h) as l (l.id)}<a href="/t/{team.id}?rule={l.line_id}"><span class="no">{ruleName(l)}</span><span>{l.reading?.display ?? ''}</span>{#if l.metric === 'largest_position_share' && h.share != null}<Word kind={limit != null && h.share > limit ? 'breach' : 'holds'} text={pct(h.share)} />{:else if h.flag === 'prices_disagree'}<Word kind="unchecked" text="Left out" />{:else}<Word kind={lineKind(l)} />{/if}</a>{/each}</div>
      </div>
    {/if}
    <div style="display:flex;gap:8px;align-items:center;justify-content:space-between">{#if h.price_a || h.price_b}<button class="btn alt sm" onclick={() => ev?.show((h.price_a ?? h.price_b)!.id)}><Icon name="look" />Where this price came from</button>{/if}<span class="faint" style="font-size:12px">Data by CoinGecko API</span></div>
  {:else if who === 'agent' && agent && t}
    <p class="say">{agentTooMuch ? 'Squads shows this key can also approve. Mandate still only lets it propose, and says so wherever it appears.' : 'The agent can put a fix up for signing. It can never approve or carry one out. Mandate shows its address only, never the key.'}</p>
    <Signature label="Mandate agent" state="agent" text="Printed, never signed" address={short(agent.address)} />
    <dl class="kv"><dt>Address<Help label="Address" /></dt><dd class="addr">{short(agent.address)}</dd><dt>Allowed in Squads<Help label="Allowed in Squads" /></dt><dd style={agentTooMuch ? 'color:var(--stamp)' : ''}>{agentTooMuch ? 'Propose and approve' : 'Propose only'}</dd><dt>Checked<Help label="Checked" /></dt><dd>{hhmm(t.read_at)}</dd></dl>
    {#if team.canWrite}<div style="display:flex;gap:8px;flex-wrap:wrap"><a class="btn alt" href="/t/{team.id}/controls"><Icon name="key" />The agent's key, in Controls</a></div>{/if}
  {:else if selM && t}
    {@const p = perms(selM.permissions)}
    {@const you = selM.address === team.me?.subject}
    <Signature label={selM.label} state="signed" time="specimen" {you} />
    <dl class="kv"><dt>Address<Help label="Address" /></dt><dd class="addr">{short(selM.address)}</dd><dt>Propose<Help label="Propose" /></dt><dd>{p.propose ? 'Yes' : 'No'}</dd><dt>Approve<Help label="Approve" /></dt><dd>{p.vote ? 'Yes' : 'No'}</dd><dt>Execute<Help label="Execute" /></dt><dd>{p.execute ? 'Yes' : 'No'}</dd><dt>Checked on Solana<Help label="Checked on Solana" /></dt><dd>{hhmm(t.read_at)}</dd></dl>
    <p class="muted">{p.vote ? 'Can approve fixes in Squads. ' : ''}{p.execute ? `Can carry one out once ${t.threshold} have approved. ` : ''}Signing happens in Squads, never in Mandate.</p>
    <p class="faint" style="font-size:12px">The signature is a drawn specimen, the same each time. It is not a real one.</p>
  {/if}
{/snippet}
