<!-- A team's rules in full: each rule with its current number, its limit and its hourly checks. A row opens in place.
     A member can change a limit, remove a rule, add a rule that Mandate can check, or pause Mandate for the team. -->
<script lang="ts">
  import Credit from '$lib/research/Credit.svelte';
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { ApiError, api, send, teamPath } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import { every, hhmm, short, usd } from '$lib/format';
  import { dd, ddt } from '$lib/desk';
  import { plain } from '$lib/words';
  import { bad, ceiling, fmtv, limitCell } from '$lib/rules/rule';
  import type { Line, Me, Policy } from '$lib/types';
  import {
    FIXED, LINE_WORD, metricSentence, teamTitle, canWrite, forgetTeams, getControls, getLookedInto, getPolicy, getSuggestions, getTeamMe, hours, lineBody, lineNow, lineSt, lineSub, lineText, openSuggestions,
    previewLine, savePolicy, teamAt, type Suggestion, type LookedInto, type Controls, type LineBody, type Metric, type Part, type TeamAt
  } from '$lib/squads/team';
  import Icon from '$lib/kit/Icon.svelte';
  import Mark from '$lib/kit/Mark.svelte';
  import Dialog from '$lib/kit/Dialog.svelte';
  import Foot from '$lib/kit/Foot.svelte';
  import MembersOnly from '$lib/squads/MembersOnly.svelte';

  const address = $derived((page.params.address ?? '').trim());
  const back = $derived(`/check/${encodeURIComponent(address)}`);
  const hourly = $derived(every(app.mode?.check_minutes));

  let team = $state<TeamAt | null | undefined>(undefined);
  let policy = $state<Policy | null>(null);
  let ctl = $state<Controls | null>(null);
  let me = $state<Me | null>(null);
  let sugg = $state<Suggestion[]>([]);
  let looked = $state<LookedInto[]>([]);
  let metrics = $state<Metric[]>([]);
  let err = $state('');
  let openId = $state<number | null>(null);
  let wide = $state(true);

  async function reload(id: number) {
    const [p, c] = await Promise.allSettled([getPolicy(id, '7d'), getControls(id)]);
    if (p.status === 'fulfilled') policy = p.value;
    else err = p.reason instanceof ApiError ? p.reason.sentence : 'Try again in a minute.';
    if (c.status === 'fulfilled') ctl = c.value;
  }
  $effect(() => {
    const a = address;
    void app.wallet;
    void app.me?.teams?.length;
    team = undefined;
    policy = null;
    err = '';
    teamAt(a).then(async (t) => {
      if (a !== address) return;
      if (!t) return void (team = null);
      getTeamMe(t.id).then((m) => (me = m), () => {});
      getSuggestions(t.id).then((ss) => (sugg = ss), () => {});
      getLookedInto(t.id).then((x) => (looked = x), () => {});
      api<Metric[]>('/api/policy/metrics').then((m) => (metrics = m ?? []), () => {});
      await reload(t.id);
      team = t;
      const want = Number(page.url.searchParams.get('r'));
      const ls = policy?.lines ?? [];
      openId = (ls.find((l) => l.number === want) ?? ls.find((l) => l.state === 'breached') ?? ls[0])?.id ?? null;
    }, () => (team = null));
  });
  $effect(() => {
    const m = matchMedia('(min-width: 861px)');
    const on = () => (wide = m.matches);
    on();
    m.addEventListener('change', on);
    return () => m.removeEventListener('change', on);
  });

  const lines = $derived(policy?.lines ?? []);
  const member = $derived(canWrite(me));
  const broken = $derived(lines.filter((l) => l.state === 'breached').length);
  const outside = $derived(lines.filter((l) => l.state === 'tripping').length);
  // The suggestions, apart from the broken rules. Each broken rule has its own suggestion_id, or the core's reason
  // there is none (no_suggestion). A change for something else, such as who must sign, is never paired with a rule.
  const suggLine = $derived.by(() => {
    if (paused) return '';
    const out: string[] = [];
    const brk = lines.filter((l) => l.state === 'breached');
    const withOne = brk.filter((l) => l.suggestion_id != null);
    if (withOne.length) out.push(`A change is suggested for ${withOne.length === brk.length ? (brk.length === 1 ? 'it' : 'each') : withOne.length === 1 ? 'one of them' : `${withOne.length} of them`}.`);
    for (const l of brk.filter((l) => l.suggestion_id == null && whyNone(l))) out.push(brk.length === 1 ? whyNone(l)! : `${lineText(l, lines)}: ${lc(whyNone(l)!)}`);
    // Mandate looked into who must sign and decided no change is needed
    for (const x of looked.filter((x) => x.kind === 'signers' && x.decision === 'decline')) out.push(`For who must sign, ${lc(x.sentence)}`);
    const ruleIds = new Set(lines.map((l) => l.suggestion_id).filter((x) => x != null));
    for (const x of openSuggestions(sugg).filter((x) => !ruleIds.has(x.id))) out.push(`${brk.length ? 'Apart from the rules, Mandate suggests' : 'Mandate suggests'}: ${x.title.replace(/\.?$/, '.')}`);
    return out.join(' ');
  });
  const watchPart = $derived(ctl?.parts.find((p) => p.part === 'watch') ?? null);
  const paused = $derived(!!ctl?.killed || !!policy?.watch_paused || !!watchPart?.paused);
  const who = (by: string | null | undefined) => (!by ? '' : by === 'operator' ? 'Mandate' : by === app.wallet ? 'you' : short(by));
  const pausedBy = $derived(ctl?.killed ? { by: ctl.killed_by_service ? 'operator' : ctl.killed_by, at: ctl.killed_at } : watchPart?.paused ? { by: watchPart.by_service ? 'operator' : watchPart.by, at: watchPart.at } : null);
  const NUM = ['No', 'One', 'Two', 'Three', 'Four', 'Five', 'Six', 'Seven', 'Eight', 'Nine'];
  const head = $derived.by(() => {
    if (paused) return 'Mandate is paused for this team. Nothing is checked or suggested.';
    const n = lines.length, first = `${n} ${n === 1 ? 'rule' : 'rules'}.`;
    if (broken) return `${first} ${broken} ${broken === 1 ? 'is' : 'are'} broken.`;
    if (outside) return `${first} ${outside} ${outside === 1 ? 'is outside its limit' : 'are outside their limits'}. None is broken.`;
    return `${first} ${lines.every((l) => l.state === 'holding') ? 'Every one is within its limit.' : 'None is outside its limit.'}`;
  });

  // ---- the chart of one rule: one point for each day at the hour of the last check, then the last three checks ----
  type Pt = { v: number; at: Date; last: boolean };
  function points(l: Line): Pt[] {
    const s = l.series ?? [], n = s.length, to = policy?.series_to ? new Date(policy.series_to) : null;
    if (!n || !to) return [];
    const idx = [...[6, 5, 4, 3, 2, 1].map((k) => n - 1 - 24 * k), n - 3, n - 2, n - 1].filter((i, j, a) => i >= 0 && a.indexOf(i) === j).sort((a, b) => a - b);
    return idx.filter((i) => s[i] != null).map((i) => ({ v: s[i] as number, at: new Date(to.getTime() - (n - 1 - i) * 3600000), last: i === n - 1 }));
  }
  function chart(l: Line) {
    const ps = points(l);
    if (ps.length < 2) return null;
    const W = wide ? 780 : 350, H = wide ? 190 : 170, L = 8, lim = l.threshold, vs = ps.map((p) => p.v);
    const lo = Math.min(lim, ...vs), hi = Math.max(lim, ...vs), pad = (hi - lo) * 0.18 || Math.abs(lim) * 0.1 || 1;
    const y = (v: number) => 12 + (H - 40) * (1 - (v - (lo - pad)) / (hi - lo + 2 * pad));
    const x = (i: number) => L + (i * (W - 2 * L - 100)) / (ps.length - 1);
    return {
      W, H, L, ly: y(lim), limit: fmtv(l, lim, false, 'limit'),
      path: ps.map((p, i) => `${x(i)},${y(p.v)}`).join(' '),
      dots: ps.map((p, i) => ({ x: x(i), y: y(p.v), r: p.last ? 5 : 3.5, fill: bad(l, p.v) ? (l.state === 'breached' && p.last ? 'var(--red-solid)' : 'var(--amber)') : 'var(--ink)' })),
      from: dd(ps[0].at.toISOString()), to: ddt(ps[ps.length - 1].at.toISOString()).replace(/ UTC$/, ''), tx: x(ps.length - 1), n: ps.length
    };
  }
  const FROM: Record<string, string> = { authority_live: 'Solana', top10_holder_share: 'Solana' };
  const ifBreaks = (l: Line) => (l.severity === 'act' ? 'Mandate suggests a change: the smallest sale that brings it back within the limit, with the exact values to enter in Squads. A member proposes it there.' : 'Mandate says so here. It suggests nothing.');
  // a sentence after a colon starts low, but Mandate keeps its capital
  const lc = (x: string) => (/^Mandate\b/.test(x) ? x : x.replace(/^./, (c) => c.toLowerCase()));
  // why a rule has no suggestion: Mandate's closer look when it declined, else the core's reason
  const whyNone = (l: Line) => looked.find((x) => x.kind === 'sale' && x.rule_number === l.number && x.decision === 'decline')?.sentence ?? l.no_suggestion ?? null;
  const fixOf = (l: Line) => l.suggestion_id ?? l.open_breach?.suggestion_id ?? null;

  // ---- changing a limit ----
  let edit = $state<number | null>(null);
  let eVal = $state('');
  let ePrev = $state<{ display: string | null; would_breach: boolean } | null>(null);
  let busy = $state('');
  let said = $state('');
  let eErr = $state('');
  const editable = (l: Line) => l.unit !== 'count';
  const toInput = (l: Line, v: number) => (l.unit === 'share' ? Math.round(v * 1000) / 10 : v);
  const fromInput = (l: Line, v: number) => (l.unit === 'share' ? v / 100 : v);
  const unitWord = (l: Line) => (l.unit === 'share' ? '%' : l.unit);
  const limWord = (l: Line) => (l.op === 'eq' ? 'Exactly' : ceiling(l) ? 'At most' : 'At least');
  function startEdit(l: Line) {
    edit = l.id;
    eVal = String(toInput(l, l.threshold));
    ePrev = null;
    eErr = '';
  }
  const eNum = $derived(eVal.trim() === '' || !Number.isFinite(Number(eVal)) ? null : Number(eVal));
  $effect(() => {
    const l = lines.find((x) => x.id === edit), v = eNum, t = team;
    if (!l || v == null || !t || !member) return;
    const h = setTimeout(() => previewLine(t.id, lineBody(l, fromInput(l, v))).then((r) => (ePrev = r), () => (ePrev = null)), 250);
    return () => clearTimeout(h);
  });
  async function put(next: LineBody[], done: string, tag: string) {
    if (!team || !policy) return false;
    busy = tag;
    eErr = '';
    said = '';
    try {
      await savePolicy(team.id, policy, next);
      await reload(team.id);
      said = done;
      return true;
    } catch (e) {
      eErr = e instanceof ApiError ? plain(e.sentence, lines) : 'The change was not saved. Try again.';
      return false;
    } finally {
      busy = '';
    }
  }
  async function saveEdit(l: Line) {
    if (eNum == null) return;
    if (await put(lines.map((x) => (x.id === l.id ? lineBody(x, fromInput(x, eNum!)) : lineBody(x))), 'The limit is changed. It applies from the next check.', 'edit')) edit = null;
  }
  let removing = $state<Line | null>(null);
  async function remove() {
    const l = removing;
    if (!l) return;
    if (await put(lines.filter((x) => x.id !== l.id).map((x) => lineBody(x)), 'The rule is removed.', 'remove')) removing = null;
  }

  // ---- adding a rule Mandate can check ----
  const addable = $derived(metrics.filter((m) => !lines.some((l) => l.metric === m.metric)));
  const newBody = (m: Metric): LineBody => ({ line_id: m.metric, metric: m.metric, op: m.default_op, threshold: m.default_threshold, unit: m.unit, severity: 'warn', consecutive_checks: 3, min_hours: 0, params: {} });
  let nowOf = $state<Record<string, string>>({});
  $effect(() => {
    const t = team;
    if (!t || !member) return;
    for (const m of addable) if (!(m.metric in nowOf)) {
      nowOf[m.metric] = '';
      previewLine(t.id, newBody(m)).then((r) => r?.display && (nowOf[m.metric] = r.display), () => {});
    }
  });
  const add = (m: Metric) => put([...lines.map((x) => lineBody(x)), newBody(m)], 'The rule is added. It is checked from the next check.', 'add:' + m.metric);

  // ---- what Mandate may do for this team ----
  const PART: Record<string, [string, string]> = {
    watch: [`Check the rules ${every(60)}`, 'Reads the treasury from Solana and prices from CoinGecko'],
    investigate: ['Look into a broken rule', 'Mandate works out the smallest change before it suggests one'],
    propose: ['Suggest a change when a rule breaks', 'Shown here with the exact values; a member proposes it in Squads']
  };
  const partName = (p: Part) => (p.part === 'watch' ? [`Check the rules ${hourly}`, PART.watch[1]] : (PART[p.part] ?? [p.label, p.help]));
  let cErr = $state('');
  async function toggle(p: Part) {
    if (!team) return;
    busy = 'part:' + p.part;
    cErr = '';
    try {
      await api(teamPath(team.id, `controls/${p.part}`), send('PUT', { paused: !p.paused }));
      await reload(team.id);
    } catch (e) {
      cErr = e instanceof ApiError ? plain(e.sentence) : 'The switch did not change. Try again.';
    } finally {
      busy = '';
    }
  }
  let dlg = $state<'largest' | 'stop' | null>(null);
  let largest = $state('');
  async function saveLargest() {
    if (!team || !Number.isFinite(Number(largest)) || largest.trim() === '') return;
    busy = 'largest';
    cErr = '';
    try {
      await api(teamPath(team.id, 'controls/limits'), send('PUT', { max_proposal_usd: Number(largest) }));
      await reload(team.id);
      dlg = null;
    } catch (e) {
      cErr = e instanceof ApiError ? plain(e.sentence) : 'The limit was not saved. Try again.';
    } finally {
      busy = '';
    }
  }
  async function stopWatching() {
    if (!team) return;
    busy = 'stop';
    cErr = '';
    try {
      await api(teamPath(team.id, 'team'), send('DELETE'));
      forgetTeams();
      await app.refresh();
      goto('/check');
    } catch (e) {
      cErr = e instanceof ApiError ? plain(e.sentence) : 'Mandate could not stop just now. Try again.';
      busy = '';
    }
  }
</script>

<svelte:head><title>{team ? `Rules of ${teamTitle(team)}` : 'Rules'} · Mandate</title><meta name="robots" content="noindex, nofollow" /></svelte:head>

{#snippet crumb()}{#if team}{#if team.name}<a href={back}>{team.name}</a>{:else}<a href="/check?all=1">Squads</a>{' · '}<a class="mono" href={back}>{short(team.treasury.multisig)}</a>{/if}{/if}{/snippet}

{#if team === undefined}
  <p class="wait">Opening the rules…</p>
{:else if team === null}
  <MembersOnly {address} place="rules" />
{:else if !policy}
  <header class="ph"><p class="eyebrow">{@render crumb()} · Rules</p><h1 class="h1">Mandate could not open the rules just now.</h1><p class="lede">{err}</p></header>
  <Foot />
{:else}
  <header class="ph">
    <p class="eyebrow">{@render crumb()} · Rules{#if team.name}{' · '}<span class="mono">{short(team.treasury.multisig)}</span>{/if}</p>
    <h1 class="h1">{head}</h1>
    <p class="lede">{#if paused}{#if pausedBy?.by}Paused by {who(pausedBy.by)}{pausedBy.at ? ` on ${ddt(pausedBy.at)}` : ''}. {/if}The rules and their history stay as they are.{:else}Mandate checks each rule {hourly} against what Solana and CoinGecko say. A rule breaks only after several checks in a row outside its limit, and each rule says how many.{/if}</p>
    {#if suggLine}<p class="lede sg"><a href={`${back}/suggestions`}>{suggLine}</a></p>{/if}
    {#if !member}<p class="note vis">You are reading this as a visitor. A member of this Squads signs in to change a limit or pause Mandate.</p>{/if}
  </header>
  {#if said}<p class="saidline" role="status">{said}</p>{/if}

  <section class="sec">
    <header><h2 class="h2">The rules</h2><span class="by">{#if policy.last_check}{paused ? `Last checked ${ddt(policy.last_check.at)}` : `Checked ${hourly} · last at ${hhmm(policy.last_check.at)} UTC`}{:else}Not checked yet{/if}</span></header>
    {#if !lines.length}<p class="muted none">This team keeps no rules now.{member ? ' Add one below.' : ''}</p>{/if}
    <ul class="rows rl">
      {#each lines as l (l.id)}
        {@const s = lineSt(l)}
        {@const isOpen = openId === l.id}
        {@const sub = paused ? '' : lineSub(l)}
        <li class:brk={s === 'broken' && !paused} class:open={isOpen}>
          <button class="hd" aria-expanded={isOpen} onclick={() => (openId = isOpen ? null : l.id)}>
            <span class="r">{lineText(l, lines)}</span>
            <span><b>{lineNow(l)}</b></span>
            <span>{#if paused}<span class="mk unknown"><Icon name="dash" />Not checked</span>{:else}<Mark st={s} word={LINE_WORD[s]} />{/if}{#if sub}<small>{sub}</small>{/if}</span>
            <Icon name="down" cls="dn" />
          </button>
          {#if isOpen}
            {@const c = chart(l)}
            {@const hs = hours(l)}
            {@const fx = fixOf(l)}
            <div class="bd">
              <div>
                {#if c}
                  <svg viewBox="0 0 {c.W} {c.H}" role="img" aria-label="{lineText(l, lines)}: {c.n} checks against the limit of {c.limit}">
                    <line x1={c.L} x2={c.W - 100} y1={c.ly} y2={c.ly} stroke="var(--ink)" stroke-dasharray="4 4" />
                    <text x={c.W - 92} y={c.ly + 4} font-size="12" fill="var(--ink-2)">Limit {c.limit}</text>
                    <polyline fill="none" stroke="var(--ink-2)" stroke-width="1.5" points={c.path} />
                    {#each c.dots as d, i (i)}<circle cx={d.x} cy={d.y} r={d.r} fill={d.fill} />{/each}
                    <text x={c.L} y={c.H - 6} font-size="12" fill="var(--ink-3)">{c.from}</text>
                    <text x={c.tx} y={c.H - 6} font-size="12" fill="var(--ink-3)" text-anchor="end">{c.to}</text>
                  </svg>
                  <p class="cap">The line: one point a day for the last week, then the last three checks.</p>
                {:else}
                  <p class="muted">There are not enough checks to draw yet. The chart starts after the second check.</p>
                {/if}
                {#if hs.length}
                  <div class="day" role="img" aria-label="The last {hs.length} hourly checks">{#each hs as h, i (i)}<i class={h}></i>{/each}</div>
                  <p class="cap">The boxes: each of the last {hs.length} hourly checks, oldest first.</p>
                {/if}
              </div>
              <div>
                <dl class="kv">
                  <div><dt>Now</dt><dd>{lineNow(l) || 'Not known'}</dd></div>
                  <div><dt>Limit</dt><dd>{limitCell(l)}</dd></div>
                  <div><dt>Breaks after</dt><dd>{l.consecutive_checks} {l.consecutive_checks === 1 ? 'check' : 'checks in a row'}</dd></div>
                  <div><dt>Read from</dt><dd>{FROM[l.metric] ?? 'Solana and CoinGecko'}</dd></div>
                </dl>
                <p class="note"><b>If it breaks.</b> {ifBreaks(l)}</p>
                {#if fx == null && whyNone(l)}<p class="note">{whyNone(l)}</p>{/if}
                {#if fx != null}<p class="act"><a class="btn go" href={`${back}/suggestions/${fx}`}>See the suggestion<Icon name="right" /></a></p>{/if}
                {#if member}
                  {#if edit === l.id}
                    <form class="edit" onsubmit={(e) => (e.preventDefault(), saveEdit(l))}>
                      <label for="lim">{limWord(l)}</label>
                      <div class="in"><input id="lim" inputmode="decimal" bind:value={eVal} /><span>{unitWord(l)}</span></div>
                      <p>{#if ePrev?.display}At this limit, {ePrev.display} would be {ePrev.would_breach ? 'outside' : 'within'} it. {/if}The new limit applies from the next check. Earlier checks keep the limit they were made against.</p>
                      {#if eErr}<p class="err" role="alert">{eErr}</p>{/if}
                      <div class="acts"><button class="btn go" type="submit" disabled={busy === 'edit' || eNum == null}>Save the limit</button><button class="btn" type="button" onclick={() => (edit = null)}>Cancel</button></div>
                      <p class="small">Saved with the wallet you signed in with. It is not a transaction and moves nothing.</p>
                    </form>
                  {:else}
                    <p class="act">{#if editable(l)}<button class="btn sm" onclick={() => startEdit(l)}>Change the limit</button>{' '}{/if}<button class="btn sm" onclick={() => (removing = l)}>Remove the rule</button></p>
                    {#if !editable(l)}<p class="note">This rule has no limit to change.</p>{/if}
                  {/if}
                {/if}
              </div>
            </div>
          {/if}
        </li>
      {/each}
    </ul>
    <Credit kind="price" />
  </section>

  {#if member}
    {#if addable.length}
      <section class="sec">
        <header><h2 class="h2">Add a rule</h2><span class="by">From what Mandate can check</span></header>
        <ul class="rows addr">
          {#each addable as m (m.metric)}
            <li><span class="r">{metricSentence(m)}<small>{nowOf[m.metric] ? `Now: ${nowOf[m.metric]}. ` : ''}{m.help}</small></span><button class="btn sm" disabled={!!busy} onclick={() => add(m)}>Add</button></li>
          {/each}
        </ul>
        {#if eErr && edit == null && !removing}<p class="err" role="alert">{eErr}</p>{/if}
        <p class="note">Mandate keeps only rules it can check from Solana and CoinGecko. It never adds a rule itself.</p>
      </section>
    {/if}
    {#if ctl}
      <section class="sec">
        <header><h2 class="h2">What Mandate may do for this team</h2><span class="by">Any member can change these</span></header>
        <ul class="rows sw">
          {#each ctl.parts as p (p.part)}
            {@const [name, does] = partName(p)}
            {@const off = p.paused || ctl.killed}
            <li>
              <span><b>{name}</b><small>{does}{#if p.paused && p.by_service}. Paused by Mandate for every team{:else if p.paused && p.by}. Paused by {who(p.by)}{p.at ? ` on ${ddt(p.at)}` : ''}{/if}</small></span>
              {#if off}<Mark st="out" word="Paused" />{:else}<Mark st="holds" word="On" />{/if}
              <button class="btn sm" disabled={!!busy || ctl.killed || p.by_service} onclick={() => toggle(p)}>{p.paused ? 'Switch on' : 'Pause'}</button>
            </li>
          {/each}
          <li>
            <span><b>Largest sale Mandate suggests</b><small>Mandate suggests no sale above this, and at most {ctl.limits.max_proposals_per_day} {ctl.limits.max_proposals_per_day === 1 ? 'suggestion' : 'suggestions'} a day</small></span>
            <b>{usd(ctl.limits.max_proposal_usd)}</b>
            <button class="btn sm" onclick={() => ((largest = String(ctl!.limits.max_proposal_usd)), (cErr = ''), (dlg = 'largest'))}>Change</button>
          </li>
          <li>
            <span><b>Stop watching this Squads</b><small>The team, its rules and their history are removed from Mandate</small></span>
            <span></span>
            <button class="btn sm" onclick={() => ((cErr = ''), (dlg = 'stop'))}>Stop</button>
          </li>
        </ul>
        {#if ctl.killed}<p class="note">{ctl.killed_by_service ? 'Mandate is paused for every team.' : `Everything is stopped for this team${ctl.killed_by ? ` by ${who(ctl.killed_by)}` : ''}.`}</p>{/if}
        {#if cErr && !dlg}<p class="err" role="alert">{cErr}</p>{/if}
        <p class="fixed-line fl">{FIXED}</p>
      </section>
    {/if}
  {/if}
  <Foot />
{/if}

{#if removing}
  <Dialog title="Remove this rule?" onclose={() => (removing = null)}>
    <p>{lineText(removing, lines)}. Mandate stops checking it from the next check. Its earlier checks stay as they were.</p>
    {#if eErr}<p class="err" role="alert">{eErr}</p>{/if}
    <div class="acts"><button class="btn" onclick={() => (removing = null)}>Keep the rule</button><button class="btn go" disabled={busy === 'remove'} onclick={remove}>Remove the rule</button></div>
  </Dialog>
{/if}
{#if dlg === 'largest'}
  <Dialog title="Largest sale Mandate suggests" onclose={() => (dlg = null)}>
    <p>Mandate suggests no sale worth more than this, in US dollars.</p>
    <p class="dlgin"><span>$</span><input inputmode="decimal" aria-label="Largest sale in US dollars" bind:value={largest} /></p>
    {#if cErr}<p class="err" role="alert">{cErr}</p>{/if}
    <div class="acts"><button class="btn" onclick={() => (dlg = null)}>Cancel</button><button class="btn go" disabled={busy === 'largest'} onclick={saveLargest}>Save</button></div>
  </Dialog>
{/if}
{#if dlg === 'stop' && team}
  <Dialog title="Stop watching this Squads?" onclose={() => (dlg = null)}>
    <p>Its rules and history are removed from Mandate now. Nothing changes in Squads.</p>
    {#if cErr}<p class="err" role="alert">{cErr}</p>{/if}
    <div class="acts"><button class="btn go" onclick={() => (dlg = null)}>Keep watching</button><button class="btn" disabled={busy === 'stop'} onclick={stopWatching}>Stop watching</button></div>
  </Dialog>
{/if}

<style>
  .acts { margin-top: 22px; display: flex; gap: 8px; flex-wrap: wrap; }
  .vis { margin-top: 14px; }
  .sg { margin-top: 10px; }
  .fl { margin-top: 16px; }
  .none { padding: 16px 0; }
  .saidline { margin-top: 18px; padding: 10px 14px; border-left: 3px solid var(--ink); background: var(--sunk); font-size: 14px; }
  .rl > li { display: block; padding: 0; }
  .rl .hd { display: grid; grid-template-columns: minmax(0, 1fr) 130px 190px 24px; gap: 16px; align-items: center; padding: 16px 0; width: 100%; background: none; border: 0; text-align: left; color: var(--ink); font: inherit; cursor: pointer; }
  .rl .hd:hover { background: var(--sunk); }
  .rl .r { font: 400 18px/1.35 var(--serif); }
  .rl .hd small { display: block; font-size: 13px; color: var(--ink-3); margin-top: 2px; }
  .rl li.brk > .hd { background: var(--red-wash); box-shadow: -12px 0 0 var(--red-wash), 12px 0 0 var(--red-wash); }
  .rl .hd :global(.ic.dn) { color: var(--ink-3); transition: transform 0.15s; }
  .rl li.open .hd :global(.ic.dn) { transform: rotate(180deg); }
  .rl .bd { display: grid; grid-template-columns: minmax(0, 1fr) 340px; gap: 48px; padding: 4px 0 26px; }
  .rl .bd > div { min-width: 0; }
  .rl .bd svg { width: 100%; height: auto; display: block; }
  .rl .cap { font-size: 13px; color: var(--ink-3); margin-top: 6px; }
  .rl .act { margin-top: 14px; }
  .rl .bd .note { margin-top: 12px; }
  .day { display: flex; gap: 2px; margin-top: 16px; }
  .day i { flex: 1; height: 16px; border-radius: 2px; box-shadow: inset 0 0 0 1px var(--rule); }
  .day i.o { background: var(--amber-wash); box-shadow: inset 0 0 0 1px var(--amber-line); }
  .day i.b { background: var(--red-solid); box-shadow: none; }
  .day i.u { box-shadow: none; border: 1px dashed var(--rule-2); }
  .kv { margin: 0; }
  .kv div { display: grid; grid-template-columns: 1fr auto; gap: 12px; padding: 9px 0; border-bottom: 1px solid var(--rule); font-size: 14.5px; }
  .kv dt { color: var(--ink-2); }
  .kv dd { margin: 0; font-weight: 600; text-align: right; }
  .edit { margin-top: 16px; padding: 16px; border: 1.5px solid var(--ink); border-radius: var(--r-lg); background: var(--sheet); }
  .edit label { font-size: 13px; color: var(--ink-3); display: block; }
  .edit .in { display: flex; align-items: center; gap: 8px; margin: 6px 0 10px; }
  .edit input, .dlgin input { width: 110px; height: 44px; border: 1.5px solid var(--ink); border-radius: 8px; background: var(--paper); color: var(--ink); font: 600 18px var(--sans); padding: 0 12px; }
  .edit p { font-size: 13.5px; color: var(--ink-2); }
  .edit .acts { display: flex; gap: 8px; margin-top: 12px; }
  .edit .small { margin-top: 10px; }
  .dlgin { display: flex; align-items: center; gap: 8px; margin-top: 12px; font-weight: 600; }
  .sw > li { grid-template-columns: minmax(0, 1fr) 130px auto; align-items: center; }
  .sw b { font-weight: 600; display: block; }
  .sw small { display: block; font-size: 13.5px; color: var(--ink-2); }
  .addr > li { grid-template-columns: minmax(0, 1fr) auto; align-items: center; }
  .addr .r { font: 400 17px var(--serif); }
  .addr small { display: block; font: 400 13px var(--sans); color: var(--ink-3); }
  @media (max-width: 860px) {
    .rl .hd { grid-template-columns: minmax(0, 1fr) 16px; gap: 4px 12px; }
    .rl .hd > span:nth-child(2), .rl .hd > span:nth-child(3) { grid-column: 1; }
    .rl .hd :global(.ic.dn) { grid-row: 1; grid-column: 2; }
    .rl li.brk > .hd { box-shadow: -20px 0 0 var(--red-wash), 20px 0 0 var(--red-wash); }
    .rl .bd { grid-template-columns: minmax(0, 1fr); gap: 20px; }
    .edit .acts { flex-wrap: wrap; }
    .sw > li { grid-template-columns: 1fr auto; }
    .sw > li > :global(:nth-child(2)) { grid-column: 1; grid-row: 2; }
  }
</style>
