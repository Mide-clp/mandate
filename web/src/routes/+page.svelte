<!-- S01 Front door. The promise line, then the example: the demo team's one problem, read from the API (the rule,
     its readings, the fix the agent chose, who must sign), stepped through the eleven steps a problem passes.
     Steps the recording has not reached are drawn un-inked and say so; nothing is made up. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { api, teamPath } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import type { Kill, LineDetail, Policy, Run, Treasury, Line } from '$lib/types';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import StatusPill from '$lib/ui/StatusPill.svelte';
  import Signature from '$lib/ui/Signature.svelte';
  import Seats from '$lib/ui/Seats.svelte';
  import Rail, { type Tool } from '$lib/ui/Rail.svelte';
  import Loading from '$lib/ui/Loading.svelte';
  import { num, usd, hhmm, plural } from '$lib/format';
  import { STEPS, plain, problemWords } from '$lib/words';
  import { fmtv } from '$lib/rules/rule';

  type Example = { team: number; policy: Policy; line: Line; detail: LineDetail | null; run: Run | null; treasury: Treasury | null };
  let ex = $state<Example | null>(null);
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
      // Signed out, the API's default team is the demo team (viewer access); /api/me names it.
      const me = await api<{ team: { id: number; is_demo: boolean; name?: string } | null }>('/api/me');
      teamName = me.team?.name ?? '';
      const demo = app.demoId ?? (me.team?.is_demo ? me.team.id : null);
      if (!demo) return;
      const policy = await api<Policy>(teamPath(demo, 'policy'));
      const lc = policy.lifecycle;
      const line = policy.lines.find((l) => l.number === lc?.line_number) ?? policy.lines.find((l) => l.state === 'breached') ?? policy.lines[0];
      if (!line) return;
      const [detail, run, treasury] = await Promise.all([
        api<LineDetail>(teamPath(demo, `policy/lines/${line.line_id}`)).catch(() => null),
        lc?.run_id ? api<Run>(teamPath(demo, `runs/${lc.run_id}`)).catch(() => null) : Promise.resolve(null),
        api<Treasury>(teamPath(demo, 'treasury')).catch(() => null)
      ]);
      ex = { team: demo, policy, line, detail, run, treasury };
      at = reachedTo();
    } catch {
      ex = null;
    } finally {
      exLoading = false;
    }
  }

  /** The last step the recording reached. */
  function reachedTo() {
    const r = ex?.policy.lifecycle?.reached ?? [];
    let last = 0;
    STEPS.forEach((s, i) => r.includes(s.id) && (last = i));
    return last;
  }
  const last = $derived(ex ? reachedTo() : 0);
  const reached = (i: number) => i <= last;

  // What the example knows, in the team's own figures.
  const plan = $derived(ex?.run?.plans?.find((p) => p.id === ex?.run?.chosen_plan_id) ?? null);
  // The fix card and the step buttons show only once the example holds a fix (the interim fix in review 1, finding 1).
  const hasFix = $derived(!!plan && last >= 5);
  const readings = $derived([...(ex?.detail?.readings ?? [])].sort((a, b) => a.at.localeCompare(b.at)));
  const firstTrip = $derived(ex?.detail?.events.find((e) => e.kind === 'tripped')?.at ?? readings.find((r) => r.state !== 'holding')?.at ?? null);
  const breachedAt = $derived(ex?.detail?.events.find((e) => e.kind === 'breached')?.at ?? null);
  const signers = $derived((ex?.treasury?.members ?? []).filter((m) => !m.is_agent));
  const need = $derived(ex?.treasury?.threshold ?? 0);
  const symbol = $derived(plan?.sell_symbol ?? (ex?.line.reading?.sentence.match(/ for ([A-Z0-9]{2,10})\b/)?.[1] ?? ''));
  const stepAt = (i: number) => {
    const id = STEPS[i].id;
    if (id === 'tripping') return firstTrip;
    if (id === 'breached') return breachedAt;
    if (id === 'investigated') return ex?.run?.started_at ?? null;
    if (id === 'sized') return ex?.run?.finished_at ?? null;
    if (id === 'checked') return ex?.policy.last_check?.at ?? null;
    if (id === 'written') return ex?.policy.in_force_since ?? null;
    return null;
  };
  // Readings visible at each step: none before the first trip, all from Confirmed on.
  const shown = $derived(at >= 3 ? readings.length : at === 2 ? 1 : 0);
  // The example team is named as the app names it, so the front door and Home agree (review 1, finding 6).
  let teamName = $state('');
  const exampleTitle = $derived(last >= 9 ? 'Example: one problem, found and fixed' : last >= 5 ? 'Example: one problem, found and a fix chosen' : 'Example: one problem, found');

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
  const tools = $derived<Tool[]>(ex ? [
    { id: 'play', show: hasFix, label: playing ? 'Pause' : 'Play the example', key: 'Space', icon: playing ? 'pause' : 'play', pressed: playing, onclick: play },
    { id: 'back', show: hasFix, label: 'Step back', key: '[', icon: 'left', disabled: at === 0, onclick: () => (stopPlay(), go(at - 1)) },
    { id: 'on', show: hasFix, label: 'Step on', key: ']', icon: 'right', disabled: at >= last, onclick: () => (stopPlay(), go(at + 1, true)) },
    { id: 'look', label: 'See this step in the example', key: 'E', icon: 'look', onclick: () => goto(seeHref(at)) }
  ] : []);

  function keydown(e: KeyboardEvent) {
    if (!ex || app.signin.open || (e.target as Element).closest('input, textarea, select, .scrim') || e.metaKey || e.ctrlKey || e.altKey) return;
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
    return Math.floor(((e.clientX - r.left) / r.width) * STEPS.length);
  }
  function seeHref(i: number) {
    if (!ex) return '/';
    const s = STEPS[i].see, run = ex.policy.lifecycle?.run_id;
    return s === 'home' || !run ? `/t/${ex.team}` : s === 'case' ? `/t/${ex.team}/cases/${run}` : `/t/${ex.team}/cases/${run}/proposal`;
  }

  // The rule's band: one block per check against the limit, the checks in a row numbered.
  const band = $derived.by(() => {
    if (!ex || !bandW) return null;
    const l = ex.line, W = Math.floor(bandW), H = desk ? 200 : 110, top = 6, h = H - top - 18;
    const vals = readings.map((r) => r.value ?? 0).concat([l.threshold]);
    const lo0 = Math.min(...vals), hi0 = Math.max(...vals), pad = (hi0 - lo0) * 0.6 || l.threshold * 0.25 || 1;
    const lo = Math.max(l.gauge.min, lo0 - pad), hi = Math.min(l.gauge.max, hi0 + pad);
    const y = (v: number) => top + h - ((v - lo) / (hi - lo)) * h;
    const yl = y(l.threshold), n = Math.max(readings.length, 1), cw = W / n;
    const broken = at >= 2 && at <= 9;
    const ceiling = l.op === 'lte';
    const out = broken ? 'z-br' : 'z-out';
    const blocks = readings.map((r, i) => ({ x: i * cw, v: r.value ?? 0, bad: r.state !== 'holding', on: i < shown, label: hhmm(r.at), arrive: arrived != null && i === shown - 1 }));
    return { W, H, top, h, y, yl, cw, out, ceiling, blocks, discs: at >= 3 ? blocks.filter((b) => b.bad).slice(-ex.line.consecutive_checks) : [] };
  });
  const limitLabel = $derived(ex ? (ex.line.unit === 'count' ? fmtv(ex.line, ex.line.threshold, false, 'limit') : 'Limit ' + fmtv(ex.line, ex.line.threshold, false, 'limit')) : '');
  // The five stages a problem goes through (review 1, finding 10): the track labels only these; the 11 steps sit inside them.
  const STAGE_OF: Record<string, number> = { tripping: 1, breached: 1, investigated: 2, sized: 2, guarded: 2, proposed: 3, signed: 4, executed: 4, checked_again: 5 };
  const STAGE_NAMES = ['Found', 'Looked into', 'Fix waiting', 'Signed', 'Back within limit'];
  const stageLine = (i: number) => { const n = STAGE_OF[STEPS[i].id]; return n ? `Stage ${n} of 5: ${STAGE_NAMES[n - 1]}` : 'Before the problem'; };
  const rd = $derived(at >= 2 && readings.length ? readings[Math.min(shown, readings.length) - 1] : null);

  const step = $derived(STEPS[at]);
  const filed = $derived(at >= 7 && reached(7));
  const signedStep = $derived(at >= 8 && reached(8));
</script>

<svelte:window onkeydown={keydown} onpointerup={() => (dragging = false)} />

<PublicFrame title="Mandate: a treasury guard for Squads teams">
  <Screen title="Mandate, for teams on Squads" verdict="A treasury guard for Squads teams." sub="It checks your rules every hour and proposes fixes you sign. It can never move money itself." {kill} pin panelTitle={ex ? `${stageLine(at)}${stepAt(at) ? ' · ' + hhmm(stepAt(at)) : ''}` : 'How it works'}>
    {#snippet acts()}
      {#if ex}<a class="btn alt" href="/t/{ex.team}">Try the example{#if desk}<Icon name="right" />{/if}</a>{/if}
      {#if app.signedIn}<a class="btn" href="#connect"><Icon name="wallet" />Connect your Squads</a>{:else}<button class="btn" onclick={() => app.openSignIn()}><Icon name="wallet" />{desk ? "Connect your Squads" : "Connect"}</button>{/if}
    {/snippet}

    <section aria-label={exampleTitle}>
      <div class="stage">
        <Rail {tools} />
        <div class="stage-body">
          {#if exLoading}
            <Loading rows={3} label="Loading the example" />
          {:else if !ex}
            <div class="empty"><h2>Your rules, checked every hour.</h2><p class="muted">Sign in with a wallet that can sign for your Squads. Mandate reads who can sign, suggests rules from your treasury, and proposes a fix when one breaks.</p></div>
          {:else}
            {@const l = ex.line}
            <div class="ex">
              <div class="ex-h"><b>{exampleTitle}</b><span>{teamName || ex.treasury?.name || 'The example team'}{app.mode?.recorded_on ? `, recorded ${app.mode.recorded_on}` : ''}</span></div>
              <div class="cols" class:solo={!hasFix}>
                <div class="box rule">
                  <div class="lb"><span>{problemWords(l).replace(/^./, (c) => c.toUpperCase())}</span></div>
                  <p class="tx">{plain(l.sentence, ex.policy.lines)}</p>
                  <div class="cla-r">
                    <span class="rd">{#if symbol}<span class="sym">{symbol}</span>{/if} {rd ? rd.display : at < 2 ? (readings[0]?.display ?? '') : ''}</span>
                    {#if at < 2}<StatusPill text="Holds" kind="ok" />{:else if at === 2}<StatusPill text="Over the limit" date="1 of {l.consecutive_checks} checks" kind="warn" />{:else if at <= 9}<StatusPill text="Broken" date={firstTrip ? 'since ' + hhmm(firstTrip) : ''} settle={arrived === 3} />{:else}<StatusPill text="Holds" kind="ok" />{/if}
                  </div>
                  <div class="bandbox" bind:clientWidth={bandW}>
                    {#if band}
                      <svg viewBox="0 0 {band.W} {band.H}" width={band.W} height={band.H} role="img" aria-label="{symbol} share at each check against the limit">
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
                          <g class:rise-in={arrived === 3} style="--i:{k + 2}"><circle cx={d.x + band.cw / 2} cy={band.y(d.v) - 14} r="7" class="i-b" /><text x={d.x + band.cw / 2} y={band.y(d.v) - 10} class="tm" text-anchor="middle" style="fill:var(--on-solid)">{k + 1}</text></g>
                        {/each}
                      </svg>
                    {/if}
                  </div>
                </div>
                {#if hasFix}
                <div class="box fix">
                  <div class="lb"><span>Fix to sign</span><span class="chip">{filed ? 'Proposed in Squads' : 'Not proposed yet'}</span></div>
                  {#if at >= 5 && plan}
                    <p class="what" class:rise-in={arrived === 5}>Sell <b>{num(plan.sell_amount)} {plan.sell_symbol}</b> for at least <b>{num(plan.expected_out)} {plan.buy_symbol}</b>.</p>
                    <p class="sub">Worth about {usd(plan.sell_usd)}.{plan.steps > 1 ? ` The first of ${plan.steps} steps.` : ''}</p>
                  {:else}
                    <div class="blank"></div><div class="blank" style="width:62%"></div>
                    <p class="sub">Mandate is still looking into it. No fix yet.</p>
                  {/if}
                  <div class="chk" class:on={at >= 6}>
                    {#each [0, 1, 2, 3] as i (i)}<i class="punch" class:done={at >= 6} class:punch-in={arrived === 6} style="--i:{i}"></i>{/each}
                    <span>{at >= 6 ? '4 safety checks passed' : 'Safety checks not run yet'}</span>
                  </div>
                  <p class="proposed-by"><Icon name="robot" />{filed ? 'Proposed by the agent. It can never sign.' : 'The agent can never sign.'}</p>
                  <div class="sigs" style="--n:{Math.min(need, 3)}">
                    {#each Array.from({ length: Math.min(need, 3) }, (_, k) => k) as k (k)}
                      <Signature label={signedStep && signers[k] ? signers[k].label : `Signature ${k + 1} of ${need}`} state={signedStep ? 'signed' : 'empty'} animate={arrived === 8} />
                    {/each}
                  </div>
                  <div class="foot2">
                    <span>{#if filed}<Seats signed={signedStep ? need : 0} {need} />&nbsp; {signedStep ? `${need} of ${need} signatures` : `0 of ${need} signatures`}{:else}Signers approve or reject in Squads, never here.{/if}</span>
                    {#if at >= 9}<StatusPill text="Carried out" kind="ok" settle={arrived === 9} />{/if}
                  </div>
                </div>
                {/if}
              </div>
            </div>
            <div class="scr" role="slider" tabindex="0" aria-label="Step of the example" aria-valuemin="1" aria-valuemax="11" aria-valuenow={at + 1} aria-valuetext="{stageLine(at)}, {step.name}" onkeydown={slider}
              onpointerdown={(e) => { stopPlay(); dragging = true; const i = pick(e, e.currentTarget.querySelector('.sts') as HTMLElement); go(i, i === at + 1); }}
              onpointermove={(e) => { if (dragging) go(pick(e, e.currentTarget.querySelector('.sts') as HTMLElement)); }}>
              <div class="rule2"></div><div class="done" style="width:calc({at} * 100% / 11)"></div>
              <div class="sts">
                {#each STEPS as s, i (s.id)}
                  <button class="st pick" class:on={i < at} class:cur={i === at} class:later={!reached(i)} tabindex="-1" aria-label="Step {i + 1}, {s.name}{reached(i) ? '' : ', not reached in this example yet'}">
                    <span class="pt" class:breathe={i === at}></span><span class="nm">{s.mark ?? ''}</span><span class="tm">{i === at && stepAt(i) ? hhmm(stepAt(i)) : ''}</span><span class="n">{i + 1}</span>
                  </button>
                {/each}
              </div>
              <div class="scr-now"><b>{stageLine(at)}</b> <span>{step.name}</span> <span class="faint">{stepAt(at) ? hhmm(stepAt(at)) : ''}</span></div>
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
              <tr><td>{a}</td><td>{#if on}<StatusPill text="Can" kind="ok" />{:else}<StatusPill text="Never" kind="ink" />{/if}</td><td class="muted">{how}</td></tr>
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
      {#if ex}
        <h2 class="pt-h">{step.name}</h2>
        <p class="say">{step.says}</p>
        {#if !reached(at)}<p class="faint">The example has not reached this step yet.</p>{/if}
        <div class="can">
          <div><div class="lab">Could</div><ul>{#each step.could as t (t)}<li><span class="mk" aria-hidden="true"><Icon name="check" /></span><span>{t}</span></li>{/each}</ul></div>
          <div><div class="lab">Could not</div><ul>{#each step.couldnt as t (t)}<li><span class="mk no" aria-hidden="true"><Icon name="cross" /></span><span>{t}</span></li>{/each}</ul></div>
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
  .cols.solo { grid-template-columns: minmax(0, 1fr); }
  .mk { display: inline-grid; place-items: center; width: 18px; height: 18px; color: var(--accent-ink); flex: none; }
  .mk.no { color: var(--ink-faint); }
  .mk :global(svg) { width: 14px; height: 14px; }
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
  .scr .sts { display: grid; grid-template-columns: repeat(11, minmax(0, 1fr)); position: relative; }
  .st { background: none; border: 0; padding: 0 0 2px; display: grid; justify-items: center; gap: 4px; color: var(--ink-faint); min-width: 0; min-height: 58px; align-content: start; border-radius: var(--r-md); }
  .st .pt { width: 12px; height: 12px; border-radius: 50%; background: var(--field); box-shadow: inset 0 0 0 2px var(--edge); margin-top: 5px; }
  .st.on .pt { background: var(--accent); box-shadow: none; }
  .st.cur .pt { width: 22px; height: 22px; margin-top: 0; background: var(--accent); box-shadow: 0 0 0 4px var(--accent-tint); }
  .st.later { cursor: not-allowed; }
  .st.later .pt { box-shadow: inset 0 0 0 2px var(--rule); }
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
    .bandbox { min-height: 110px; }
  }
</style>
