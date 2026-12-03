<!-- S01 Front door. The promise line, then the example: the sample team's one problem, found and fixed, read from
     GET /api/story (one source for every screen). It opens on the finished state; Step back and Step on walk the
     eleven moments, the track prints only the five stages, and the panel names the stage with the moment beneath. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { api, teamPath } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import type { Kill, Line, Policy } from '$lib/types';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import StatusPill from '$lib/ui/StatusPill.svelte';
  import Signature from '$lib/ui/Signature.svelte';
  import Seats from '$lib/ui/Seats.svelte';
  import Rail, { type Tool } from '$lib/ui/Rail.svelte';
  import Loading from '$lib/ui/Loading.svelte';
  import { num, usd, hhmm, sig3, tokens } from '$lib/format';
  import { plain, problemWords } from '$lib/words';

  type Reading = { value: number; display: string; at: string; state: string };
  type Moment = { n: number; id: string; title: string; stage: string; stage_n: number; stage_words: string; at: string; at_words: string; screen: 'home' | 'problem' | 'fix'; says: string; could: string[]; couldnt: string[]; share: Reading };
  type Story = {
    team: { id: number; name: string };
    title: string;
    stages: string[];
    opens_at: number;
    problem: { id: number; limit: number; limit_words: string; line_id: string; proposal_id: number | null; rule: string; run_id: number; token: string; unit: string };
    fix: { sentence: string; title: string; sell_amount: number; sell_symbol: string; min_received: number; buy_symbol: string; proposed_at: string; expires_at: string } | null;
    signatures: { n: number; of: number; label: string; member: string; name: string; role: string; at: string; at_words: string }[];
    carried_out: { by: string; name: string; role: string; at: string; at_words: string; received: number; received_words: string } | null;
    share_after: Reading | null;
    readings: Reading[];
    moments: Moment[];
    sample: { day_words: string; recorded_on: string; signatures_needed: number; sign_chip: string };
  };

  let story = $state<Story | null>(null);
  let line = $state<Line | null>(null);
  let saleUsd = $state<number | null>(null);
  let exLoading = $state(true);
  let kill = $state<Kill | null>(null);
  let at = $state(0);
  let playing = $state(false);
  let arrived = $state<number | null>(null);
  let timer: ReturnType<typeof setInterval> | undefined;
  let bandW = $state(0);
  let desk = $state(true);

  onMount(() => {
    const mq = matchMedia('(min-width: 1024px)');
    desk = mq.matches;
    const onmq = () => (desk = mq.matches);
    mq.addEventListener('change', onmq);
    api<Kill>('/api/kill').then((k) => (kill = k)).catch(() => {});
    load();
    if (location.hash === '#connect') setTimeout(() => document.getElementById('connect')?.scrollIntoView(), 300);
    return () => (mq.removeEventListener('change', onmq), clearInterval(timer));
  });

  async function load() {
    try {
      // The story is the sample team's; with no sample team the API answers 404 and the page shows its plain promise.
      const s = await api<Story>('/api/story');
      const [policy, prop] = await Promise.all([
        api<Policy>(teamPath(s.team.id, 'policy')).catch(() => null),
        s.problem.proposal_id ? api<{ plan?: { sell_usd?: number } | null; fix?: { price_check?: { figures?: { value_usd?: number } } } | null }>(teamPath(s.team.id, `proposals/${s.problem.proposal_id}`)).catch(() => null) : Promise.resolve(null)
      ]);
      line = policy?.lines.find((l) => l.line_id === s.problem.line_id) ?? null;
      saleUsd = prop?.plan?.sell_usd ?? prop?.fix?.price_check?.figures?.value_usd ?? null;
      story = s;
      at = Math.max(0, Math.min(s.moments.length, s.opens_at || s.moments.length) - 1);
    } catch {
      story = null;
    } finally {
      exLoading = false;
    }
  }

  const moments = $derived(story?.moments ?? []);
  const last = $derived(Math.max(0, moments.length - 1));
  const m = $derived(moments[at] ?? null);
  const idx = (id: string) => moments.findIndex((x) => x.id === id);
  const past = (id: string) => { const i = idx(id); return i >= 0 && at >= i; };
  const readings = $derived([...(story?.readings ?? [])].sort((a, b) => a.at.localeCompare(b.at)));
  // The last reading visible at this moment: the moment's own share reading.
  const shown = $derived(m ? readings.filter((r) => r.at <= m.share.at).length : 0);
  const need = $derived(story?.sample.signatures_needed ?? story?.signatures[0]?.of ?? 0);
  const firstTrip = $derived(readings.find((r) => r.state !== 'holding')?.at ?? null);
  const broken = $derived(past('broken') && !past('back'));
  const sized = $derived(past('sized'));
  const checked = $derived(past('checked'));
  const filed = $derived(past('proposed'));
  const signed = $derived(past('signed'));
  const backAt = $derived(story?.share_after?.at ?? null);
  const sym = $derived(story?.problem.token ?? '');

  function go(i: number, animate = false) {
    i = Math.max(0, Math.min(last, i));
    if (i === at) return false;
    arrived = animate && i === at + 1 ? i : null;
    at = i;
    return true;
  }
  function stopPlay() {
    clearInterval(timer);
    timer = undefined;
    playing = false;
  }
  function play() {
    if (playing) return stopPlay();
    if (at === last) at = 0;
    playing = true;
    const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches;
    timer = setInterval(() => {
      if (at >= last) return stopPlay();
      go(at + 1, true);
    }, reduced ? 1200 : 1800);
  }
  const tools = $derived<Tool[]>(story ? [
    { id: 'play', show: true, label: playing ? 'Pause' : 'Play the example', key: 'Space', icon: playing ? 'pause' : 'play', pressed: playing, onclick: play },
    { id: 'back', show: true, label: 'Step back', key: '[', icon: 'left', disabled: at === 0, onclick: () => (stopPlay(), go(at - 1)) },
    { id: 'on', show: true, label: 'Step on', key: ']', icon: 'right', disabled: at >= last, onclick: () => (stopPlay(), go(at + 1, true)) },
    { id: 'look', label: 'See this step in the example', key: 'E', icon: 'look', onclick: () => goto(seeHref(at)) }
  ] : []);

  function keydown(e: KeyboardEvent) {
    if (!story || app.signin.open || (e.target as Element).closest('input, textarea, select, .scrim') || e.metaKey || e.ctrlKey || e.altKey) return;
    if (e.key === ' ' && !(e.target as Element).closest('button, a, summary, [role=slider]')) (play(), e.preventDefault());
    else if (e.key === '[') (stopPlay(), go(at - 1), e.preventDefault());
    else if (e.key === ']') (stopPlay(), go(at + 1, true), e.preventDefault());
    else if (e.key === 'e' || e.key === 'E') goto(seeHref(at));
  }
  function slider(e: KeyboardEvent) {
    const d = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
    if (d) (stopPlay(), go(at + d, d > 0), e.preventDefault(), e.stopPropagation());
  }
  let dragging = false;
  function pick(e: PointerEvent, el: HTMLElement) {
    const r = el.getBoundingClientRect();
    return Math.floor(((e.clientX - r.left) / r.width) * moments.length);
  }
  function seeHref(i: number) {
    if (!story) return '/';
    const s = moments[i]?.screen, t = story.team.id, run = story.problem.run_id;
    return s === 'home' || !run ? `/t/${t}` : s === 'problem' ? `/t/${t}/cases/${run}` : `/t/${t}/cases/${run}/proposal`;
  }
  // The five stages are the only names printed under the line: each at the first moment of its stage.
  const marks = $derived(moments.map((x, i) => (i === 0 || moments[i - 1].stage_n !== x.stage_n ? x.stage : '')));

  // The rule's band: one block per check against the limit, the checks in a row numbered.
  const band = $derived.by(() => {
    if (!story || !bandW) return null;
    const lim = story.problem.limit, W = Math.floor(bandW), H = desk ? 200 : 110, top = 6, h = H - top - 18;
    const vals = readings.map((r) => r.value).concat([lim]);
    const lo0 = Math.min(...vals), hi0 = Math.max(...vals), pad = (hi0 - lo0) * 0.6 || lim * 0.25 || 1;
    const lo = Math.max(0, lo0 - pad), hi = hi0 + pad;
    const y = (v: number) => top + h - ((v - lo) / (hi - lo)) * h;
    const yl = y(lim), n = Math.max(readings.length, 1), cw = W / n;
    const ceiling = line ? line.op === 'lte' : true;
    const blocks = readings.map((r, i) => ({ x: i * cw, v: r.value, bad: r.state !== 'holding', on: i < shown, label: hhmm(r.at), arrive: arrived != null && i === shown - 1 }));
    // the checks in a row that broke the rule: the readings up to the one that broke it
    const bi = readings.findIndex((r) => r.state === 'breached');
    const k = line?.consecutive_checks ?? 3;
    const discs = broken && bi >= 0 ? blocks.slice(Math.max(0, bi - k + 1), bi + 1) : [];
    return { W, H, top, h, y, yl, cw, out: broken ? 'z-br' : 'z-out', ceiling, blocks, discs };
  });
  const limitLabel = $derived(story ? `Limit ${story.problem.limit_words}` : '');
  const rd = $derived(shown ? readings[shown - 1] : null);
</script>

<svelte:window onkeydown={keydown} onpointerup={() => (dragging = false)} />

<PublicFrame title="Mandate: a treasury guard for Squads teams">
  <Screen title="Mandate, for teams on Squads" verdict="A treasury guard for Squads teams." sub="It checks your rules every hour and proposes fixes you sign. It can never move money itself." {kill} pin panelTitle={m ? `${m.stage_words} · ${hhmm(m.at)}` : 'How it works'}>
    {#snippet acts()}
      {#if story}<a class="btn alt" href="/t/{story.team.id}">Try the example{#if desk}<Icon name="right" />{/if}</a>{/if}
      {#if app.signedIn}<a class="btn" href="#connect"><Icon name="wallet" />Connect your Squads</a>{:else}<button class="btn" onclick={() => app.openSignIn()}><Icon name="wallet" />{desk ? "Connect your Squads" : "Connect"}</button>{/if}
    {/snippet}

    <section aria-label={story?.title ?? 'Example'}>
      <div class="stage">
        <Rail {tools} />
        <div class="stage-body">
          {#if exLoading}
            <Loading rows={3} label="Loading the example" />
          {:else if !story || !m}
            <div class="empty"><h2>Your rules, checked every hour.</h2><p class="muted">Sign in with a wallet that can sign for your Squads. Mandate reads who can sign, suggests rules from your treasury, and proposes a fix when one breaks.</p></div>
          {:else}
            {@const s = story}
            <div class="ex">
              <div class="ex-h"><b>{s.title}</b><span>{s.team.name}, recorded {s.sample.recorded_on}</span></div>
              <div class="cols">
                <div class="box rule">
                  <div class="lb"><span>{line ? problemWords(line).replace(/^./, (c) => c.toUpperCase()) : s.problem.rule}</span></div>
                  <p class="tx">{line ? plain(line.sentence) : s.problem.rule}</p>
                  <div class="cla-r">
                    <span class="rd">{#if sym}<span class="sym">{sym}</span>{/if} {rd?.display ?? ''}</span>
                    {#if at === 0}<StatusPill text="Over the limit" date="1 of {line?.consecutive_checks ?? 3} checks" kind="warn" />{:else if broken}<StatusPill text="Broken" date={firstTrip ? 'since ' + hhmm(firstTrip) : ''} settle={arrived === idx('broken')} />{:else}<StatusPill text="Holds" date={backAt ? hhmm(backAt) : ''} kind="ok" />{/if}
                  </div>
                  <div class="bandbox" bind:clientWidth={bandW}>
                    {#if band}
                      <svg viewBox="0 0 {band.W} {band.H}" width={band.W} height={band.H} role="img" aria-label="{sym} share of the treasury at each check, against the {s.problem.limit_words} limit">
                        {#if band.ceiling}
                          <rect x="0" y={band.top} width={band.W} height={Math.max(0, band.yl - band.top)} class={band.out} rx="8" />
                          <rect x="0" y={band.yl} width={band.W} height={Math.max(0, band.top + band.h - band.yl)} class="z-ok" rx="8" />
                        {:else}
                          <rect x="0" y={band.top} width={band.W} height={Math.max(0, band.yl - band.top)} class="z-ok" rx="8" />
                          <rect x="0" y={band.yl} width={band.W} height={Math.max(0, band.top + band.h - band.yl)} class={band.out} rx="8" />
                        {/if}
                        {#each band.blocks as b, i (i)}
                          {#if b.on}
                            <rect x={b.x + 4} y={band.y(b.v) - 4} width={band.cw - 8} height="8" rx="4" class={b.bad ? 'i-b' : 'i-a'} class:rise-in={b.arrive} />
                          {:else}
                            <rect x={b.x + 2} y={band.top + 2} width={band.cw - 4} height={band.h - 4} rx="6" class="z-st" />
                          {/if}
                          <text x={b.x + band.cw / 2} y={band.H - 3} class="tm" text-anchor="middle" style={b.on ? '' : 'fill:var(--ink-faint)'}>{b.label}</text>
                        {/each}
                        <line x1="0" x2={band.W} y1={Math.round(band.yl) + 0.5} y2={Math.round(band.yl) + 0.5} class="l-k" stroke-width="1" stroke-dasharray="4 3" />
                        <text x="8" y={band.ceiling ? band.top + band.h - 8 : band.top + 16} class="tb">{limitLabel}</text>
                        {#each band.discs as d, k (k)}
                          <g class:rise-in={arrived === idx('broken')} style="--i:{k + 2}"><circle cx={d.x + band.cw / 2} cy={band.y(d.v) - 14} r="7" class="i-b" /><text x={d.x + band.cw / 2} y={band.y(d.v) - 10} class="tm" text-anchor="middle" style="fill:var(--on-solid)">{k + 1}</text></g>
                        {/each}
                      </svg>
                    {/if}
                  </div>
                </div>
                <div class="box fix">
                  <div class="lb"><span>Fix to sign</span><span class="chip">{filed ? 'Proposed in Squads' : 'Not proposed yet'}</span></div>
                  {#if sized && s.fix}
                    <p class="what" class:rise-in={arrived === idx('sized')}>Sell <b>{tokens(s.fix.sell_amount)} {s.fix.sell_symbol}</b> for at least <b>{tokens(s.fix.min_received)} {s.fix.buy_symbol}</b>.</p>
                    {#if saleUsd != null}<p class="sub">Worth about {usd(sig3(saleUsd))}.</p>{/if}
                  {:else}
                    <div class="blank"></div><div class="blank" style="width:62%"></div>
                    <p class="sub">{past('opened') ? 'Mandate is looking into it. No fix yet.' : 'No fix yet.'}</p>
                  {/if}
                  <div class="chk" class:on={checked}>
                    {#each [0, 1, 2, 3] as i (i)}<i class="punch" class:done={checked} class:punch-in={arrived === idx('checked')} style="--i:{i}"></i>{/each}
                    <span>{checked ? '4 safety checks passed' : 'Safety checks not run yet'}</span>
                  </div>
                  <p class="proposed-by"><Icon name="robot" />{filed && s.fix ? `Proposed by the agent at ${hhmm(s.fix.proposed_at)}. It can never sign.` : 'The agent can never sign.'}</p>
                  <div class="sigs" style="--n:{Math.min(need, 3)}">
                    {#each Array.from({ length: Math.min(need, 3) }, (_, k) => k) as k (k)}
                      {@const g = s.signatures[k]}
                      {#if signed && g}<Signature label={g.name} state="signed" time={hhmm(g.at)} animate={arrived === idx('signed')} />{:else}<Signature label="Signature {k + 1} of {need}" state="empty" />{/if}
                    {/each}
                  </div>
                  <div class="foot2">
                    <span>{#if filed}<Seats signed={signed ? need : 0} {need} />&nbsp; {signed ? need : 0} of {need} signatures{:else}Signers approve or reject in Squads, never here.{/if}</span>
                    {#if signed && s.carried_out}<StatusPill text="Carried out" date={hhmm(s.carried_out.at)} kind="ok" settle={arrived === idx('signed')} />{/if}
                  </div>
                </div>
              </div>
            </div>
            <div class="scr" role="slider" tabindex="0" aria-label="Moment in the example" aria-valuemin="1" aria-valuemax={moments.length} aria-valuenow={at + 1} aria-valuetext="{m.stage_words}. {m.title}" onkeydown={slider}
              onpointerdown={(e) => { stopPlay(); dragging = true; const i = pick(e, e.currentTarget.querySelector('.sts') as HTMLElement); go(i, i === at + 1); }}
              onpointermove={(e) => { if (dragging) go(pick(e, e.currentTarget.querySelector('.sts') as HTMLElement)); }}>
              <div class="rule2" style="left:calc(100% / {moments.length * 2});right:calc(100% / {moments.length * 2})"></div><div class="done" style="left:calc(100% / {moments.length * 2});width:calc({at} * 100% / {moments.length})"></div>
              <div class="sts" style="grid-template-columns:repeat({moments.length}, minmax(0, 1fr))">
                {#each moments as x, i (x.id)}
                  <span class="st" class:on={i < at} class:cur={i === at} aria-hidden="true">
                    <span class="pt" class:breathe={i === at}></span><span class="nm">{i === at ? x.title : marks[i]}</span><span class="tm">{i === at ? hhmm(x.at) : ''}</span><span class="n">{i + 1}</span>
                  </span>
                {/each}
              </div>
              <div class="scr-now"><b>{m.stage_words}</b> {#if m.title !== m.stage}<span>{m.title}</span>{/if} <span class="faint">{hhmm(m.at)}</span></div>
            </div>
          {/if}
        </div>
      </div>
      <div class="under"><span></span><span class="foot">Times are UTC · Prices: Data by CoinGecko API</span></div>
    </section>

    <div class="below">
      <div class="two2">
        <section class="sheet" aria-label="What the agent can and cannot do">
          <div class="bar"><span>What the agent can and cannot do</span></div>
          <table class="tbl never"><tbody>
            {#each [['Propose a fix in Squads', true, "In Squads, the agent's key is allowed to propose and nothing else."], ['Sign a fix', false, 'The agent can never do this. Squads does not allow it.'], ['Carry out a fix', false, 'Only a signer can, after enough signatures.'], ['Hold a key that moves money', false, "Your keys stay in your wallets. Mandate keeps only the agent's key, encrypted."]] as [a, on, how] (a)}
              <tr><td>{#if on}<span class="tick" role="img" aria-label="Yes"><Icon name="check" /></span>{:else}<span class="tick no" role="img" aria-label="No"></span>{/if}{a}</td><td>{#if on}<StatusPill text="Can" kind="ok" />{:else}<StatusPill text="Never" kind="ink" />{/if}</td><td class="muted">{how}</td></tr>
            {/each}
          </tbody></table>
        </section>
        <section class="sheet" id="connect" aria-label="Connect your Squads">
          <div class="bar"><span>Connect your Squads in 4 steps</span></div>
          <div class="steps4">
            <div><b class="k">1</b><span>Sign in with a wallet that can sign for your Squads.</span></div>
            <div><b class="k">2</b><span>Pick your Squads. Mandate reads who can sign.</span></div>
            <div><b class="k">3</b><span>Add the agent's key in Squads, allowed to propose only.</span></div>
            <div><b class="k">4</b><span>Pick your rules. The agent suggests them; you choose.</span></div>
          </div>
          <div style="padding:4px 16px 16px">
            {#if app.signedIn}<p class="faint" style="font-size:13px">Signed in. Your teams are on <a href="/account">Account</a>.</p>
            {:else}<button class="btn pen" onclick={() => app.openSignIn()}><Icon name="wallet" />Connect your Squads</button>{/if}
          </div>
        </section>
      </div>
    </div>

    {#snippet panel()}
      {#if m}
        <h2 class="pt-h">{m.title}</h2>
        <p class="say">{m.says}</p>
        <div class="can">
          <div><div class="lab">The agent could</div><ul>{#each m.could as t (t)}<li><span class="tick" role="img" aria-label="Yes"><Icon name="check" /></span><span>{t}</span></li>{/each}</ul></div>
          <div><div class="lab">It could not</div><ul>{#each m.couldnt as t (t)}<li><span class="tick no" role="img" aria-label="No"></span><span>{t}</span></li>{/each}</ul></div>
        </div>
        <a class="btn alt" href={seeHref(at)} style="justify-self:start"><Icon name="look" />See this step in the example</a>
        <details class="more"><summary>Where the numbers come from</summary><dl class="kv"><dt>Prices and pools</dt><dd>CoinGecko API</dd><dt>Treasury and signatures</dt><dd>Solana</dd><dt>Fixes to sign</dt><dd>Squads</dd></dl></details>
      {:else}
        <p class="say">A rule breaks, Mandate looks into it and proposes a fix in Squads with a key that can propose and nothing else. Your signers approve or reject it.</p>
      {/if}
    {/snippet}
  </Screen>
</PublicFrame>

<style>
  /* S01, from the prototype's index.html */
  .ex { display: grid; gap: 16px; user-select: none; }
  .ex-h { display: flex; justify-content: space-between; align-items: baseline; gap: 12px; }
  .ex-h b { font: 600 15px var(--f-form); }
  .ex-h span { font-size: 13px; color: var(--ink-faint); }
  .cols { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 16px; align-items: stretch; }
  .box { background: var(--field); border-radius: var(--r-xl); box-shadow: var(--sh-card); min-width: 0; display: flex; flex-direction: column; padding: 16px 18px 18px; gap: 12px; }
  .box .lb { display: flex; justify-content: space-between; align-items: center; gap: 8px; font-size: 13px; color: var(--ink-faint); font-weight: 500; }
  .box .lb .chip { font-size: 12px; font-weight: 600; color: var(--ink-soft); background: var(--stock-deep); border-radius: 999px; padding: 2px 10px; }
  .box .tx { font: 500 16px/1.4 var(--f-form); color: var(--ink); }
  .cla-r { display: flex; justify-content: space-between; align-items: center; gap: 10px; min-height: 44px; }
  .cla-r .rd { font: 600 36px/1 var(--f-form); letter-spacing: -0.03em; }
  .cla-r .rd .sym { font: 600 14px var(--f-form); letter-spacing: 0; color: var(--ink-faint); margin-right: 6px; vertical-align: 8px; }
  .bandbox { flex: 1; min-height: 110px; }
  .bandbox svg { display: block; }
  .what { font: 600 19px/1.35 var(--f-form); letter-spacing: -0.01em; text-wrap: balance; }
  .what b { font-weight: 700; }
  .sub { font-size: 14px; color: var(--ink-soft); }
  .box .blank { min-height: 24px; }
  .chk { display: flex; gap: 6px; align-items: center; font-size: 14px; color: var(--ink-faint); padding: 10px 12px; background: var(--stock); border-radius: var(--r-lg); }
  .chk span { margin-left: 6px; }
  .chk.on span { color: var(--ink); font-weight: 600; }
  .sigs { display: grid; grid-template-columns: repeat(var(--n, 2), minmax(0, 1fr)); gap: 10px; }
  .sigs :global(.sig .box) { height: 54px; }
  .sigs :global(.sig .who) { flex-direction: column; gap: 0; line-height: 1.35; font-size: 13px; }
  .sigs :global(.sig .printed) { font-size: 11px; letter-spacing: 0.02em; }
  .foot2 { display: flex; justify-content: space-between; align-items: center; gap: 8px; min-height: 30px; font-size: 14px; color: var(--ink-soft); margin-top: auto; }
  .foot2 > span:first-child { display: inline-flex; align-items: center; gap: 8px; }
  .scr { position: relative; margin: 20px 0 0; padding: 0 2px; touch-action: none; user-select: none; }
  .scr .rule2 { position: absolute; left: calc(100% / 22); right: calc(100% / 22); top: 9px; height: 4px; border-radius: 2px; background: var(--stock-deep); }
  .scr .done { position: absolute; left: calc(100% / 22); top: 9px; height: 4px; border-radius: 2px; background: var(--accent); }
  .scr .sts { display: grid; position: relative; }
  .st { background: none; border: 0; padding: 0 0 2px; display: grid; justify-items: center; gap: 4px; color: var(--ink-faint); min-width: 0; min-height: 58px; align-content: start; border-radius: var(--r-md); }
  .st .pt { width: 12px; height: 12px; border-radius: 50%; background: var(--field); box-shadow: inset 0 0 0 2px var(--edge); margin-top: 5px; }
  .st.on .pt { background: var(--accent); box-shadow: none; }
  .st.cur .pt { width: 22px; height: 22px; margin-top: 0; background: var(--accent); box-shadow: 0 0 0 4px var(--accent-tint); }
  .st .nm { font: 500 13px/1.2 var(--f-form); white-space: nowrap; color: var(--ink-soft); }
  .st .tm { font-size: 12px; }
  .st.cur .nm { color: var(--ink); font-weight: 700; }
  .st .n { display: none; }
  .scr-now { display: none; margin-top: 8px; font-size: 14px; color: var(--ink-soft); }
  .pt-h { font: 600 20px/1.25 var(--f-hand); }
  .can { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
  .can ul { list-style: none; margin: 8px 0 0; padding: 0; display: grid; gap: 8px; font-size: 14px; }
  .can li { display: grid; grid-template-columns: 18px 1fr; gap: 8px; align-items: start; line-height: 1.35; }
  details.more summary { cursor: pointer; font-size: 13px; color: var(--ink-soft); }
  details.more .kv { margin-top: 6px; }
  .two2 { display: grid; grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr); gap: var(--s5); align-items: start; }
  .never td:first-child { width: 38%; white-space: nowrap; font-weight: 600; }
  .never td:first-child .tick { margin-right: 8px; }
  .never td:nth-child(2) { white-space: nowrap; width: 72px; }
  .steps4 { display: grid; gap: 0; padding: 4px 0; }
  .steps4 div { display: grid; grid-template-columns: 28px 1fr; gap: 12px; padding: 10px 16px; align-items: start; }
  .steps4 b.k { width: 28px; height: 28px; border-radius: 50%; display: grid; place-items: center; font: 600 13px var(--f-form); background: var(--accent-tint); color: var(--accent-ink); }
  .steps4 span { line-height: 1.45; padding-top: 4px; }
  @media (prefers-reduced-motion: no-preference) {
    :global(html:not(.rm)) .punch-in { animation: punch 150ms var(--e-press) both; animation-delay: calc(var(--i, 0) * 150ms); }
    :global(html:not(.rm)) .scr .done { transition: width var(--d-enter) var(--e-out); }
  }
  @keyframes punch { from { scale: 0.3; opacity: 0; } }
  @media (pointer: coarse) { .scr { min-height: 44px; } }
  @media (max-width: 1023px) {
    .cols { grid-template-columns: minmax(0, 1fr); gap: 12px; }
    .ex-h span { display: none; }
    .box { padding: 14px; }
    .cla-r .rd { font-size: 30px; }
    .what { font-size: 17px; }
    .sigs { gap: 6px; }
    .stage-body { display: flex; flex-direction: column; }
    .scr { order: -1; margin: 0 0 14px; }
    .st { min-height: 0; }
    .st .nm, .st .tm { display: none; }
    .st .n { display: block; font-size: 12px; }
    .st.cur .n { font-weight: 700; color: var(--ink); }
    .scr-now { display: block; }
    .can { grid-template-columns: 1fr; }
    .two2 { grid-template-columns: minmax(0, 1fr); }
    .never td:first-child { white-space: normal; width: auto; }
    .never td:first-child .tick { display: none; }
    .bandbox { min-height: 110px; }
  }
</style>
