<!-- On-chain, from the one research read: Mandate's checks with their limits, who holds the coin, where it trades,
     and the coin's own account. Each set of numbers says where it was read. -->
<script lang="ts">
  import type { Onchain, Part } from './read';
  import { LEVEL, creditOf, shortAddr } from './read';
  import { big, safeUrl } from './words';
  import { dd, ddt } from '$lib/desk';
  import { num } from '$lib/format';
  import Mark from '$lib/kit/Mark.svelte';
  import Icon from '$lib/kit/Icon.svelte';
  import Credit from './Credit.svelte';

  let { onchain, part, sym }: { onchain: Onchain; part: Part | null; sym: string } = $props();
  const c = $derived(onchain.contract);
  const top = $derived(onchain.holders.top.slice(0, 10));
  const most = $derived(Math.max(1, ...top.map((t) => t.share)));
  const pools = $derived(onchain.pools.slice(0, 8));
  const gt = $derived(onchain.figures.some((f) => creditOf(f.source) === 'onchain'));
  const order = { risk: 0, look: 1, unknown: 2, ok: 3 } as Record<string, number>;
  const checks = $derived([...onchain.checks].sort((a, b) => (order[a.level] ?? 2) - (order[b.level] ?? 2)));
  const tally = $derived({ risk: checks.filter((k) => k.level === 'risk').length, look: checks.filter((k) => k.level === 'look').length, ok: checks.filter((k) => k.level === 'ok').length });
  // the count of holders over time, as one line
  const W = 240, H = 44;
  const trend = $derived.by(() => {
    const t = onchain.holders.trend;
    if (t.length < 3) return null;
    const vs = t.map((p) => p.value), mn = Math.min(...vs), mx = Math.max(...vs);
    const pts = t.map((p, i) => `${((i * W) / (t.length - 1)).toFixed(1)},${(4 + (1 - (p.value - mn) / (mx - mn || 1)) * (H - 8)).toFixed(1)}`).join(' ');
    return { pts, from: t[0], to: t[t.length - 1] };
  });
  let copied = $state(false);
  function copy() {
    navigator.clipboard?.writeText(c.mint).then(() => ((copied = true), setTimeout(() => (copied = false), 2000)), () => {});
  }
  const account = (a: string) => `https://solscan.io/account/${encodeURIComponent(a)}`;
</script>

<section class="sec" id="onchain">
  <header><h2 class="h2">On-chain</h2>{#if c.at}<span class="by">Read {ddt(c.at)}</span>{/if}</header>
  {#if part && part.state !== 'ready' && part.line}<p class="wait" role="status">{part.line}</p>{/if}

  {#if checks.length}
    <h3 class="sub">Mandate's checks<span>{tally.risk ? `${tally.risk} ${tally.risk === 1 ? 'risk' : 'risks'} · ` : ''}{tally.look ? `${tally.look} worth a look · ` : ''}{tally.ok} fine</span></h3>
    <ul class="checks">
      {#each checks as k (k.key)}
        <li class={k.level}>
          <span class="lab">{k.label}</span>
          <b class="val">{k.value}</b>
          <Mark st={LEVEL[k.level]?.[0] ?? 'unknown'} word={LEVEL[k.level]?.[1] ?? 'Not known'} />
          <p>{k.line}</p>
          {#if k.limit && k.limit !== k.value}<small>{k.limit}</small>{/if}
        </li>
      {/each}
    </ul>
  {/if}

  {#if onchain.holders.line || top.length}
    <h3 class="sub">Who holds {sym}</h3>
    {#if onchain.holders.line}<p class="line">{onchain.holders.line}</p>{/if}
    <div class="two">
      {#if top.length}
        <ol class="bars" aria-label="The largest wallets and the share of {sym} each holds">
          {#each top as t (t.rank)}
            <li><span class="rk">{t.rank}</span><a class="mono" href={account(t.address)} target="_blank" rel="noopener noreferrer" title={t.address}>{t.label || shortAddr(t.address)}</a><span class="bar"><i style="width:{((t.share / most) * 100).toFixed(1)}%"></i></span><span class="pc">{t.share.toFixed(1)}%</span></li>
          {/each}
        </ol>
      {/if}
      {#if trend}
        <figure class="trend">
          <figcaption>Wallets that hold it</figcaption>
          <svg viewBox="0 0 {W} {H}" preserveAspectRatio="none" role="img" aria-label="Wallets holding {sym}: {num(trend.from.value)} on {dd(trend.from.at)}, {num(trend.to.value)} on {dd(trend.to.at)}"><polyline points={trend.pts} /></svg>
          <p><span>{dd(trend.from.at)}<b>{num(trend.from.value)}</b></span><span>{dd(trend.to.at)}<b>{num(trend.to.value)}</b></span></p>
        </figure>
      {/if}
    </div>
  {/if}

  {#if pools.length}
    <h3 class="sub">Where it trades</h3>
    {#if onchain.pools_line}<p class="line">{onchain.pools_line}</p>{/if}
    <div class="scroll">
      <table class="pools">
        <thead><tr><th>Pool</th><th class="r">Money in it</th><th class="r">Traded in 24 hours</th><th>Share of all pool money</th><th>Open since</th></tr></thead>
        <tbody>
          {#each pools as p (p.address)}
            <tr>
              <td>{#if safeUrl(p.url)}<a href={safeUrl(p.url)} target="_blank" rel="noopener noreferrer">{p.pair}<Icon name="out" /></a>{:else}{p.pair}{/if}<small>{p.dex}</small></td>
              <td class="r">{p.money_usd != null ? big(p.money_usd) : ''}</td>
              <td class="r">{p.volume_24h_usd != null ? big(p.volume_24h_usd) : ''}</td>
              <td>{#if p.share != null}<span class="bar"><i style="width:{Math.min(100, p.share).toFixed(1)}%"></i></span><span class="pc">{p.share.toFixed(1)}%</span>{/if}</td>
              <td>{p.opened_at ? dd(p.opened_at) : ''}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
  {#if gt}<Credit kind="onchain" />{/if}

  <h3 class="sub">The coin's own account<span>From Solana</span></h3>
  <dl class="vrows">
    <div><dt>Address</dt><dd><span class="mono addr">{c.mint}</span> <button class="lk" onclick={copy}>{copied ? 'Copied' : 'Copy'}</button></dd></div>
    {#if c.mint_authority.line}<div><dt>Making more</dt><dd>{c.mint_authority.line}</dd></div>{/if}
    {#if c.freeze_authority.line}<div><dt>Freezing</dt><dd>{c.freeze_authority.line}</dd></div>{/if}
    {#if c.supply != null}<div><dt>Coins made so far</dt><dd>{num(Math.round(c.supply))} {sym}</dd></div>{/if}
    {#if c.extensions.length}<div><dt>Special rules on the coin</dt><dd>{c.extensions.join(' · ')}</dd></div>{/if}
    {#if onchain.origin.line}<div><dt>Where it started</dt><dd>{onchain.origin.launchpad ? `Launched on ${onchain.origin.launchpad}${onchain.origin.created_at ? ` on ${dd(onchain.origin.created_at)}` : ''}. ` : ''}{onchain.origin.line}</dd></div>{/if}
  </dl>
</section>

<style>
  .sub { display: flex; justify-content: space-between; gap: 12px; align-items: baseline; font: 600 13px var(--sans); color: var(--ink-2); margin: 26px 0 0; }
  .sub span { font-weight: 400; color: var(--ink-3); }
  .line { font-size: 16px; margin: 8px 0 0; max-width: 70ch; }
  .checks { list-style: none; margin: 10px 0 0; padding: 0; display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
  .checks li { border: 1px solid var(--rule-2); border-left-width: 3px; border-radius: var(--r); padding: 12px 14px; display: grid; grid-template-columns: 1fr auto; gap: 2px 12px; align-items: baseline; }
  .checks li.risk { border-left-color: var(--red); background: var(--red-wash); }
  .checks li.look { border-left-color: var(--amber); }
  .checks li.ok { border-left-color: var(--ink); }
  .checks .lab { font-size: 13px; color: var(--ink-2); grid-column: 1 / -1; }
  .checks .val { font-size: 20px; font-variant-numeric: tabular-nums; }
  .checks p { grid-column: 1 / -1; margin: 4px 0 0; font-size: 14.5px; line-height: 1.45; }
  .checks small { grid-column: 1 / -1; font-size: 12.5px; color: var(--ink-3); margin-top: 2px; }
  .two { display: grid; grid-template-columns: minmax(0, 1.5fr) minmax(0, 1fr); gap: 28px; margin-top: 12px; align-items: start; }
  .bars { list-style: none; margin: 0; padding: 0; }
  .bars li { display: grid; grid-template-columns: 22px 100px 1fr 52px; gap: 10px; align-items: center; padding: 5px 0; font-size: 13.5px; }
  .rk { color: var(--ink-3); font-variant-numeric: tabular-nums; }
  .bars a { color: var(--ink-2); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .bar { display: block; height: 8px; background: var(--sunk); border-radius: 2px; overflow: hidden; }
  .bar i { display: block; height: 100%; background: var(--ink); }
  .pc { text-align: right; font-variant-numeric: tabular-nums; font-weight: 600; font-size: 13.5px; }
  .trend { margin: 0; border: 1px solid var(--rule-2); border-radius: var(--r); padding: 12px 14px; }
  .trend figcaption { font-size: 13px; color: var(--ink-2); }
  .trend svg { display: block; width: 100%; height: 44px; margin: 8px 0 6px; }
  .trend polyline { fill: none; stroke: var(--ink); stroke-width: 1.5; vector-effect: non-scaling-stroke; }
  .trend p { display: flex; justify-content: space-between; margin: 0; font-size: 12.5px; color: var(--ink-3); }
  .trend p span { display: flex; flex-direction: column; }
  .trend p span:last-child { text-align: right; }
  .trend b { color: var(--ink); font-size: 14px; font-variant-numeric: tabular-nums; }
  .scroll { overflow-x: auto; margin-top: 10px; }
  .pools { width: 100%; border-collapse: collapse; font-size: 14.5px; min-width: 560px; }
  .pools th { text-align: left; font-weight: 400; font-size: 12.5px; color: var(--ink-3); padding: 6px 12px 6px 0; border-bottom: 1px solid var(--ink); }
  .pools td { padding: 9px 12px 9px 0; border-bottom: 1px solid var(--rule); vertical-align: middle; font-variant-numeric: tabular-nums; }
  .pools .r { text-align: right; }
  .pools td small { display: block; font-size: 12.5px; color: var(--ink-3); }
  .pools td .bar { display: inline-block; width: 90px; vertical-align: middle; margin-right: 8px; }
  .pools a { display: inline-flex; gap: 4px; align-items: center; }
  .pools :global(.ic) { width: 12px; height: 12px; }
  .vrows { margin: 6px 0 0; }
  .vrows > div { display: grid; grid-template-columns: 200px minmax(0, 1fr); gap: 16px; padding: 11px 0; border-bottom: 1px solid var(--rule); }
  .vrows dt { color: var(--ink-2); font-size: 14px; }
  .vrows dd { margin: 0; }
  .addr { overflow-wrap: anywhere; font-size: 13.5px; }
  .lk { background: none; border: 0; padding: 0; margin-left: 8px; font: inherit; font-size: 14px; color: var(--green); text-decoration: underline; text-underline-offset: 3px; }
  @media (max-width: 860px) {
    .checks { grid-template-columns: 1fr; }
    .two { grid-template-columns: 1fr; gap: 16px; }
    .bars li { grid-template-columns: 18px 84px 1fr 48px; gap: 8px; }
    .vrows > div { grid-template-columns: 1fr; gap: 2px; }
  }
</style>
