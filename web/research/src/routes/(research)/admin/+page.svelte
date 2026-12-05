<script lang="ts">
  /*
    Home (next-level Home, operator decisions 11 Oct 2026). The front page (HomeHero) across the width; then the
    stage across the width (the queue as vertical tabs beside the case for the selected find, with its 3D medallion);
    then the desk, a bento of pop-out cards: your portfolio, mandate now, spending, the last 14 days, since you looked
    and how the mandate decides. Each card carries one figure and one live illustration and opens into a panel with
    the full detail (PopCard), so the page reads in one pass and nothing is lost.
  */
  import { afterNavigate } from '$app/navigation';
  import { MediaQuery } from 'svelte/reactivity';
  import { toast } from 'svelte-sonner';
  import { Screen, DecisionQueue, TileStrip, DeskNote, SpendBlock, Skeleton, Inspector, ConfirmDialog, Empty, BlockHead, PositionList, PopCard, InkSection, CasePanel, MandateNow, BookBar, HomeHero, CaseChips } from '#lib/components';
  import Banner from '#lib/shell/Banner.svelte';
  import { mandate } from '#lib/shell/mandate.svelte';
  import { freshness, ageText } from '#lib/shell/freshness.svelte';
  import { formatUsd } from '#lib/money';
  import { confirmCopy } from '#lib/copy/confirm';
  import { intentOf } from '#lib/copy/verbs';
  import { serviceName } from '#lib/copy/providers';
  import { postUndo, ApiError, watchedWords, type Decision } from '#lib/api';
  import { useNeedsYou, useDigest, useMoneyHome, useSubjectVerb, useLater, useRelease, useRaiseBudget, usePositions, useBookHistory, usePulse, useCase, useProviders, useBackup, forgetDecision } from '#lib/screens/home/query';
  import { queueEmpty, withFooter, spentSub } from '#lib/screens/home/copy';
  import { cleared } from '#lib/screens/home/cleared.svelte';
  import { readMarks } from '#lib/screens/home/read.svelte';
  import { runEntrance } from '#lib/motion/entrance';
  import { shortcuts } from '#lib/nav/shortcuts.svelte';
  import { tick, onMount } from 'svelte';
  import BookCurve from '#lib/components/desk/BookCurve.svelte';
  import Orbit from '#lib/components/desk/Orbit.svelte';
  import SpendGauge from '#lib/components/desk/SpendGauge.svelte';
  import Days14 from '#lib/components/desk/Days14.svelte';
  import Clippings from '#lib/components/desk/Clippings.svelte';
  import Funnel from '#lib/components/desk/Funnel.svelte';
  import SignoffStrip from '#lib/screens/home/SignoffStrip.svelte';

  const desk = new MediaQuery('(width >= 1024px)', true);
  const needs = useNeedsYou();
  const digest = useDigest();
  const money = useMoneyHome();
  const positions = usePositions();
  const history = useBookHistory();
  const pulse = usePulse();
  const backup = useBackup();
  const providers = useProviders();
  const subjectVerb = useSubjectVerb();
  const later = useLater();
  const release = useRelease();
  const raise = useRaiseBudget();

  afterNavigate(() => { cleared.at = null; });
  // The press entrance starts once the queue has answered (or failed), so the type is set on real content.
  let entered = false;
  $effect(() => { if (!entered && needs.status !== 'pending') { entered = true; runEntrance(); } }); // effects run after the DOM update
  $effect(() => { if ((needs.data?.rows.length ?? 0) > 0) cleared.at = null; });

  const rows = $derived(needs.data?.rows ?? []);
  /** The stage holds the coins (and a spent budget); paused AI services live in Mandate now. */
  const queueRows = $derived(rows.filter((r) => r.kind !== 'release' && r.kind !== 'signoff'));
  /** Finds waiting for sign-off before their deep dive (0032): one strip above the stage, not a card in it. */
  const signoffRow = $derived(rows.find((r) => r.kind === 'signoff') ?? null);
  const releases = $derived(rows.filter((r) => r.kind === 'release'));
  let sel = $state<Decision | null>(null);
  let queue = $state<{ step: (d: number) => void }>();
  let dir = $state(1);
  const selected = $derived(queueRows.find((r) => sel && r.kind === sel.kind && r.entity_id === sel.entity_id) ?? queueRows[0] ?? null);
  const kase = useCase(() => (selected?.kind === 'promote' ? selected.entity_id : null));
  /** Focus mode (F, Escape): everything but the case steps aside (docs/design/interaction-feel.md). */
  let focused = $state(false);
  const toggleFocus = () => { focused = !focused; };
  $effect(() => { const r = document.documentElement; if (focused) r.dataset.focus = 'case'; else delete r.dataset.focus; return () => { delete r.dataset.focus; }; });
  const typing = (e: KeyboardEvent) => { const t = e.target as HTMLElement | null; return !!t && (t.isContentEditable || /^(input|textarea|select)$/i.test(t.tagName)); };
  /** Phone: step the case to the next or previous coin (the case's own arrows and a swipe). */
  function stepCase(d: number) {
    const i = queueRows.findIndex((r) => selected && r.kind === selected.kind && r.entity_id === selected.entity_id);
    const n = queueRows[Math.max(0, Math.min(queueRows.length - 1, i + d))];
    if (n && n !== selected) { sel = n; dir = d; }
  }
  /** A horizontal swipe of 56 px or more across the case turns it; a mostly vertical drag stays a scroll. */
  const swipe = (node: HTMLElement) => {
    let x0 = 0, y0 = 0, on = false;
    const down = (e: PointerEvent) => { if (e.pointerType === 'mouse') return; on = true; x0 = e.clientX; y0 = e.clientY; };
    const up = (e: PointerEvent) => { if (!on) return; on = false; const dx = e.clientX - x0, dy = e.clientY - y0; if (Math.abs(dx) > 56 && Math.abs(dx) > Math.abs(dy) * 1.5) stepCase(dx < 0 ? 1 : -1); };
    node.addEventListener('pointerdown', down); node.addEventListener('pointerup', up); node.addEventListener('pointercancel', () => (on = false));
    return () => { node.removeEventListener('pointerdown', down); node.removeEventListener('pointerup', up); };
  };
  // Opening a case marks it read once it has been on screen for a moment (U toggles it back).
  $effect(() => { const s = selected; if (!s) return; const t = setTimeout(() => readMarks.mark(s), 1500); return () => clearTimeout(t); });
  // F (focus the case) goes through the one keyboard registry; Escape leaves focus here, after the queue's own Escape.
  onMount(() => shortcuts.register({ key: 'f', scope: 'global', run: () => { if (selected && desk.current) toggleFocus(); } }));
  const onKey = (e: KeyboardEvent) => {
    if (typing(e) || e.metaKey || e.ctrlKey || e.altKey || shortcuts.blocking > 0) return;
    if (e.key === 'Escape' && focused) { focused = false; }
  };
  const series = $derived(pulse.data?.days ?? []);
  /** The hero's pill actions, from live state: read the strongest case, top up when an AI is out of credit, open Activity. */
  const heroActions = $derived.by(() => {
    const out: { label: string; href?: string; onclick?: () => void; kind?: 'primary' | 'paper' }[] = [];
    const lead = queueRows.find((r) => r.kind === 'promote');
    if (lead) out.push({ label: `Read the case for ${lead.label ?? lead.title}`, kind: 'primary', onclick: () => { sel = lead; document.querySelector('[data-component="CasePanel"]')?.scrollIntoView({ behavior: 'smooth', block: 'start' }); } });
    if (outOfCredit) out.push({ label: 'Top up AI credit', href: '/research/admin/money' });
    out.push({ label: 'Open Activity', href: '/research/admin/live' });
    return out;
  });
  const summaryText = $derived.by(() => {
    const parts = [lede ? `${lede.count} ${lede.head} ${lede.detail}`.trim() : ''];
    if (money.data) parts.push(`Spent today ${formatUsd(money.data.spent_today)} of ${formatUsd(money.data.budget_today)}.`);
    if (book) parts.push(`Portfolio ${book.pct >= 0 ? 'up' : 'down'} ${Math.abs(book.pct).toFixed(1)}% across ${book.n} positions.`);
    return `Mandate, ${new Date(freshness.now).toUTCString().slice(0, 16)}: ${parts.filter(Boolean).join(' ')}`;
  });
  /** The blurred lead-in (the Mainframe prompt): a greeting by the operator's local time and what happened since the
   * read marker; it sharpens under the pointer. */
  const greeting = $derived.by(() => {
    const h = new Date(freshness.now).getHours();
    const part = h < 5 ? 'Still up' : h < 12 ? 'Good morning' : h < 18 ? 'Good afternoon' : 'Good evening';
    const c = digest.data?.counts;
    if (!c) return `${part}.`;
    return `${part}. Since you looked, we checked ${c.candidates} ${c.candidates === 1 ? 'idea' : 'ideas'} and screened ${c.scouted}.`;
  });
  const lede = $derived(needs.data?.lede);
  const empty = $derived(signoffRow && !queueRows.length
    ? { type: 'cleared' as const, heading: 'No other action items.', line: 'The ideas waiting for research approval are above.' }
    : needs.data ? queueEmpty(needs.data, !!cleared.at, freshness.now, mandate.paused ? mandate.pausedAt : null) : { type: 'first-use' as const, heading: '', line: '' });
  const keyOf = (r: Decision) => `${r.kind}:${r.entity_id}`;
  const name = (r: Decision) => r.label ?? r.entity_id;
  let pending = $state<{ key: string; verb: string } | null>(null);
  let errors = $state<Record<string, string>>({});
  let dialog = $state<{ key: 'release' | 'budget-raise'; row: Decision; to?: string } | null>(null);
  let dialogOpen = $state(false);

  /** The book's change since bought, weighted by what was put in: the one figure that says how the trading is going. */
  const book = $derived.by(() => {
    const ps = positions.data ?? [];
    const invested = ps.reduce((s, p) => s + (p.invested ?? 0), 0);
    const value = ps.reduce((s, p) => s + (p.value ?? 0), 0);
    if (!ps.length || !invested) return null;
    return { pct: ((value - invested) / invested) * 100, n: ps.length };
  });
  const tiles = $derived([
    { label: 'Spent today', cost: money.data?.spent_today ?? null, sub: spentSub(money.data), estimated: money.data?.estimated, series: series.map((d) => Number(d.spent_usd)) },
    { label: 'AI sessions', value: digest.data?.tiles?.runs ?? null, sub: '14 days', series: series.map((d) => d.sessions) },
    { label: 'Ratings', value: digest.data?.tiles?.verdicts ?? null, sub: '14 days', series: series.map((d) => d.ratings) },
    { label: 'Portfolio', value: book ? `${book.pct >= 0 ? '+' : '-'}${Math.abs(book.pct).toFixed(1)}%` : null, sub: book ? `${book.n} open positions` : 'no open positions' },
  ]);
  /** The pipeline in three steps with today's counts; the one call to action appears only when an AI is out of credit. */
  const steps = $derived.by(() => {
    const c = digest.data?.counts;
    const n = (v: number | undefined, one: string, many: string) => (v === undefined ? 'n/a' : `${v} ${v === 1 ? one : many}`);
    return [
      { n: '01', head: 'Look for new coins', line: `Listings and feeds checked through the day; ${n(c?.candidates, 'idea', 'ideas')} since you looked.` },
      { n: '02', head: 'Safety checks and initial screen', line: `Liquidity, contract and holder checks first; ${n(c?.scouted, 'screened', 'screened')}.` },
      { n: '03', head: 'Deep dive and rating', line: `Several AI analysts argue the case and a final review rates it; ${n(c?.researched, 'researched', 'researched')}. You decide what goes on the watchlist.` },
    ];
  });
  const outOfCredit = $derived(rows.some((r) => r.kind === 'release' && /out of credit/i.test(r.why ?? '')));
  const pricesChecked = $derived.by(() => {
    const t = (positions.data ?? []).map((p) => (p.price_as_of ? Date.parse(p.price_as_of) : 0)).reduce((a, b) => Math.max(a, b), 0);
    return t ? `prices checked ${ageText(Math.max(0, freshness.now - t))}` : '';
  });

  /** The desk cards' plain lines and figures (each card says one thing; the panel has the rest). */
  const services = $derived((providers.data ?? []).map((p) => ({ name: serviceName(p.provider), ok: p.enabled !== false && !!(p.available || p.usable) })));
  /** Every AI service turned off in Settings: nothing is paused, the operator chose it (the card says so). */
  const aiOff = $derived((providers.data ?? []).length > 0 && (providers.data ?? []).every((p) => p.enabled === false));
  const pausedCount = $derived((providers.data ?? []).filter((p) => p.enabled !== false && !(p.available || p.usable)).length);
  let nowOpen = $state(false);
  const wholeUsd = (n: number) => `$${Math.round(n).toLocaleString('en-US')}`;
  const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;
  const listing = (xs: string[]) => (xs.length < 2 ? xs.join('') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`);
  const nowLine = $derived.by(() => {
    if (aiOff) return 'No AI service is on: AI jobs wait in the queue and nothing is spent until you turn one back on.';
    const ps = providers.data ?? [];
    const off = ps.filter((p) => p.enabled !== false && !(p.available || p.usable)).map((p) => serviceName(p.provider));
    const turned = ps.filter((p) => p.enabled === false).map((p) => serviceName(p.provider));
    const work = `${plural(mandate.running, 'AI session')} running, ${plural(mandate.queued, 'job')} waiting.`;
    const offNote = turned.length ? ` ${listing(turned)} ${turned.length === 1 ? 'is' : 'are'} turned off by you.` : '';
    const missed = backup.data?.present && backup.data.stale ? 'Last night\'s backup was missed. ' : '';
    return missed + (off.length ? `${listing(off)} ${off.length === 1 ? 'is' : 'are'} paused.${offNote} ${work}` : turned.length ? `${offNote.trim()} ${work}` : `Every AI service is usable. ${work}`);
  });
  const bookLine = $derived.by(() => {
    const ps = positions.data ?? [];
    if (!ps.length) return positions.status === 'pending' ? 'Reading your positions.' : 'No open positions.';
    const value = ps.reduce((s, p) => s + (p.value ?? 0), 0);
    return `Worth ${wholeUsd(value)} across ${plural(ps.length, 'position')}, against what you put in.`;
  });
  const spendLine = $derived.by(() => {
    const m = money.data;
    if (!m) return '';
    return `of ${formatUsd(m.budget_today)} budget today${m.estimated ? ', estimated' : ''}. The columns are the last 14 days.`;
  });
  const daysLine = $derived(`${plural(digest.data?.tiles?.verdicts ?? 0, 'rating')} in 14 days. A ring marks a day with a rating.`);
  const clips = $derived((digest.data?.sentences ?? []).map((x) => (typeof x === 'string' ? { text: x } : { text: x.sentence, unread: x.unread })));
  const funnelStages = $derived.by(() => {
    const c = digest.data?.counts;
    return [{ label: 'Found', n: c?.candidates ?? null }, { label: 'Screened', n: c?.scouted ?? null }, { label: 'Researched', n: c?.researched ?? null }];
  });

  const dialogCopy = $derived.by(() => {
    if (!dialog) return null;
    const spent = money.data ? formatUsd(money.data.spent_today) : null;
    if (dialog.key === 'release') return confirmCopy('release', { provider: name(dialog.row), reason: dialog.row.reason, cost: dialog.row.cost ? formatUsd(typeof dialog.row.cost === 'object' ? dialog.row.cost.cost_usd : dialog.row.cost) : null });
    return confirmCopy('budget-raise', { from: money.data?.budget_today ? formatUsd(money.data.budget_today) : null, to: dialog.to ? formatUsd(dialog.to) : null, spent });
  });

  function undoToast(row: Decision, done: string, undone: string, verb: string, ticket: { undo_token?: string; undo_ms?: number; undo_until?: string }, rtt: number) {
    if (!ticket.undo_token) { toast(done); return; }
    const token = ticket.undo_token;
    toast(done, {
      duration: Math.max(4000, (ticket.undo_ms ?? 7000) - rtt - 250),
      action: { label: 'Undo', onClick: async () => {
        try { await postUndo(token); forgetDecision(row); toast(undone); needs.refetch(); }
        catch (e) {
          const at = ticket.undo_until ? new Date(ticket.undo_until).toISOString().slice(11, 19) : 'n/a';
          toast(e instanceof ApiError && e.status === 409 ? `Too late to undo. ${name(row)} was ${verb} at ${at} UTC.` : `Undo failed: ${(e as Error).message}.`);
        }
      } },
    });
  }

  async function onverb(row: Decision, verb: string) {
    const key = keyOf(row);
    if (pending?.key === key) return; // keys 1 and 2 reach here without the button's in-flight guard
    errors = { ...errors, [key]: '' };
    const intent = intentOf(verb);
    if (intent === 'later') { later.mutate(row, { onError: () => { errors = { ...errors, [key]: 'Could not save. Retry' }; } }); return; }
    if (intent === 'release') { if (nowOpen) { nowOpen = false; await tick(); } dialog = { key: 'release', row }; dialogOpen = true; return; }
    if (intent === 'raise') { dialog = { key: 'budget-raise', row, to: verb.replace(/^Raise to \$/, '') }; dialogOpen = true; return; }
    if (intent !== 'accept' && intent !== 'reject') return;
    pending = { key, verb };
    try {
      const { ticket, rtt } = await subjectVerb.mutateAsync({ row, status: intent === 'accept' ? 'watchlist' : 'vetoed' });
      if (intent === 'accept') undoToast(row, watchedWords(name(row), ticket), `Undone. ${name(row)} is back in the queue.`, 'watched', ticket, rtt);
      else undoToast(row, `Rejected ${name(row)}.`, `Undone. ${name(row)} is back in the queue.`, 'rejected', ticket, rtt);
    } catch (e) { errors = { ...errors, [key]: `Mandate: ${(e as Error).message}. Not retried.` }; }
    finally { pending = null; }
  }

  async function confirmDialog() {
    if (!dialog) return;
    if (dialog.key === 'release') { await release.mutateAsync(dialog.row); toast(`${name(dialog.row)} is back on.`); }
    else { await raise.mutateAsync(dialog.to ?? ''); toast(`Daily budget raised to ${formatUsd(dialog.to ?? '')}.`); }
  }
  const apiLine = (method: string, path: string, e: unknown) => `${method} ${path} returned ${e instanceof ApiError ? e.status : 'an error'}: ${(e as Error)?.message ?? 'no response'}.`;
</script>

<svelte:window onkeydown={onKey} />

<Screen id="home" title="Home">
  {#snippet decision()}
    {#if needs.data?.first_run}
      <Empty status={needs.status} count={0} type="first-use" screen="home.needs-you" firstRun heading="Nothing has run yet." line="Set which AI does each job and a daily budget in Settings; we start looking for new coins after that." link={{ label: 'Open Settings', href: '/research/platform/settings#policy' }} />
    {:else if needs.isError}
      <Banner kind="unavailable" heading="Mandate is not answering." text={apiLine('GET', '/api/needs_you', needs.error)} action={{ label: 'Retry', onclick: () => needs.refetch() }} />
    {:else}
      <div data-hide-in-focus>
        {#if lede}
          <HomeHero {greeting} count={lede.count} head={lede.head} detail={lede.detail} hours={pulse.data?.hours ?? []} actions={heroActions} summary={summaryText} />
        {:else if needs.status === 'pending'}
          <Skeleton lines={3} />
        {/if}
      </div>
      {#if signoffRow}<div data-hide-in-focus><SignoffStrip row={signoffRow} /></div>{/if}
      <div class="stage" class:solo={!selected || !desk.current} class:focused>
        {#if !desk.current && queueRows.length}
          <!-- Phone (TODO item 9): the coin chips above the case; a sideways swipe across the case turns it. -->
          <section class="phone-stage" data-block="queue" aria-label="Waiting on you">
          <CaseChips rows={queueRows} selected={selected ? `${selected.kind}:${selected.entity_id}` : null} unread={readMarks.isUnread} deciding={pending && intentOf(pending.verb) !== 'later' ? pending.key : null} {errors} onpick={(r, d) => { sel = r; dir = d; }} />
          {#if selected}
            <div class="swipe" {@attach swipe}>
              <CasePanel row={selected} {dir} data={kase.data} status={selected.kind === 'promote' ? kase.status : 'success'}
                pending={pending?.key === `${selected.kind}:${selected.entity_id}` ? pending.verb : null}
                onverb={(v) => onverb(selected, v)} focused={false} onfocus={() => {}}
                index={Math.max(0, queueRows.indexOf(selected))} total={queueRows.length} onstep={stepCase} />
            </div>
          {/if}
          </section>
        {:else}
        <div class="list" data-hide-in-focus>
          <DecisionQueue bind:this={queue} rows={queueRows} status={needs.status} {empty} {pending} {errors} {onverb} hand={!desk.current} compact={desk.current}
            unread={readMarks.isUnread} ontoggleread={(r) => readMarks.toggle(r)} onselect={(r, d) => { sel = r; dir = d; }} />
          {#if desk.current && queueRows.length > 1}
            <p class="hint t-secondary" data-hint><span><kbd>J</kbd><kbd>K</kbd> turn the page</span><span><kbd>1</kbd> Add to watchlist <kbd>2</kbd> Reject <kbd>3</kbd> Not now</span><span><kbd>A</kbd> the bear case</span><span><kbd>U</kbd> read</span><span><kbd>F</kbd> focus</span></p>
          {/if}
        </div>
        {/if}
        {#if desk.current && selected}
          <CasePanel row={selected} {dir} data={kase.data} status={selected.kind === 'promote' ? kase.status : 'success'}
            pending={pending?.key === `${selected.kind}:${selected.entity_id}` ? pending.verb : null}
            onverb={(v) => onverb(selected, v)} {focused} onfocus={toggleFocus}
            index={Math.max(0, queueRows.indexOf(selected))} total={queueRows.length} onstep={(d) => queue?.step(d)} />
        {/if}
      </div>

      <section class="desk-wrap" aria-labelledby="desk-h" data-hide-in-focus>
        <BlockHead id="desk-h" label="The desk" meta="Open any card for the full picture" />
        <div class="desk">
          <PopCard id="book" i={0} span={2} kicker="Your portfolio" title="Your portfolio" line={bookLine}>
            {#snippet figure()}{#if book}<span class:up={book.pct >= 0} class:down={book.pct < 0}>{book.pct >= 0 ? '+' : '-'}{Math.abs(book.pct).toFixed(1)}%</span>{:else}None open{/if}{/snippet}
            {#snippet viz()}<BookCurve points={history.data ?? []} />{/snippet}
            {#snippet detail()}
              <BookCurve points={history.data ?? []} height={160} axis />
              <div class="gap"><BookBar positions={positions.data ?? []} /></div>
              <PositionList positions={positions.data ?? []} status={positions.status} limit={20} />
              {#if positions.isError}<p class="t-secondary note">Positions are not answering: {(positions.error as Error)?.message}.</p>{/if}
              <p class="t-secondary note">{pricesChecked ? `Prices ${pricesChecked.replace(/^prices /, '')}.` : ''} Paper trading; no real money moves. <a class="u" href="/research/admin/portfolio">Open the Portfolio</a> for every book and position.</p>
            {/snippet}
          </PopCard>
          <PopCard id="now" i={1} kicker="Mandate now" title="Is anything wrong?" line={nowLine} bind:open={nowOpen}>
            {#snippet figure()}{#if aiOff}AI off{:else if pausedCount}<span class="down">{pausedCount} paused</span>{:else}All clear{/if}{/snippet}
            {#snippet viz()}<Orbit services={services} running={mandate.running} />{/snippet}
            {#snippet detail()}
              <MandateNow running={mandate.running} queued={mandate.queued} nextAt={needs.data?.next_expected?.at ?? null}
                providers={providers.data ?? []} {releases} {pending} {onverb} backup={backup.data ?? null} />
            {/snippet}
          </PopCard>
          <PopCard id="spend" i={2} kicker="Spending" title="AI spending today" line={spendLine}>
            {#snippet figure()}{money.data ? formatUsd(money.data.spent_today) : 'n/a'}{/snippet}
            {#snippet viz()}<SpendGauge spent={Number(money.data?.spent_today ?? 0)} budget={Number(money.data?.budget_today ?? 0)} days={series.map((d) => Number(d.spent_usd))} />{/snippet}
            {#snippet detail()}
              {#if money.isError}
                <Banner kind="unavailable" heading="Mandate is not answering." text={apiLine('GET', '/api/money/home', money.error)} action={{ label: 'Retry', onclick: () => money.refetch() }} />
              {:else if money.data}
                <SpendBlock money={money.data} meter />
              {:else}<Skeleton lines={2} />{/if}
              <p class="t-secondary note"><a class="u" href="/research/admin/money">Open Money</a> for every session, AI service and day.</p>
            {/snippet}
          </PopCard>
          <PopCard id="days" i={3} kicker="Last 14 days" title="Work over the last 14 days" line={daysLine}>
            {#snippet figure()}{digest.data?.tiles?.runs ?? 'n/a'}<small class="unit"> sessions</small>{/snippet}
            {#snippet viz()}<Days14 sessions={series.map((d) => d.sessions)} ratings={series.map((d) => d.ratings)} />{/snippet}
            {#snippet detail()}<TileStrip {tiles} ruled />{/snippet}
          </PopCard>
          <PopCard id="since" i={4} kicker="Since you looked" title={digest.data?.headline ?? 'Since you looked'} line={digest.data?.headline ?? ''}>
            {#snippet figure()}{digest.data?.counts?.candidates ?? 'n/a'}<small class="unit"> ideas</small>{/snippet}
            {#snippet viz()}<Clippings items={clips} />{/snippet}
            {#snippet detail()}
              {#if digest.isError}
                <Banner kind="unavailable" heading="Mandate is not answering." text={apiLine('GET', '/api/digest', digest.error)} action={{ label: 'Retry', onclick: () => digest.refetch() }} />
              {:else if digest.data}<DeskNote note={withFooter(digest.data)} />{:else}<Skeleton lines={3} />{/if}
            {/snippet}
          </PopCard>
          <PopCard id="decides" i={5} span={3} tone="ink" kicker="How the desk decides" title="From a new listing to your decision" line="It looks for new coins, screens them for safety, then several AI analysts argue the case and a final review rates it. You decide what goes on the watchlist.">
            {#snippet figure()}Three gates{/snippet}
            {#snippet viz()}<Funnel stages={funnelStages} live={!mandate.paused} />{/snippet}
            {#snippet detail()}
              <InkSection kicker="How the desk decides" title="From a new listing to your decision, in three steps." {steps}
                action={outOfCredit ? { label: 'Top up AI credit', href: '/research/admin/money' } : null} />
            {/snippet}
          </PopCard>
        </div>
      </section>
    {/if}
  {/snippet}
  {#snippet note()}{/snippet}
  {#snippet list()}{/snippet}
  {#snippet inspector()}<Inspector open={false} kind="Decision" />{/snippet}
</Screen>

{#if dialog && dialogCopy}
  <ConfirmDialog bind:open={dialogOpen} key={dialog.key} kind={dialogCopy.kind} title={dialogCopy.title} body={dialogCopy.body} backOut={dialogCopy.backOut}
    confirm={dialogCopy.confirm} variant={dialog.key === 'release' ? 'destructive-solid' : 'neutral'} pendingLabel={dialog.key === 'release' ? 'Starting...' : 'Raising...'} onconfirm={confirmDialog} />
{/if}

<style>
  /* The stage: the stack of index cards beside the case spread, with room between them for the selected card's wedge. */
  .stage { display: grid; grid-template-columns: minmax(0, 1fr); min-width: 0; margin-top: var(--size-6); }
  @media (width >= 1024px) { .stage:not(.solo) { grid-template-columns: 320px minmax(0, 1fr); column-gap: var(--size-10); } }
  .list { min-width: 0; }
  .swipe { min-width: 0; touch-action: pan-y; }
  .phone-stage { display: grid; min-width: 0; }
  /* On a desk the stack rides along under the top bar while the case is read, so the next card is always in reach. */
  @media (width >= 1024px) { .stage:not(.solo) .list { position: sticky; top: calc(48px + var(--size-4)); align-self: start; } }
  .hint { display: flex; flex-wrap: wrap; gap: var(--size-2) var(--size-4); margin: var(--size-3) 0 0; color: var(--fg-muted); }
  .hint span { display: inline-flex; align-items: center; gap: var(--size-1); }
  .hint kbd { min-width: 18px; padding: 0 4px; border: 1px solid var(--border); border-radius: var(--radius-md); font-family: var(--font-mono); font-size: var(--text-micro); line-height: var(--text-micro-lh); text-align: center; color: var(--fg); }
  /* Focus mode: everything but the case steps aside; the case takes the content width. */
  :global(:root[data-focus="case"]) [data-hide-in-focus], :global(:root[data-focus="case"] [data-component="Sidebar"]) { display: none; }
  .stage.focused { grid-template-columns: minmax(0, 1fr); justify-items: center; }
  .stage.focused :global([data-component="CasePanel"]) { width: min(100%, 880px); border-left: 0; }
  /* The desk: a bento of pop-out cards. Three columns on a desk, two on a tablet (the ink card keeps the full row),
     one in the hand. */
  .desk-wrap { margin-top: var(--size-7, 48px); }
  .desk { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-5); margin-top: var(--size-4); }
  @media (width < 1024px) { .desk { grid-template-columns: repeat(2, minmax(0, 1fr)); } .desk :global(.cell) { grid-column: auto; } .desk :global(.cell[data-tone="ink"]) { grid-column: 1 / -1; } }
  @media (width < 640px) { .desk { grid-template-columns: minmax(0, 1fr); } }
  .unit { margin-left: 0.25em; font-size: var(--text-h2); letter-spacing: 0; color: var(--fg-muted); font-weight: 400; }
  .up { color: var(--fg-success); }
  .down { color: var(--fg-danger); }
  .gap { margin: var(--size-4) 0; }
  .note { margin: var(--size-3) 0 0; color: var(--fg-muted); }
</style>
