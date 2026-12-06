<script lang="ts">
  /*
    The asset page as a research note. One long read in investor order, each part numbered and in the outline:
      1 Overview: what it is, then a lead that changes with the asset's state (held, watchlist, idea, passed), the key
        stats and the sourcing in one line;
      2 Position and price: what you hold across every book and the value held day by day (GET /api/subjects/{id}/
        position), or the price with your entry and the thesis floor drawn on it;
      3 Thesis: the position thesis (locked at entry) or the research thesis, each condition with its figures
        (ConditionTable reads the core's `reading`), then the research thesis beside the locked one (ThesisCompare);
      4 Research: the summary, the bull, base and bear fan, the evidence balance, the risks and the open questions;
      5 Valuation; 6 Ask Mandate (a question, its cost before anything runs, and the Asked list with
      each answer's figures and what it proposes, which only you accept or deny); 7 On-chain for crypto, or
      Fundamentals and News and filings for a stock; 8 Recent; 9 Actions.
    The header holds the name, the core's one-line verdict (thesis view verdict_line), the price and the rating box.
    Once it scrolls away the summary bar keeps the price, the P&L and the thesis state in view. Every verb is said
    once, in Actions (the rating box carries the one that matters now), and each asks first.
    Internal names stay: the route reads /api/subjects/*, the screen id is still `subject`.
  */
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { toast } from 'svelte-sonner';
  import { MediaQuery } from 'svelte/reactivity';
  import { useQueryClient } from '@tanstack/svelte-query';
  import { Screen, PageHeader, BlockHead, Skeleton, ConfirmDialog, OnThisPage, Button, type Action } from '#lib/components';
  import Banner from '#lib/shell/Banner.svelte';
  import { ApiError, watchedWords, queueDeepDive } from '#lib/api';
  import { keys } from '#lib/query/keys';
  import { formatUsd } from '#lib/money';
  import { useSubject, useSubjectEvents, useSubjectCost, useReport, useRun, useSubjectList, useIdentity, useMarket, useFinding, useFilings } from '#lib/screens/detail/query';
  import { putStatus, postLater, postUndo, valueOf } from '#lib/screens/detail/api';
  import { stageWord, kindWord, when, scoreText, plural, duration, span, errorPlain, callShort } from '#lib/screens/detail/copy';
  import { symOf, hueOf, claimRows, specimenClaims } from '#lib/screens/detail/subject';
  import { factsFor, sourceLine } from '#lib/screens/detail/market';
  import { mandateLabels } from '#lib/labels';
  import { useSignoffDecide } from '#lib/screens/signoff/query';
  import { useSubjectThesis } from '#lib/screens/thesis/query';
  import { useLockWrites } from '#lib/screens/portfolio/query';
  import ValueScale from '#lib/components/ValueScale.svelte';
  import LabelChips from '#lib/components/LabelChips.svelte';
  import AssetIdentity from '#lib/components/AssetIdentity.svelte';
  import EvidenceList from '#lib/screens/detail/EvidenceList.svelte';
  import ScoreBreakdown from '#lib/screens/detail/ScoreBreakdown.svelte';
  import Lifecycle from '#lib/screens/detail/Lifecycle.svelte';
  import RowList, { type Row } from '#lib/screens/detail/RowList.svelte';
  import Notes from '#lib/screens/detail/Notes.svelte';
  import CostToDate from '#lib/screens/detail/CostToDate.svelte';
  import AssetHero from '#lib/screens/detail/AssetHero.svelte';
  import AssetMark from '#lib/screens/detail/AssetMark.svelte';
  import AssetStepper from '#lib/screens/detail/AssetStepper.svelte';
  import FoundBlock from '#lib/screens/detail/FoundBlock.svelte';
  import ChecksBlock from '#lib/screens/detail/ChecksBlock.svelte';
  import CompanyBlock from '#lib/screens/detail/CompanyBlock.svelte';
  import MarketFacts from '#lib/screens/detail/MarketFacts.svelte';
  import KeepTrack from '#lib/screens/detail/KeepTrack.svelte';
  import ThemeChips from '#lib/screens/detail/ThemeChips.svelte';
  import ThesisBlock from '#lib/screens/thesis/ThesisBlock.svelte';
  import { usePosition, useFundamentals, useAssetDives, useAsks } from '#lib/screens/asset/query';
  import { postAsk, decideProposal, type Ask as AskRow, type AskInput, type AskProposal } from '#lib/screens/asset/asks';
  import AskBox from '#lib/screens/asset/AskBox.svelte';
  import AskAnswer from '#lib/screens/asset/AskAnswer.svelte';
  import NoteFrame from '#lib/screens/asset/NoteFrame.svelte';
  import AssetHeader from '#lib/screens/asset/AssetHeader.svelte';
  import SummaryBar from '#lib/screens/asset/SummaryBar.svelte';
  import RatingBox from '#lib/screens/asset/RatingBox.svelte';
  import StateLead from '#lib/screens/asset/StateLead.svelte';
  import PositionPanel from '#lib/screens/asset/PositionPanel.svelte';
  import ConditionTable from '#lib/screens/asset/ConditionTable.svelte';
  import ThesisCompare, { type Side } from '#lib/screens/asset/ThesisCompare.svelte';
  import ThesisStamp from '#lib/screens/asset/ThesisStamp.svelte';
  import ScenarioFan from '#lib/screens/asset/ScenarioFan.svelte';
  import EvidenceBalance from '#lib/screens/asset/EvidenceBalance.svelte';
  import Fundamentals from '#lib/screens/asset/Fundamentals.svelte';
  import OnChainPanel from '#lib/screens/asset/OnChainPanel.svelte';
  import RecentTimeline, { type TimelineItem } from '#lib/screens/asset/RecentTimeline.svelte';
  import ActionsPanel, { type ActionRow } from '#lib/screens/asset/ActionsPanel.svelte';
  import { who } from '#lib/mandate/me.svelte';
  import More from '#lib/screens/asset/More.svelte';
  import Stack from '#lib/screens/asset/Stack.svelte';
  import { rise } from '#lib/screens/detail/rise';
  import { conditionRow, type ConditionRow, leadFor, money, signedMoney, signedPct, qtyText, dayText, whenText, dir, confidence, cap, type Lead } from '#lib/screens/asset/words';
  import { readSeen, writeSeen, changedKeys } from '#lib/screens/asset/changed';

  const id = $derived(page.params.id ?? '');
  const qc = useQueryClient();
  const subj = useSubject(() => id);
  const list = useSubjectList();
  const s = $derived(subj.data?.subject && subj.data.subject.id === id ? subj.data.subject : null);
  const reports = $derived(subj.data?.subject?.id === id ? subj.data?.reports ?? [] : []);
  const latest = $derived(reports[0] ?? null);
  const rep = useReport(() => latest?.id ?? null);
  const run = useRun(() => (who.admin ? latest?.run_id ?? null : null));
  const events = useSubjectEvents(() => id);
  const cost = useSubjectCost(() => id);
  const dives = useAssetDives(() => id);
  const ident = useIdentity(() => id);
  const market = useMarket(() => id);
  const finding = useFinding(() => id);
  const posQ = usePosition(() => id);
  const thesisQ = useSubjectThesis(() => id);
  const lockWrites = useLockWrites();
  const isStock = $derived(s?.kind === 'stock');
  const filings = useFilings(() => (isStock ? id : null));
  const funds = useFundamentals(() => (isStock ? id : null));
  const decide = useSignoffDecide();
  const desk = new MediaQuery('(width >= 1024px)', true);

  const ADDRESS = /^[1-9A-HJ-NP-Za-km-z]{32,44}$|^0x[0-9a-fA-F]{40}$/;
  const report = $derived(rep.data?.report && latest && rep.data.report.id === latest.id ? rep.data.report : null);
  const evidence = $derived(report ? rep.data?.evidence ?? [] : []);
  const out = $derived(report && run.data?.run?.id === latest?.run_id ? run.data?.run?.report ?? null : null);
  const rows = $derived(claimRows(evidence));
  const mk = $derived(market.data && market.data.subject_id === id ? market.data : null);
  const fd = $derived(finding.data && finding.data.subject_id === id ? finding.data : null);
  // The paper book (positions, locks, trades) is the admin wallet's desk; everyone else sees their own holding.
  const pos = $derived(who.admin && posQ.data && posQ.data.subject_id === id ? posQ.data : null);
  const tv = $derived(thesisQ.data && thesisQ.data.subject_id === id ? thesisQ.data : null);
  const idn = $derived(ident.data?.subject_id === id ? ident.data : null);
  const diveList = $derived([...(dives.data ?? [])].filter((b) => b.subject_id === id).sort((a, b) => Date.parse(b.started_at) - Date.parse(a.started_at)));
  const symbol = $derived((fd?.symbol || idn?.symbol || (s ? symOf(s) : '')).toUpperCase());
  const name = $derived(s?.name ?? (s?.identifier && !ADDRESS.test(s.identifier) ? s.identifier : null) ?? (symbol || 'Coin'));
  const short = $derived(symbol || name);
  const label = $derived(symbol && symbol !== name.toUpperCase() ? `${name} ($${symbol})` : name);
  /** The service says it does not know this coin (as against failing to answer). */
  const unknown = $derived(subj.error instanceof ApiError && (subj.error.status === 404 || subj.error.status === 400));
  const lead = $derived<Lead>(leadFor(s?.status, pos));
  const held = $derived(lead === 'held');
  type Holding = { mint: string; value_usd?: number | null; share?: number | null };
  let holdings = $state<{ wallet: string; rows: Holding[] } | null>(null);
  $effect(() => {
    const a = who.view;
    if (!who.known || !a || holdings?.wallet === a) return;
    fetch(`/api/wallets/${encodeURIComponent(a)}`, { credentials: 'same-origin', headers: { Accept: 'application/json' } })
      .then(async (r) => { if (!r.ok) return; const d = (await r.json()) as { judged?: Holding[]; listed?: Holding[] }; holdings = { wallet: a, rows: [...(d.judged ?? []), ...(d.listed ?? [])] }; })
      .catch(() => undefined);
  });
  const holding = $derived.by(() => {
    const h = s && holdings?.wallet === who.view ? holdings.rows.find((r) => r.mint === s.identifier) : null;
    if (!h || h.value_usd == null) return null;
    const worth = h.value_usd.toLocaleString('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: h.value_usd >= 100 ? 0 : 2 });
    const part = h.share != null ? `, ${(h.share * 100).toFixed(1)}% of the wallet` : '';
    return `${who.wallet && who.wallet === who.view ? 'You hold' : 'This wallet holds'} ${worth} of ${symbol || 'this coin'}${part}.`;
  });

  // ---- the header: identity line, verdict, price, rating box ----
  const meta = $derived(s ? [symbol || null, kindWord(s.kind), isStock ? (idn?.exchange || null) : idn?.chain_label || s.chain, who.admin ? stageWord(s.status) : null].filter(Boolean).join(' · ') : '');
  const markInput = $derived(s ? { id: s.id, name, sym: symbol || symOf(s), score: report ? scoreText(report.score_total) : 'not known',
    stage: report ? `researched ${when(report.created_at, false)}` : who.admin ? stageWord(s.status) : '', hue: hueOf(s.id), claims: specimenClaims(evidence) } : null);
  const priceNow = $derived(mk ? (mk.primary === 'tvl' ? mk.tvl_usd : mk.price_usd) ?? pos?.price ?? null : pos?.price ?? null);
  const moveKey = $derived(mk?.change_pct['7d'] != null ? '7d' : '24h');
  const movePct = $derived(mk?.change_pct[moveKey] ?? null);
  const lock = $derived(who.admin ? tv?.trade ?? null : null);
  const researchV = $derived(tv?.research ?? tv?.current ?? null);
  type Stamp = 'intact' | 'at_risk' | 'broken' | 'unchecked' | 'none';
  const lockStamp = (st: string): Stamp => (st === 'broken' ? 'broken' : st === 'failing' || st === 'tripping' ? 'at_risk' : st === 'unchecked' ? 'unchecked' : 'intact');
  const versionStamp = (v: NonNullable<typeof researchV>): Stamp => {
    if (v.status === 'broken') return 'broken';
    const ps = v.predicates ?? [];
    if (ps.some((p) => p.state === 'tripping' || p.state === 'breached')) return 'at_risk';
    return ps.length && ps.every((p) => !p.last_checked_at) ? 'unchecked' : 'intact';
  };
  // a trade lock exists only for an open position, so it leads even before the position read lands
  const lockOn = $derived(!!lock);
  const stamp = $derived<Stamp>(lockOn && lock ? lockStamp(lock.state) : researchV ? versionStamp(researchV) : 'none');
  const thesisLabel = $derived(lockOn ? 'Position thesis' : researchV ? 'Research thesis' : 'Thesis');
  const value = $derived(valueOf(report ?? latest));
  const fair = $derived(latest && (latest.value_anchor_usd != null || latest.value_gap_pct != null) ? { value: latest.value_anchor_usd ?? null, gap_pct: latest.value_gap_pct ?? null } : null);
  const benchmark = $derived(((out as { benchmark?: string } | null)?.benchmark || (isStock ? 'SPY' : 'BTC')).toUpperCase());
  const relative = $derived(out?.direction ? callShort(out.direction, benchmark) : null);
  const conf = $derived(confidence(report?.confidence ?? latest?.confidence ?? null));
  const verdict = $derived(tv?.verdict_line ?? (report ? '' : s ? 'Not researched yet.' : ''));

  // ---- what changed since your last visit (this browser only) ----
  const parts = $derived<Record<string, string>>({
    verdict: verdict, rating: researchV ? `${researchV.stance}:${researchV.conviction}` : '', fair: fair ? `${fair.value}:${fair.gap_pct}` : '',
    relative: relative ?? '', evidence: latest?.score_total != null ? String(latest.score_total) : '', confidence: conf ? String(conf.pct) : '', stamp,
  });
  let before = $state<ReturnType<typeof readSeen>>(null);
  let since = $state<string | null>(null);
  let readFor = '';
  const settled = $derived(!!s && !thesisQ.isPending && !subj.isFetching);
  $effect(() => {
    if (!settled || readFor === id) return;
    readFor = id;
    before = readSeen(id);
    since = before?.at ?? null;
    const snap = { ...parts };
    const t = setTimeout(() => writeSeen(id, snap), 4000);
    return () => clearTimeout(t);
  });
  const changed = $derived(changedKeys(before, parts));

  // ---- verbs: each said once (Actions), the one that matters now also in the rating box ----
  let pending = $state<string | null>(null);
  let readyOpen = $state(false);
  const settle = () => Promise.all([qc.invalidateQueries({ queryKey: keys.subject.one(id) }), qc.invalidateQueries({ queryKey: keys.needs_you.all() }), qc.invalidateQueries({ queryKey: keys.subject.all() })]);
  async function setStatus(status: 'watchlist' | 'vetoed', verb: string, said: string) {
    if (pending) return;
    pending = verb;
    try {
      const t = await putStatus(id, status);
      const done = status === 'watchlist' ? watchedWords(name, t) : said;
      await settle();
      if (t?.undo_token) {
        const token = t.undo_token;
        toast(done, { duration: Math.max(4000, (t.undo_ms ?? 7000) - 250), action: { label: 'Undo', onClick: async () => {
          try { await postUndo(token); await settle(); toast(`Undone. ${name} is back where it was.`); }
          catch (e) { toast(e instanceof ApiError && e.status === 409 ? 'Too late to undo; the change has landed.' : `Undo failed: ${(e as Error).message}.`); }
        } } });
      } else toast(done);
    } catch (e) { toast(`Mandate did not take it: ${(e as Error).message}. Not retried.`); }
    finally { pending = null; }
  }
  let passOpen = $state(false);
  async function notNow() {
    if (pending) return;
    pending = 'Not now';
    try { await postLater(id); await qc.invalidateQueries({ queryKey: keys.needs_you.all() }); toast(`Not now. ${name} leaves your action items for 4 hours.`); }
    catch (e) { toast(`Could not save: ${(e as Error).message}.`); }
    finally { pending = null; }
  }
  const p = (v: string) => pending === v;
  const early = $derived(!!s && ['candidate', 'scouted', 'researched'].includes(s.status));
  const watchA = $derived<Action>({ label: 'Add to watchlist', variant: 'primary', pending: p('Watch'), pendingLabel: 'Adding...', onclick: () => setStatus('watchlist', 'Watch', `${name} is on the watchlist.`) });
  const passA = $derived<Action>({ label: 'Pass', pending: p('Pass'), pendingLabel: 'Passing...', onclick: () => { passOpen = true; } });
  const laterA = $derived<Action>({ label: 'Not now', pending: p('Not now'), pendingLabel: 'Not now', onclick: notNow });
  const readyA: Action = { label: 'Mark ready to buy', variant: 'primary', onclick: () => { readyOpen = true; } };
  const closeA = $derived<Action>({ label: 'Close the position', variant: 'primary', onclick: () => goto(`/research/admin/portfolio?position=${encodeURIComponent(id)}`) });

  const costText = $derived(fd?.estimate.text && fd.estimate.text !== 'not sized yet' ? fd.estimate.text : '');
  type Ask = 'signoff' | 'research' | 'reject';
  let ask = $state<Ask | null>(null);
  let askOpen = $state(false);
  let researchPending = $state<Ask | 'reopen' | null>(null);
  const paid = $derived(costText ? `It costs ${costText} from today's AI budget.` : 'It is paid from today\'s AI budget.');
  const askCopy = $derived.by(() => {
    if (ask === 'reject') return { kind: 'PASS', title: `Pass on ${label}?`, body: `${label} stays listed as passed with today's date and your name. Nothing is spent, and Send back undoes it.`, confirm: 'Pass', back: 'Keep waiting', pending: 'Passing...', variant: 'neutral' as const };
    if (ask === 'signoff') return { kind: 'DEEP RESEARCH', title: `Research ${label}?`, body: `Queues a deep dive on ${label}, first in line. ${paid}`, confirm: 'Approve research', back: 'Not yet', pending: 'Queuing...', variant: 'primary' as const };
    if (isStock) return { kind: 'DEEP RESEARCH', title: `Research ${label}?`, body: `Queues a deep dive on ${label} in your queue: the researchers read the company's SEC filings, fundamentals and insider trades, argue the case against it and write a research note with its thesis and its invalidation. ${paid}`, confirm: 'Research this stock', back: 'Not yet', pending: 'Queuing...', variant: 'primary' as const };
    return { kind: 'DEEP RESEARCH', title: `Research ${label}?`, body: `Queues a deep dive on ${label} in your queue: the researchers read the sources, argue the case against it and write a report with its evidence strength. ${paid}`, confirm: 'Research this', back: 'Not yet', pending: 'Queuing...', variant: 'primary' as const };
  });
  const refresh = () => Promise.all([settle(), qc.invalidateQueries({ queryKey: keys.bundle.all() })]);
  function onverb(v: Ask | 'reopen') {
    if (v === 'reopen') { void sendSignoff('reopen'); return; }
    ask = v; askOpen = true;
  }
  async function sendSignoff(d: 'approve' | 'reject' | 'reopen') {
    const cid = fd?.signoff.candidate_id ?? fd?.candidate?.id;
    if (!cid) { toast('This asset is not waiting for research approval.'); return; }
    researchPending = d === 'approve' ? 'signoff' : d === 'reject' ? 'reject' : 'reopen';
    try { const a = await decide.mutateAsync({ d, ids: [cid] }); toast(a.sentence); await refresh(); }
    catch (e) { toast(`Mandate did not take it: ${(e as Error).message}. Not retried.`); }
    finally { researchPending = null; }
  }
  async function confirmAsk() {
    if (ask === 'signoff') return sendSignoff('approve');
    if (ask === 'reject') return sendSignoff('reject');
    if (ask === 'research' && s) {
      researchPending = 'research';
      try { await queueDeepDive({ kind: s.kind, chain: s.chain, identifier: s.identifier ?? '', name: s.name }); toast(`Deep dive queued for ${label}.`); await refresh(); }
      catch (e) { toast(`Mandate did not take it: ${(e as Error).message}. Not retried.`); }
      finally { researchPending = null; }
    }
  }
  const research = $derived.by((): { state: string; cost?: string; action?: Action } => {
    if (fd?.research.running) return { state: 'A deep dive is on its way; its report lands on this page.' };
    if (report) return { state: `Researched ${when(report.created_at, false)}, evidence strength ${scoreText(report.score_total)}/100.`, cost: costText ? `${cap(costText)} from today's AI budget` : undefined,
      action: { label: 'Research again', onclick: () => onverb('research'), pending: researchPending === 'research', pendingLabel: 'Queuing...' } };
    if (fd?.signoff.state === 'waiting') return { state: 'Waits for research approval.', cost: costText ? `${cap(costText)} from today's AI budget` : undefined, action: { label: 'Approve research', variant: 'primary', onclick: () => onverb('signoff'), pending: researchPending === 'signoff', pendingLabel: 'Queuing...' } };
    if (fd?.signoff.state === 'rejected') return { state: `You passed on it${fd.signoff.decided_at ? ` on ${when(fd.signoff.decided_at, false)}` : ''}.`, cost: 'No cost', action: { label: 'Send back', onclick: () => onverb('reopen'), pending: researchPending === 'reopen', pendingLabel: 'Sending back...' } };
    return { state: 'Not researched yet.', cost: costText ? `${cap(costText)} from today's AI budget` : undefined, action: { label: isStock ? 'Research this stock' : 'Research this', variant: 'primary', onclick: () => onverb('research'), pending: researchPending === 'research', pendingLabel: 'Queuing...' } };
  });
  const primary = $derived.by((): Action | null => {
    if (!who.admin) return null; // the page's verbs are for admin wallets
    if (held && lock?.exit_prompt) return closeA;
    if (lead === 'idea') return research.action ?? null;
    if (lead === 'passed') return fd?.signoff.state === 'rejected' ? research.action ?? null : null;
    if (s?.status === 'watchlist') return readyA;
    return null;
  });
  const actionRows = $derived.by((): ActionRow[] => {
    if (!s) return [];
    const st = s.status;
    const out: ActionRow[] = [];
    if (held) out.push({ key: 'close', name: 'Close the position', state: lock?.exit_prompt ? 'The position thesis broke: closing is yours to choose, in the book.' : 'Open in the book; closing there asks first.', cost: 'No cost: a paper trade', action: closeA, glyph: 'arrow-up-right' });
    out.push({ key: 'watch', name: early ? 'Add to watchlist' : 'Watchlist', glyph: 'eye',
      state: st === 'watchlist' ? 'On the watchlist and the price checks. Mark ready to buy when it is.' : st === 'promoted' ? 'Ready to buy, still on the price checks.' : ['position', 'exited'].includes(st) ? 'In the paper portfolio.' : ['vetoed', 'dropped'].includes(st) ? 'Not on the watchlist: it was passed.' : 'Not on the watchlist yet. Adding it puts it on the desk watchlist and the price checks.',
      cost: 'No cost', action: early ? watchA : st === 'watchlist' ? readyA : undefined });
    out.push({ key: 'research', name: isStock ? 'Research this stock' : 'Research', state: research.state, cost: research.cost, action: research.action, glyph: 'flask-conical' });
    out.push({ key: 'pass', name: 'Pass', glyph: 'ban', cost: 'No cost',
      state: st === 'vetoed' ? 'Passed.' : st === 'dropped' ? 'Screened out by the rules.' : 'Not passed. Passing takes it out of your action items and stops its research.',
      action: early || st === 'watchlist' || st === 'promoted' ? passA : undefined });
    if (early) out.push({ key: 'later', name: 'Not now', state: 'Leaves your action items for 4 hours.', cost: 'No cost', action: laterA });
    return out;
  });

  // ---- the chart's story: your entry, the thesis floor, and what happened on the line ----
  const lockConds = $derived(lockOn && lock ? lock.conditions : []);
  const floorRule = $derived.by(() => {
    const cs = (lockOn ? lockConds : researchV?.predicates ?? []) as { metric?: string | null; op?: string | null; threshold?: number | null }[];
    const c = cs.find((x) => (x.metric ?? '').startsWith('price') && (x.op === 'lt' || x.op === 'lte') && typeof x.threshold === 'number');
    return c ? { v: c.threshold as number, label: 'Thesis floor', tone: 'danger' as const } : null;
  });
  const rules = $derived([...(held && pos?.avg_cost ? [{ v: pos.avg_cost, label: 'Entry' }] : []), ...(floorRule ? [floorRule] : [])]);
  const marks = $derived.by(() => {
    const m: { key: string; t: number; letter: string; label: string; tone?: 'danger' | 'ok' | 'ink' }[] = [];
    for (const t of pos?.trades ?? []) m.push({ key: `trade-${t.at}`, t: Date.parse(t.at), letter: t.side === 'buy' ? 'B' : 'S', label: `${t.side === 'buy' ? 'Bought' : 'Sold'} ${qtyText(Math.abs(t.qty_delta))} on ${dayText(t.at)}`, tone: t.side === 'sell' ? 'danger' : 'ink' });
    if (lockOn && lock) m.push({ key: 'lock', t: Date.parse(lock.locked_at), letter: 'L', label: `Position thesis locked on ${dayText(lock.locked_at)}` });
    for (const c of lockConds) if (c.broken_at) m.push({ key: `broken-${c.predicate_id}`, t: Date.parse(c.broken_at), letter: 'x', label: `Condition broken on ${dayText(c.broken_at)}: ${c.claim}`, tone: 'danger' });
    for (const r of reports) m.push({ key: `report-${r.id}`, t: Date.parse(r.created_at), letter: 'R', label: `Research finished on ${dayText(r.created_at)}`, tone: 'ok' });
    return m;
  });
  let hot = $state<string | null>(null);

  // ---- the thesis: the conditions with figures, and the compare ----
  const condRows = $derived((lockOn ? lockConds : researchV?.predicates ?? []).map((c) => conditionRow(c as Parameters<typeof conditionRow>[0])));
  const lockedSide = $derived<Side | null>(lockOn && lock ? { version: lock.thesis_version, at: lock.locked_at, stance: lock.stance, conviction: null, headline: lock.headline,
    state: lockStamp(lock.state) === 'unchecked' ? 'unchecked' : (lockStamp(lock.state) as Side['state']), conditions: lock.conditions.map((c) => ({ id: c.predicate_id, claim: c.claim })) } : null);
  const researchSide = $derived<Side | null>(lockOn && researchV ? { version: researchV.version, at: researchV.created_at, stance: researchV.stance, conviction: researchV.conviction, headline: researchV.headline,
    state: (() => { const x = versionStamp(researchV); return x === 'none' ? 'unchecked' : x; })(), conditions: (researchV.predicates ?? []).map((c) => ({ id: c.predicate_id, claim: c.claim })) } : null);
  // A faulty locked condition (it could never have been a fair test) may be dropped from the lock; it asks first.
  let dropping = $state<ConditionRow | null>(null);
  let dropOpen = $state(false);
  const askDrop = (r: ConditionRow) => { dropping = r; dropOpen = true; };
  async function confirmDrop() {
    if (!lock || !dropping) return;
    await lockWrites.drop.mutateAsync({ lockId: lock.id, predicateId: dropping.id });
    await qc.invalidateQueries({ queryKey: keys.subject.one(id) });
    toast(`Dropped "${dropping.claim}" from the lock; the position thesis re-locked without it.`);
  }
  const thesisOpen = $derived(!tv || !(lockOn || tv.current) || !!tv.proposed || tv.state === 'failed' || tv.state === 'building');

  // ---- research ----
  type Scenario = { name: string; probability: number | null; implied_change_pct: number | null; assumption: string };
  const scenarios = $derived.by((): Scenario[] => {
    const raw = (out as { scenarios?: unknown } | null)?.scenarios;
    if (!Array.isArray(raw)) return [];
    return raw.map((x: Record<string, unknown>) => ({ name: String(x.name ?? ''), probability: typeof x.probability === 'number' ? x.probability : null,
      implied_change_pct: typeof x.implied_change_pct === 'number' ? x.implied_change_pct : null, assumption: String(x.assumption ?? '') })).filter((x) => x.name);
  });
  const analysts = $derived(diveList[0]?.runs ?? null);
  const risks = $derived(report?.risks ?? []);
  const unknowns = $derived(report?.unknowns ?? []);
  const blocked = $derived(report?.blocked_fetches ?? []);
  const invalidation = $derived((out as { invalidation?: string } | null)?.invalidation ?? '');
  const valuation = $derived((out?.valuation ?? null) as { fair_value_basis?: string; market_implied?: string; gap?: string } | null);

  // ---- overview ----
  const labels = $derived.by(() => {
    const own = mandateLabels(s?.labels);
    const sector = isStock && filings.data?.subject_id === id ? filings.data.sector || '' : '';
    return [...(own.length ? own : mandateLabels(fd?.candidate?.labels)), ...(sector ? [sector] : [])];
  });
  const facts = $derived(factsFor(mk, fd));
  const sourcing = $derived.by(() => {
    const c = fd?.candidate;
    const prov = idn?.provenance;
    if (c) return `Found by ${c.feed_words || 'a data source'} on ${dayText(c.first_seen)}, seen ${plural(c.seen_count, 'time')}${fd?.scout ? `; screen rating ${fd.scout.score}/100` : ''}.`;
    if (prov?.found_by === 'you') return `Added by you on ${dayText(prov.created_at)}${prov.lists[0] ? ` to ${prov.lists[0].list}` : ''}.`;
    return s ? `On record since ${dayText(s.created_at)}.` : '';
  });
  const watchEntry = $derived(idn?.provenance.lists.find((l) => l.entry_price !== null) ?? null);
  const leadCopy = $derived.by((): { title: string; lines: string[]; tone: 'danger' | 'warn' | 'ok' | 'neutral' } => {
    if (lead === 'held' && pos) {
      const book = pos.books.length === 1 ? pos.books[0].book : `${pos.books.length} books`;
      const thesis = lockOn && lock ? `${lock.word.replace(/\.$/, '')} (locked ${dayText(lock.locked_at)}).` : 'No position thesis locked yet.';
      return { title: 'Your position', tone: stamp === 'broken' ? 'danger' : stamp === 'at_risk' ? 'warn' : 'ok',
        lines: [`You hold ${qtyText(pos.qty)} ${short} in ${book}, worth ${money(pos.value)}, ${signedMoney(pos.pnl)} (${signedPct(pos.pnl_pct)}) on what you put in.`, thesis] };
    }
    if (lead === 'watchlist') {
      const since = watchEntry ? `On your list since ${dayText(watchEntry.added_at)} at ${money(watchEntry.entry_price)}` : 'On your list';
      const moved = watchEntry?.entry_price && priceNow ? `, ${signedPct((priceNow / watchEntry.entry_price - 1) * 100)} since added` : '';
      return { title: 'Your list', tone: stamp === 'broken' ? 'danger' : stamp === 'at_risk' ? 'warn' : 'neutral',
        lines: [`${since}${moved}.`, researchV ? `Research thesis ${stamp === 'at_risk' ? 'at risk' : stamp === 'none' ? 'not written' : stamp}.` : 'No research thesis yet.'] };
    }
    if (lead === 'passed') {
      const why = s?.dead_token?.reason ? `Screened out: ${s.dead_token.reason}` : fd?.signoff.state === 'rejected' ? `You passed on it${fd.signoff.decided_at ? ` on ${dayText(fd.signoff.decided_at)}` : ''}.` : s?.status === 'dropped' ? 'Screened out by the rules.' : 'You passed on it.';
      return { title: 'Passed', tone: 'neutral', lines: [why] };
    }
    const rated = fd?.scout ? `Screen rating ${fd.scout.score}/100: ${cap(fd.scout.rating)}.` : 'Not screened yet.';
    return { title: 'Idea', tone: 'neutral', lines: [rated, fd?.scout?.one_line ? fd.scout.one_line : `A deep dive ${costText ? `costs about ${costText}` : 'is paid from the AI budget'}.`] };
  });

  // ---- recent: one feed ----
  const timeline = $derived.by((): TimelineItem[] => {
    const outItems: TimelineItem[] = [];
    for (const t of pos?.trades ?? []) outItems.push({ key: `trade-${t.at}`, at: t.at, kind: 'trade', title: `${t.side === 'buy' ? 'Bought' : 'Sold'} ${qtyText(Math.abs(t.qty_delta))} ${short}${t.price !== null ? ` at ${money(t.price)}` : ''}`, line: t.book, tone: t.side === 'sell' ? 'down' : undefined });
    if (lockOn && lock) {
      outItems.push({ key: 'lock', at: lock.locked_at, kind: 'thesis', title: `Position thesis locked, version ${lock.thesis_version}`, line: lock.headline });
      for (const c of lock.conditions) {
        if (c.broken_at) outItems.push({ key: `broken-${c.predicate_id}`, at: c.broken_at, kind: 'thesis', title: `Condition broken: ${c.claim.replace(/\.$/, '')}`, tone: 'danger' });
        else if (c.first_trip_at) outItems.push({ key: `risk-${c.predicate_id}`, at: c.first_trip_at, kind: 'thesis', title: `Condition at risk: ${c.claim.replace(/\.$/, '')}` });
      }
    }
    for (const r of reports) outItems.push({ key: `report-${r.id}`, at: r.created_at, kind: 'research', title: `Research finished: evidence strength ${scoreText(r.score_total)}/100`, line: r.value_word ? cap(r.value_word) : undefined, tone: 'ok' });
    for (const b of diveList) if (b.status === 'failed') outItems.push({ key: `dive-${b.id}`, at: b.started_at, kind: 'research', title: who.admin ? 'Deep dive failed' : `Research on ${short} did not finish.`, line: who.admin ? (b.error ? errorPlain(b.error)?.line : undefined) : 'Mandate will try again.', href: `/research/deep-dive/${b.id}`, tone: 'danger' });
    if (who.admin) for (const e of events.data ?? []) outItems.push({ key: `stage-${e.id}`, at: e.ts, kind: 'stage', title: `${e.from_status ? `${stageWord(e.from_status)} to ` : ''}${stageWord(e.to_status)}`, line: e.reason ?? undefined });
    if (isStock && filings.data?.subject_id === id) for (const f of filings.data.filings.slice(0, 8)) outItems.push({ key: `filing-${f.accession}`, at: f.filed, kind: 'filing', title: `${f.form}${f.description ? `: ${f.description}` : ''}`, href: f.url });
    return outItems;
  });

  // ---- actions: deep dives, reports, data gaps ----
  const diveRows = $derived<Row[]>(diveList.map((b) => ({
    key: b.id, href: `/research/deep-dive/${b.id}`, name: when(b.started_at),
    status: b.status === 'done' ? 'done' : b.status === 'failed' ? 'failed' : b.status === 'running' ? 'running' : b.status === 'waiting' ? 'waiting' : 'queued',
    line: [plural(b.runs, 'researcher'), b.finished_at ? `ran ${duration(span(b.started_at, b.finished_at))}` : null, b.error ? errorPlain(b.error)?.line : null].filter(Boolean).join(' · '),
    figure: b.cost_usd === null ? 'not known' : formatUsd(b.cost_usd),
  })));
  const fallbackCost = $derived.by(() => {
    const ps = diveList.map((b) => b.cost_usd).filter((v) => v !== null && v !== undefined).map(Number);
    return ps.length ? ps.reduce((a, b) => a + b, 0).toFixed(8) : !latest && !diveList.length ? '0' : null;
  });
  const gaps = $derived([...(mk?.notes ?? []), ...blocked.map((b) => `Could not open ${b}`)]);
  const apiLine = (path: string, e: unknown, plain = 'Mandate could not load this just now. Try again in a minute.') =>
    (who.admin ? `GET ${path} returned ${e instanceof ApiError ? e.status : 'an error'}: ${(e as Error)?.message ?? 'no response'}.` : plain);

  // ---- Ask Mandate: a question, its cost before anything runs, and the answers with what they propose ----
  const asksQ = useAsks(() => id);
  const asked = $derived(asksQ.data && asksQ.data.subject_id === id ? asksQ.data : null);
  const askKey = $derived([...keys.subject.one(id), 'asks']);
  const comparable = $derived((list.data ?? []).filter((x) => x.id !== id && x.kind !== 'theme')
    .map((x) => ({ id: x.id, name: x.name || x.identifier || 'Coin', kind: x.kind })));
  const failed = (what: string, e: unknown) => (who.admin ? `Mandate did not take it: ${(e as Error).message}` : `${what} Try again in a minute.`);
  async function sendAsk(input: AskInput): Promise<boolean> {
    try {
      const r = await postAsk(id, input);
      toast(who.admin ? r.line : 'Question sent. The answer will appear on this page.');
      await qc.invalidateQueries({ queryKey: askKey });
      return true;
    } catch (e) {
      toast(failed('Your question was not sent.', e));
      return false;
    }
  }
  async function decideAsk(a: AskRow, p: AskProposal, d: 'accept' | 'deny') {
    try { const r = await decideProposal(a.id, p.seq, d); toast(who.admin ? r.line : d === 'accept' ? 'Your choice was saved.' : 'Dismissed.'); }
    catch (e) { toast(failed('Your choice was not saved.', e)); }
    finally { await qc.invalidateQueries({ queryKey: askKey }); }
  }
  /** Accepting a watch proposal adds nothing: this is your own Add to watchlist, with its Undo. */
  function watchFrom(p: AskProposal) {
    if (!p.subject_id || p.subject_id === id) { void setStatus('watchlist', 'Watch', `${name} is on the watchlist.`); return; }
    void putStatus(p.subject_id, 'watchlist').then((t) => toast(watchedWords(p.subject_name || 'It', t)), (e) => toast(failed('The coin was not added to your list.', e)));
  }

  // ---- numbering: the parts on the page, in order ----
  const sectionOrder = $derived(['overview', 'position', 'thesis', 'research', 'valuation', 'asks', ...(isStock ? ['fund', 'news'] : ['onchain']), 'recent', 'links', 'actions']
    .filter((k) => k !== 'valuation' || !!value || !!valuation)
    // The page's verbs change what Mandate does for everyone, so only an admin wallet has them.
    .filter((k) => k !== 'actions' || who.admin)
    // An admin wallet has the address and links inside Actions; everyone else gets them as their own part.
    .filter((k) => k !== 'links' || !who.admin));
  const num = (k: string) => sectionOrder.indexOf(k) + 1;
  const flags = $derived<Record<string, 'danger' | 'warn'>>(stamp === 'broken' ? { 'thesis-h': 'danger' } : stamp === 'at_risk' ? { 'thesis-h': 'warn' } : {});

  // A stage chip or a notification links here with #thesis: keep the part in view while the page settles (2 s at
  // most), until you scroll or press a key yourself.
  let jumped = '';
  $effect(() => {
    if (!s || typeof location === 'undefined' || location.hash !== '#thesis' || jumped === id) return;
    jumped = id;
    const go = () => document.getElementById('thesis')?.scrollIntoView({ block: 'start' });
    const ro = new ResizeObserver(go);
    const main = document.querySelector('main');
    if (main) ro.observe(main);
    requestAnimationFrame(go);
    const stop = () => { ro.disconnect(); for (const ev of ['wheel', 'touchstart', 'keydown']) removeEventListener(ev, stop); };
    for (const ev of ['wheel', 'touchstart', 'keydown']) addEventListener(ev, stop, { once: true, passive: true });
    const t = setTimeout(stop, 2000);
    return () => { clearTimeout(t); stop(); };
  });
  const steps = $derived.by(() => {
    const researched = (list.data ?? []).filter((x) => !who.admin || x.reports > 0).sort((a, b) => (b.best_score ?? 0) - (a.best_score ?? 0)).map((x) => ({ key: x.id, name: x.name ?? (x.identifier && !ADDRESS.test(x.identifier) ? x.identifier : null) ?? 'Coin' }));
    if (s && !researched.some((i) => i.key === s.id)) researched.unshift({ key: s.id, name });
    // A wallet in view: the stepper follows the wallet's own order (largest holding first), as the Coins list does.
    if (!who.admin && holdings?.wallet === who.view) {
      const mintOf = new Map((list.data ?? []).map((x) => [x.id, x.identifier ?? '']));
      if (s) mintOf.set(s.id, s.identifier ?? '');
      const at = (k: string) => { const i = holdings!.rows.findIndex((r) => r.mint === mintOf.get(k)); return i < 0 ? holdings!.rows.length : i; };
      researched.sort((a, b) => at(a.key) - at(b.key));
    }
    return researched;
  });
</script>

{#snippet boxAction()}{#if primary}<Button variant={primary.variant === 'primary' ? 'primary' : 'neutral'} pending={primary.pending} pendingLabel={primary.pendingLabel} onclick={primary.onclick}>{primary.label}</Button>{/if}{/snippet}

<Screen id="subject" title={short} masthead={false}>
  {#snippet header()}
    {#if s}
      <AssetHeader verdict={verdict} verdictNew={changed.includes('verdict')} price={priceNow !== null ? money(priceNow) : null} priceValue={priceNow}
        move={movePct !== null ? signedPct(movePct) : ''} moveDir={dir(movePct)} moveWord={moveKey === '7d' ? 'over 7 days' : 'over 24 hours'}>
        {#snippet head()}
          <PageHeader title={name} back={idn?.address ? { label: `The note on ${short}`, href: `/coin/${encodeURIComponent(idn.address)}` } : undefined} {meta}>
            {#snippet mark()}{#if markInput}<AssetMark input={markInput} researched={!!report} />{/if}{/snippet}
          </PageHeader>
        {/snippet}
        {#snippet box()}
          <RatingBox name={short} stampId="asset-stamp-src" thesis={{ label: thesisLabel, state: stamp }} rating={researchV?.stance ?? null} conviction={researchV?.conviction ?? null} horizon={researchV?.horizon_months ?? null}
              {fair} {relative} evidence={latest?.score_total ?? null} confidence={conf} {changed} action={who.admin && primary && (lead === 'held' || lead === 'watchlist') ? boxAction : undefined} />
        {/snippet}
      </AssetHeader>
    {:else if subj.isError}
      {#if unknown}<Banner kind="unavailable" heading="Mandate has no research on this coin yet." text="" action={{ label: 'Go to the start', onclick: () => { location.href = '/'; } }} />
      {:else}<Banner kind="unavailable" heading="Mandate could not load this coin's research." text={apiLine(`/api/subjects/${id}`, subj.error)} action={{ label: 'Retry', onclick: () => subj.refetch() }} />{/if}
    {:else}
      <Skeleton lines={3} />
    {/if}
  {/snippet}

  {#snippet decision()}
    {#if !s && subj.isPending}
      <Skeleton lines={1} height="240px" />
    {/if}
  {/snippet}

  {#snippet list()}
    {#if s}
      <SummaryBar watch="asset-head" from={{ price: 'asset-price', stamp: 'asset-stamp-src' }} name={short} price={priceNow !== null ? money(priceNow) : 'not known'} value={priceNow}
        move={movePct !== null ? signedPct(movePct) : ''} moveDir={dir(movePct)} pnl={held && pos ? signedPct(pos.pnl_pct) : null} pnlDir={dir(pos?.pnl_pct)} {stamp}>
        {#snippet action()}{#if primary}<Button size="sm" variant={primary.variant === 'primary' ? 'primary' : 'neutral'} onclick={primary.onclick}>{primary.label}</Button>{/if}{/snippet}
        {#snippet jump()}<OnThisPage screen="subject" look="button" />{/snippet}
      </SummaryBar>
      <NoteFrame>
        {#snippet rail()}<OnThisPage screen="subject" look="rail" {flags} />{/snippet}
        {#snippet body()}
          <section id="overview" aria-labelledby="overview-h" data-block="overview" {@attach rise(0)}>
            <BlockHead id="overview-h" label={`${num('overview')} · Overview`} meta={[kindWord(s.kind), idn?.chain_label || s.chain].filter(Boolean).join(' · ')} />
            <Stack>
              {#if labels.length}<LabelChips {labels} max={6} />{/if}
              {#if mk?.description}<p class="t-body">{mk.description}</p>{/if}
              {#if who.admin}<StateLead {lead} title={leadCopy.title} lines={leadCopy.lines} tone={leadCopy.tone} action={lead === 'idea' || lead === 'passed' ? primary : null} />{/if}
              <MarketFacts rows={facts.rows} missing={facts.missing} pending={market.isPending && !mk} />
              {#if mk}<p class="t-caption">{sourceLine(mk)}</p>{/if}
            </Stack>
          </section>

          <section id="position" aria-labelledby="position-h" data-block="position" {@attach rise(0)}>
            <BlockHead id="position-h" label={`${num('position')} · ${who.admin ? 'Position and price' : 'Holding and price'}`} meta={held ? 'value held and price' : ''} />
            <PositionPanel position={pos} pending={posQ.isPending} holding={holding ?? (who.view ? (holdings?.wallet === who.view ? 'This wallet does not hold this coin.' : '') : null)} bind:hot>
              {#snippet price()}
                <AssetHero market={mk} pending={market.isPending || (market.isFetching && !mk)} error={market.isError && !mk ? apiLine(`/api/subjects/${id}/market`, market.error, 'Mandate could not load the price just now. Try again in a minute.') : undefined}
                  onretry={() => market.refetch()} finding={fd} figure={false} facts={false} notes={false} {rules} {marks} bind:hot />
              {/snippet}
            </PositionPanel>
          </section>

          <section id="thesis" aria-labelledby="thesis-h" data-block="thesis" {@attach rise(0)}>
            <BlockHead id="thesis-h" label={`${num('thesis')} · Thesis`} meta={tv?.next_check_at && (who.admin || (tv.state && tv.state !== 'none')) ? `next check ${whenText(tv.next_check_at)}` : ''} />
            {#if thesisQ.isPending && !tv}<Skeleton lines={4} />
            {:else}
              <Stack>
                {#if lockOn && lock}
                  <Stack row><span class="t-label">{lock.label}</span><span class="t-secondary">{who.admin ? `version ${lock.thesis_version}` : `Updated ${dayText(lock.locked_at)}`}</span><ThesisStamp status={stamp} /></Stack>
                  <p class="t-body">{lock.headline}</p>
                  {#if lock.exit_prompt}<StateLead lead="held" title="Exit prompt" lines={[`${lock.word}. Nothing closes on its own: closing is yours to choose, in the book.`]} action={who.admin ? closeA : null} tone="danger" />{/if}
                {:else if researchV}
                  <Stack row><span class="t-label">Research thesis</span><span class="t-secondary">{who.admin ? `version ${researchV.version} · ${dayText(researchV.created_at)}` : `Updated ${dayText(researchV.created_at)}`}</span><ThesisStamp status={stamp} /></Stack>
                  <p class="t-body">{researchV.headline}</p>
                {/if}
                {#if condRows.length}<ConditionTable rows={condRows} atWord={lockOn ? 'At lock' : 'When written'} caption={`${thesisLabel} conditions`} ondrop={lockOn ? askDrop : undefined} />{/if}
                <ThesisCompare locked={lockedSide} research={researchSide} />
                {#if thesisOpen}
                  <ThesisBlock subjectId={id} name={label} />
                {:else}
                  <More label={who.admin ? 'Versions, proposals and rebuild' : 'Earlier versions of this thesis'}><ThesisBlock subjectId={id} name={label} /></More>
                {/if}
              </Stack>
            {/if}
          </section>

          <section id="report" aria-labelledby="research-h" data-block="research" {@attach rise(0)}>
            <BlockHead id="research-h" label={`${num('research')} · Research`} meta={report ? [dayText(report.created_at), analysts ? plural(analysts, 'researcher') : null, plural(rows.length, 'claim')].filter(Boolean).join(' · ') : 'not researched yet'} />
            {#if latest && !report && rep.isPending}<Skeleton lines={6} />
            {:else if rep.isError && latest}
              <Banner kind="unavailable" heading="Mandate could not load the report." text={apiLine(`/api/reports/${latest.id}`, rep.error)} action={{ label: 'Retry', onclick: () => rep.refetch() }} />
            {:else if report}
              <Stack>
                {#if report.summary}<p class="t-body">{report.summary}</p>{/if}
                {#if scenarios.length}<ScenarioFan cases={scenarios} {benchmark} horizon={out?.horizon_days ?? null} />{/if}
                {#if invalidation}
                  <p class="t-label">{who.admin ? 'Invalidation' : 'What would prove this wrong'}</p>
                  <p class="t-body" data-invalidation>{invalidation}</p>
                {/if}
                {#if rows.length}
                  <EvidenceBalance {rows}>{#snippet all()}<EvidenceList {rows} />{/snippet}</EvidenceBalance>
                {:else}<p class="t-secondary">The report cites no claims.</p>{/if}
                {#if risks.length}
                  <p class="t-label">Key risks</p>
                  <Notes items={risks.slice(0, 3)} glyph="triangle-alert" />
                  {#if risks.length > 3}<More label={`${risks.length - 3} more risks`}><Notes items={risks.slice(3)} glyph="triangle-alert" /></More>{/if}
                {/if}
                {#if unknowns.length}
                  <p class="t-label">Open questions</p>
                  <Notes items={unknowns.slice(0, 4)} glyph="circle-help" />
                  {#if unknowns.length > 4}<More label={`${unknowns.length - 4} more open questions`}><Notes items={unknowns.slice(4)} glyph="circle-help" /></More>{/if}
                {/if}
                {#if report.score_components}<More label="How the evidence strength was scored"><ScoreBreakdown parts={report.score_components!} /></More>{/if}
              </Stack>
            {:else}
              <p class="t-secondary">Not researched yet. A deep dive reads the sources, argues the case against it and writes a report{who.admin ? '; it is under Actions' : ''}.{#if !who.admin && fd?.research.running}{' '}Research on {short} has not started yet. The report will appear here.{/if}{#if !who.admin && idn?.address}{' '}<a style="color: var(--fg); text-decoration: underline; text-underline-offset: 3px;" href={`/coin/${encodeURIComponent(idn.address)}`}>Open the note on {short}</a>{/if}</p>
            {/if}
          </section>

          {#if value || valuation}
            <section id="valuation" aria-labelledby="valuation-h" data-block="valuation" {@attach rise(0)}>
              <BlockHead id="valuation-h" label={`${num('valuation')} · Valuation`} meta={fair?.value != null ? `fair value ${money(fair.value)}` : ''} />
              <Stack>
                {#if value}<ValueScale {value} />{/if}
                {#if valuation?.gap}<p class="t-body">{valuation.gap}</p>{/if}
                {#if valuation?.fair_value_basis || valuation?.market_implied}
                  <More label="How it was valued">
                    {#if valuation?.market_implied}<p class="t-secondary">{valuation.market_implied}</p>{/if}
                    {#if valuation?.fair_value_basis}<p class="t-secondary">{valuation.fair_value_basis}</p>{/if}
                  </More>
                {/if}
              </Stack>
            </section>
          {/if}

          <section id="asks" aria-labelledby="asks-h" data-block="asks" {@attach rise(0)}>
            <BlockHead id="asks-h" label={`${num('asks')} · Ask Mandate`} meta={asked?.asks.length ? `${plural(asked.asks.length, 'question')} asked, newest first` : who.admin ? 'nothing runs until you press Ask' : 'Type a question, then press Ask'} />
            <Stack>
              <AskBox quote={asked?.quote ?? null} assets={comparable} open={asked?.open ?? false} name={short} onask={sendAsk} />
              {#if asksQ.isError && !asked}
                <Banner kind="unavailable" heading="Mandate could not load the questions." text={apiLine(`/api/subjects/${id}/asks`, asksQ.error)} action={{ label: 'Retry', onclick: () => asksQ.refetch() }} />
              {/if}
              {#if asked?.asks.length}
                <Stack gap="sm" data-asked>
                  <p class="t-label">Asked</p>
                  {#each asked.asks as a (a.id)}<AskAnswer ask={a} name={short} ondecide={decideAsk} onwatch={watchFrom} />{/each}
                </Stack>
              {/if}
            </Stack>
          </section>

          {#if isStock}
            <section id="fundamentals" aria-labelledby="fund-h" data-block="fundamentals" {@attach rise(0)}>
              <BlockHead id="fund-h" label={`${num('fund')} · Fundamentals`} meta="from the nightly data snapshot" />
              <Fundamentals data={funds.data?.subject_id === id ? funds.data : null} price={priceNow} pending={funds.isPending} />
            </section>
            <section id="news" aria-labelledby="news-h" data-block="news" {@attach rise(0)}>
              <BlockHead id="news-h" label={`${num('news')} · News and filings`} meta="SEC EDGAR and FMP" />
              <CompanyBlock data={filings.data?.subject_id === id ? filings.data : null} pending={filings.isPending}
                error={filings.isError ? apiLine(`/api/subjects/${id}/filings`, filings.error) : undefined} onretry={() => filings.refetch()} />
            </section>
          {:else}
            <section id="onchain" aria-labelledby="onchain-h" data-block="onchain" {@attach rise(0)}>
              <BlockHead id="onchain-h" label={`${num('onchain')} · On-chain`} meta={mk?.dex ? `deepest pool on ${mk.dex}` : ''} />
              <OnChainPanel market={mk} checks={fd?.checks ?? null} identity={idn}>
                {#snippet checksBlock()}<ChecksBlock finding={fd} pending={finding.isPending} />{/snippet}
              </OnChainPanel>
            </section>
          {/if}

          <section id="recent" aria-labelledby="recent-h" data-block="recent" {@attach rise(0)}>
            <BlockHead id="recent-h" label={`${num('recent')} · Recent`} meta={since ? `since your last look on ${dayText(since)}` : 'newest first'} />
            <RecentTimeline items={timeline} bind:hot {since} />
          </section>

          {#if !who.admin}
          <section id="links" aria-labelledby="links-h" data-block="links" {@attach rise(0)}>
            <BlockHead id="links-h" label={`${num('links')} · Address and links`} meta="" />
            <Stack>
              {#if gaps.length && latest}<p class="t-secondary">{plural(gaps.length, 'source')} could not be read; the figures above leave {gaps.length === 1 ? 'it' : 'them'} out.</p>{/if}
              <Stack data-block="identity">
                <AssetIdentity identity={idn} pending={ident.isPending} here headingLevel={3} sourcing={false}
                  error={ident.isError ? apiLine(`/api/subjects/${id}/identity`, ident.error, "Mandate could not load the coin's address just now. Try again in a minute.") : undefined} onretry={() => ident.refetch()} />
              </Stack>
            </Stack>
          </section>
          {/if}
          {#if who.admin}
          <section id="actions" aria-labelledby="actions-h" data-block="actions" {@attach rise(0)}>
            <BlockHead id="actions-h" label={`${num('actions')} · Actions`} meta="each asks first" />
            <ActionsPanel rows={actionRows}>
              <KeepTrack subject={s} />
              <Stack>
                <p class="t-label">History</p>
                <Lifecycle status={s.status} events={events.data ?? []} created={s.created_at} />
              </Stack>
              <Stack>
                <p class="t-label">Research cost</p>
                <CostToDate cost={cost.data} fallback={fallbackCost} dives={diveList.length} {name} pending={cost.isPending} ran={!!latest || diveList.length > 0} />
                {#if diveRows.length}<More label={`${plural(diveRows.length, 'deep dive')}`}><RowList rows={diveRows} /></More>{/if}
              </Stack>
              {#if gaps.length}
                <Stack>
                  <p class="t-label">Data gaps</p>
                  <p class="t-secondary">{plural(gaps.length, 'source')} did not answer or could not be opened; the figures above leave them out.</p>
                  <More label="Show the raw messages"><Notes items={gaps} glyph="file-x" /></More>
                </Stack>
              {/if}
              <Stack data-block="identity">
                <AssetIdentity identity={idn} pending={ident.isPending} here headingLevel={3}
                  error={ident.isError ? apiLine(`/api/subjects/${id}/identity`, ident.error, "Mandate could not load the coin's address just now. Try again in a minute.") : undefined} onretry={() => ident.refetch()} />
              </Stack>
            </ActionsPanel>
          </section>
          {/if}
        {/snippet}
        {#snippet notes()}
          {#if idn}
            <Stack gap="sm" data-note="identity">
              <p class="t-label">{isStock ? 'Listing' : !who.admin ? "Coin's address" : s?.chain === 'solana' ? 'Mint address' : 'Contract'}</p>
              {#if isStock}<p class="t-data">{[idn.ticker || symbol, idn.exchange].filter(Boolean).join(' · ')}</p>
              {:else if idn.address}<p class="t-data" title={idn.address}>{idn.address.slice(0, 6)}...{idn.address.slice(-4)}</p>
              {:else if idn.coingecko_id}<p class="t-data">CoinGecko id {idn.coingecko_id}</p>{/if}
              {#if idn.chain_label}<p class="t-caption">{idn.chain_label}</p>{/if}
            </Stack>
          {/if}
          {#if held && pos}
            <Stack gap="sm" data-note="book">
              <p class="t-label">Book</p>
              {#each pos.books as b (b.portfolio_id)}<p class="t-secondary">{b.book}{b.opened_at ? `, opened ${dayText(b.opened_at)}` : ''}</p>{/each}
            </Stack>
          {/if}
          {#if tv?.next_check_at && (lockOn || researchV)}
            <Stack gap="sm" data-note="check">
              <p class="t-label">Next check</p>
              <p class="t-secondary" data-mask>{tv.checks_paused ? (who.admin ? 'Paused' : 'On hold for now') : whenText(tv.next_check_at)}</p>
            </Stack>
          {/if}
          <ThemeChips subjectId={id} />
          {#if desk.current && steps.length > 1 && (who.admin || who.view)}<AssetStepper items={steps} current={id} />{/if}
        {/snippet}
      </NoteFrame>
    {/if}
  {/snippet}
  {#snippet note()}{/snippet}
  {#snippet inspector()}{/snippet}
</Screen>

{#if s}
  <ConfirmDialog bind:open={readyOpen} key="ready-to-buy" kind="READY TO BUY" title={`Mark ${name} ready to buy?`}
    body="It moves from the watchlist to Ready to buy and stays on the price checks. No order is sent and no money moves."
    backOut="Keep it on the watchlist" confirm="Mark ready to buy" variant="primary" pendingLabel="Marking..."
    onconfirm={async () => { await putStatus(id, 'promoted'); await settle(); toast(`${name} is ready to buy.`); }} />
  <ConfirmDialog bind:open={passOpen} key="asset-pass" kind="PASS" title={`Pass on ${name}?`}
    body={`${name} leaves your action items and its research stops. Nothing is spent, and Undo puts it back.`}
    backOut="Keep it" confirm="Pass" variant="neutral" pendingLabel="Passing..."
    onconfirm={() => setStatus('vetoed', 'Pass', `Passed on ${name}.`)} />
  {#if dropping && lock}
    <ConfirmDialog bind:open={dropOpen} key="lock-drop" kind="POSITION THESIS" title={`Drop "${dropping.claim}" from ${short}'s lock?`}
      body={`It is a faulty condition: ${(dropping.faultyReason ?? 'it could never have been a fair test').replace(/\.$/, '')}. The position thesis re-locks on version ${lock.thesis_version} without it; every other condition keeps its checks so far, and the reason is kept in the thesis history. Nothing is bought or sold.`}
      backOut="Keep it" confirm="Drop it from the lock" variant="primary" pendingLabel="Re-locking..." onconfirm={confirmDrop} />
  {/if}
  {#if ask}
    <ConfirmDialog bind:open={askOpen} key={`asset-${ask}`} kind={askCopy.kind} title={askCopy.title} body={askCopy.body}
      backOut={askCopy.back} confirm={askCopy.confirm} variant={askCopy.variant} pendingLabel={askCopy.pending} onconfirm={confirmAsk} />
  {/if}
{/if}
