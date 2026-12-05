<script lang="ts">
  /*
    Settings (Home design language, 11 Oct 2026; the route moved from /tune to /settings on 18 Oct 2026; wireframe docs/design/wireframes/settings.md,
    "desk" revision). The lede (how many jobs, which AI services can take them, the budget), then the desk: pop-out
    cards that show each setting's current value with one figure, one plain line and a live illustration (the budget
    tube, the AI services orbit, what stopping does to running jobs, the instructions strata); a card opens into a
    panel that explains it in full and offers "Change it", which closes the panel and takes you to the control. The
    panels never write. Then the controls in the 8/4 split: which AI does each job (reorder by drag or the arrows,
    saved through one rung 2 dialog that names every change) in the main column; the daily budget, the kill switch
    and display in the side column. The Danger Zone closes the page on desk only. Every save shows what changed in
    its toast and offers Undo, which puts the previous value back.
  */
  import { MediaQuery } from 'svelte/reactivity';
  import { toast } from 'svelte-sonner';
  import { Screen, Inspector, Lede, BlockHead, Columns, Skeleton, Button, ConfirmDialog, CostTip, PopCard } from '#lib/components';
  import { reveal } from '#lib/motion/reveal';
  import Orbit from '#lib/components/desk/Orbit.svelte';
  import Services from '#lib/screens/money/Services.svelte';
  import BudgetTube from '#lib/screens/settings/viz/BudgetTube.svelte';
  import StopLanes from '#lib/screens/settings/viz/StopLanes.svelte';
  import VersionStrata from '#lib/screens/settings/viz/VersionStrata.svelte';
  import ShortcutsSwitch from '#lib/shell/ShortcutsSwitch.svelte';
  import { mandate } from '#lib/shell/mandate.svelte';
  import { formatUsd } from '#lib/money';
  import { api, ApiError, getPricesCurrent, postPriceUnpriced, deletePortfolio, listPortfolios, type PolicyTask, type PolicyProvider, type PromptRow, type Run } from '#lib/api';
  import { createQuery } from '@tanstack/svelte-query';
  import { apiFetch } from '#lib/api/fetch';
  import { keys } from '#lib/query/keys';
  import { useSettings, usePolicy, usePrompts, useMoneyHome, useProviders, settingOf } from '#lib/screens/settings/query';
  import PolicyEditor from '#lib/screens/settings/PolicyEditor.svelte';
  import ThemeChoice from '#lib/screens/settings/ThemeChoice.svelte';
  import Segmented from '#lib/screens/settings/controls/Segmented.svelte';
  import UsdField from '#lib/screens/settings/controls/UsdField.svelte';
  import DangerDialog from '#lib/screens/settings/DangerDialog.svelte';
  import ServiceCards from '#lib/screens/settings/sections/ServiceCards.svelte';
  import ModelCatalog from '#lib/screens/settings/sections/ModelCatalog.svelte';
  import BulkActions from '#lib/screens/settings/sections/BulkActions.svelte';
  import BudgetsPanel from '#lib/screens/settings/sections/BudgetsPanel.svelte';
  import KnobForm from '#lib/screens/settings/sections/KnobForm.svelte';
  import NotifyGrid from '#lib/screens/notifications/NotifyGrid.svelte';
  import { useNotePrefs } from '#lib/screens/notifications/query';
  import ControlsPanel from '#lib/screens/controls/ControlsPanel.svelte';
  import TeamTable from '#lib/screens/settings/sections/TeamTable.svelte';
  import GateForm from '#lib/screens/settings/sections/GateForm.svelte';
  import TradingForm from '#lib/screens/settings/sections/TradingForm.svelte';
  import Connections from '#lib/screens/settings/sections/Connections.svelte';
  import SessionRow from '#lib/screens/settings/sections/SessionRow.svelte';
  import HistoryList from '#lib/screens/settings/sections/HistoryList.svelte';
  import AppSegment from '#lib/screens/settings/segment/AppSegment.svelte';
  import MyWallets from '#lib/screens/settings/segment/MyWallets.svelte';
  import MemeSources from '#lib/screens/settings/segment/MemeSources.svelte';
  import { replaceState } from '$app/navigation';
  import { useServices, useCatalog, useResolved, useBudgets, useKnobs, useHistory, useGate, useTrading, useTeam, useConnections, useSizes } from '#lib/screens/settings/query';
  import { useSettingsWrite } from '#lib/screens/settings/write';
  import { putPolicy, putBudgets, putKnob, exportUrl, type PolicyJob } from '#lib/api/settings';
  import { service, serviceState, job, modelName, andList, share } from '#lib/screens/money/words';
  import { short } from '#lib/screens/money/days';

  const desk = new MediaQuery('(width >= 1024px)', true);
  // The segments (FRONTEND 4.4): Platform, Research and each app's own, kept in the URL hash (#meme opens the meme app's,
  // and #meme-<section> opens it at that section: #meme-limits, #meme-sources, #meme-mode, #meme-chats and the rest).
  type Seg = 'platform' | 'research' | 'meme';
  const segOf = (h: string): Seg | null => (h === '#meme' || h.startsWith('#meme-') ? 'meme' : h === '#platform' ? 'platform' : h === '#research' ? 'research' : null);
  let segment = $state<Seg>('platform');
  $effect(() => {
    const read = () => { const s = segOf(location.hash); if (s) segment = s; else if (location.hash && segment === 'meme') segment = 'platform'; };
    read();
    addEventListener('hashchange', read);
    return () => removeEventListener('hashchange', read);
  });
  function pickSegment(s: Seg) { segment = s; replaceState(`#${s}`, {}); }
  const settings = useSettings();
  const notePrefs = useNotePrefs();
  const policy = usePolicy();
  const prompts = usePrompts();
  const money = useMoneyHome();
  const providers = useProviders();
  const services = useServices();
  const catalog = useCatalog();
  const resolved = useResolved();
  const budgets = useBudgets();
  const knobs = useKnobs();
  const history = useHistory();
  const gate = useGate();
  const trading = useTrading();
  const team = useTeam();
  const connections = useConnections();
  const sizes = useSizes();
  const write = useSettingsWrite();
  const sectionOf = (id: string) => knobs.data?.sections.find((x) => x.id === id) ?? null;
  let proposal = $state<PolicyTask[] | null>(null);
  const inUse = $derived.by(() => {
    const seen: Record<string, { provider: string; model: string }> = {};
    for (const t of tasks ?? []) for (const e of t.entries) seen[`${e.provider}/${e.model}`] = { provider: e.provider, model: e.model };
    return Object.values(seen);
  });
  const newModels = $derived(catalog.data?.new ?? 0);
  const usableModels = $derived(catalog.data?.models.filter((m) => m.usable).length ?? 0);
  const recent = $derived((history.data ?? []).filter((c) => Date.now() - Date.parse(c.at) < 7 * 86_400_000).length);
  /** The page's stable anchors (plain kebab-case; the sidebar and command bar link to them). */
  // Fallback while the core predates /api/settings/prompts: the newest AI sessions and their instructions versions.
  const runs = createQuery(() => ({ queryKey: keys.run.list({ settings: true }), queryFn: () => api.get<Run[]>('/api/runs'), enabled: prompts.isError, staleTime: 60_000 }));
  const prices = createQuery(() => ({ queryKey: keys.spend.one('prices-current'), queryFn: getPricesCurrent, staleTime: 300_000, enabled: desk.current }));
  const portfolios = createQuery(() => ({ queryKey: keys.portfolio.list({ portfolios: true }), queryFn: listPortfolios, staleTime: 60_000, enabled: desk.current }));

  // Which AI does each job: the endpoint when it answers, else the saved override from the settings list.
  const override = $derived(settingOf(settings.data, 'model_policy'));
  const tasks = $derived.by<PolicyTask[] | null>(() => {
    if (policy.data) return policy.data.tasks;
    if (override && typeof override === 'object') return Object.entries(override as Record<string, { provider: string; model: string; tier?: string }[]>).map(([t, es]) => ({ task: t, entries: es.map((e) => ({ provider: e.provider, model: e.model, tier: e.tier ?? 'standard' })) }));
    return null;
  });
  const policyProviders = $derived<PolicyProvider[]>(policy.data?.providers ?? (providers.data ?? []).map((p) => ({ provider: p.provider, usable: p.usable, available: p.available, reason: p.reason ?? '', cooldown_until: p.cooldown_until, key: 'unknown' as const, last_call: null })));
  const tierShare = $derived(policy.data?.tier_share ?? { deep: 0.5, standard: 0.2, cheap: 0 });
  const budgetNow = $derived(money.data?.budget_today ?? null);
  const shareLeft = $derived(money.data && budgetNow && Number(budgetNow) > 0 ? Math.max(0, 1 - Number(money.data.spent_today) / Number(budgetNow)) : null);
  const source = $derived(policy.data?.source ?? (override ? 'settings' : 'file'));

  const working = $derived(policyProviders.filter((p) => p.usable && !serviceState(p).credit).map((p) => service(p.provider)));
  const out = $derived(policyProviders.filter((p) => serviceState(p).credit).map((p) => service(p.provider)));
  const ledeHead = $derived(tasks?.length ? `jobs share ${policyProviders.length} AI services.` : `AI services, the daily budget and how stopping works.`);
  const ledeDetail = $derived.by(() => {
    if (!providers.data && !policy.data) return '';
    const b = budgetNow ? `The daily budget is ${formatUsd(budgetNow)}.` : '';
    if (out.length && working.length) return `${andList(out)} ${out.length > 1 ? 'are' : 'is'} out of credit, so ${andList(working)} ${working.length > 1 ? 'take' : 'takes'} every job it can. ${b}`;
    if (out.length) return `Every AI service is out of credit; nothing runs until one is topped up. ${b}`;
    return `All ${working.length} AI services are working. ${b}`;
  });

  // Saves: one dialog per rung 2 change, a toast that names the change, Undo puts the previous value back.
  type Pending = { key: string; kind: string; title: string; body: string; confirm: string; pendingLabel: string; rows?: { label: string; value: string }[]; settingKey: string; value: unknown; previous: unknown; done: string; undone: string };
  let pending = $state<Pending | null>(null);
  let dialogOpen = $state(false);
  async function apply(p: Pending) {
    if (p.key === 'policy') {
      // a new policy version; Undo is a revert of exactly this change
      const r = await write.run(() => putPolicy(p.value as PolicyJob[]), p.done, p.undone);
      if (!r.ok) throw new Error(r.error);
      proposal = null;
      return;
    }
    // Every other save here goes through its validated endpoint too; Undo reverts exactly that change.
    const r = p.settingKey === 'daily_budget_usd'
      ? await write.run(() => putBudgets({ daily_usd: String(p.value) }), p.done, p.undone)
      : await write.run(() => putKnob(p.settingKey, p.value), p.done, p.undone);
    if (!r.ok) throw new ApiError(422, r.error);
  }

  function savePolicy(next: PolicyTask[], changes: string[]) {
    const value: PolicyJob[] = next.map((t) => ({ task: t.task, entries: t.entries.map((e) => ({ provider: e.provider, model: e.model, tier: e.tier, ...(e.off ? { off: true } : {}) })) }));
    const spent = money.data ? formatUsd(money.data.spent_today) : 'not known';
    pending = {
      key: 'policy', kind: 'WHICH AI DOES EACH JOB', title: changes.length === 1 ? 'Save the new order for one job?' : `Save the new order for ${changes.length} jobs?`,
      body: `${changes.join(' ')} Applies from the next AI session; ${spent} spent today stays as it is.`,
      confirm: 'Save the order', pendingLabel: 'Saving...', settingKey: 'policy', value, previous: null,
      done: `Saved. ${changes[0]}${changes.length > 1 ? ` And ${changes.length - 1} more.` : ''}`, undone: 'Undone. The previous order is back.',
    };
    dialogOpen = true;
  }

  let budgetText = $state('');
  let budgetError = $state('');
  let budgetSeeded = $state(false);
  $effect(() => { if (!budgetSeeded && budgetNow) { budgetText = formatUsd(budgetNow).replace('$', ''); budgetSeeded = true; } });
  const budgetValue = $derived.by(() => { const t = budgetText.trim().replace(/^\$/, '').replace(/[,\s]/g, ''); return /^\d+(\.\d{0,2})?$/.test(t) ? Number(t) : null; });
  const budgetChanged = $derived(budgetValue !== null && budgetNow !== null && Math.round(budgetValue * 100) !== Math.round(Number(budgetNow) * 100));
  const previewBudget = $derived(budgetValue && budgetValue >= 0.01 ? budgetValue : Number(budgetNow ?? 0));
  const previewSpent = $derived(Number(money.data?.spent_today ?? 0));
  const previewUsed = $derived(previewBudget > 0 ? Math.min(1, previewSpent / previewBudget) : 0);
  /** Which tiers would still run today at the previewed amount (worker rule: deep needs half left, standard a fifth). */
  const tierLine = $derived.by(() => {
    if (!(previewBudget > 0)) return 'nothing would run.';
    const left = 1 - previewSpent / previewBudget;
    const deepUntil = formatUsd(String(previewBudget * (1 - (tierShare.deep ?? 0.5))));
    const stdUntil = formatUsd(String(previewBudget * (1 - (tierShare.standard ?? 0.2))));
    if (left <= 0) return 'AI work would wait for 00:00 UTC.';
    if (left < (tierShare.standard ?? 0.2)) return `only cheap jobs would run; standard stopped at ${stdUntil}.`;
    if (left < (tierShare.deep ?? 0.5)) return `deep jobs would wait; standard ones run until ${stdUntil}.`;
    return `deep jobs run until ${deepUntil}, standard until ${stdUntil}.`;
  });
  function saveBudget() {
    if (budgetValue === null || budgetValue < 0.01) { budgetError = budgetValue === null ? 'Enter a figure in USD with up to two decimals.' : 'Enter an amount of at least $0.01.'; return; }
    if (!budgetNow || !money.data) return;
    const from = Number(budgetNow);
    const to = budgetValue;
    const fromS = formatUsd(budgetNow);
    const toS = formatUsd(String(to));
    const spentS = formatUsd(money.data.spent_today);
    const raise = to > from;
    const big = to > 2 * from;
    pending = {
      key: raise ? 'budget-raise' : 'budget-lower', kind: 'BUDGET',
      title: `${raise ? 'Raise' : 'Lower'} the daily budget from ${fromS} to ${toS}?`,
      body: raise
        ? `Applies from the next job. Spent today ${spentS}. The AI companies report a few minutes late, so the cap holds back new work rather than stopping a call mid-way.`
        : `Spent today ${spentS}. Jobs that need more than what is left will wait for 00:00 UTC.`,
      rows: big ? [{ label: 'Scope', value: 'Daily budget' }, { label: 'Amount', value: `${fromS} to ${toS}` }, { label: 'Spent today', value: spentS }] : undefined,
      confirm: `${raise ? 'Raise' : 'Lower'} to ${toS}`, pendingLabel: raise ? 'Raising...' : 'Lowering...',
      settingKey: 'daily_budget_usd', value: to, previous: settingOf(settings.data, 'daily_budget_usd') ?? from,
      done: `Daily budget ${raise ? 'raised' : 'lowered'} to ${toS}. It was ${fromS}.`, undone: `Undone. The daily budget is ${fromS} again.`,
    };
    dialogOpen = true;
  }

  const stopMode = $derived((settingOf(settings.data, 'running_jobs_when_stopped') as string | null) === 'finish' ? 'finish' : 'abort');
  let stopError = $state('');
  // The control's own choice follows the saved value, and goes back to it when a save does not happen (a refusal or
  // Not now at the sign-in), so the pressed button never claims a change that was not made.
  let stopChoice = $derived<'abort' | 'finish'>(stopMode);
  async function setStopMode(v: 'abort' | 'finish') {
    stopError = '';
    const prev = stopMode;
    try {
      await apply({ key: '', kind: '', title: '', body: '', confirm: '', pendingLabel: '', settingKey: 'running_jobs_when_stopped', value: v, previous: prev,
        done: v === 'finish' ? 'Stopping will now let running jobs finish.' : 'Stopping will now cancel running jobs at their next step.', undone: 'Undone. Stopping works as before.' });
    } catch (e) { stopChoice = prev; stopError = e instanceof ApiError ? (e.cancelled ? '' : `Could not save: ${e.message}. Retry`) : 'Could not save. Retry'; }
  }
  const stopPreview = $derived.by(() => {
    const r = mandate.running, q = mandate.queued;
    const jobs = (n: number) => `${n} ${n === 1 ? 'job' : 'jobs'}`;
    const now = r === 0 ? 'Nothing is running now' : `${jobs(r)} running now`;
    const queued = q ? `, and the ${jobs(q)} waiting would not start` : '';
    return stopMode === 'finish'
      ? `${now}; stopping would let ${r === 1 ? 'it' : r ? 'them' : 'anything running'} finish and be paid for${queued}.`
      : `${now}; stopping would cancel ${r === 1 ? 'it' : r ? 'them' : 'anything running'} at the next step, keeping what was spent${queued}.`;
  });
  const killButton = () => document.querySelector<HTMLElement>('[data-testid="kill-switch"]')?.click();

  // Instructions: the endpoint's rows, or the newest AI sessions grouped by version.
  type PromptGroup = { role: string; current: PromptRow; earlier: PromptRow[] };
  const promptRows = $derived.by<PromptRow[]>(() => {
    if (prompts.data) return prompts.data;
    // eslint-disable-next-line svelte/prefer-svelte-reactivity -- local to this derivation
    const m = new Map<string, PromptRow>();
    for (const r of runs.data ?? []) {
      const role = r.model?.startsWith('code:') ? 'gate' : (r.role ?? (r.prompt_version?.startsWith('scout') ? 'scout' : 'agent'));
      const k = `${role}|${r.prompt_version}`;
      const cur = m.get(k) ?? { role, version: r.prompt_version, runs: 0, first_used: r.started_at, last_used: r.started_at, failed: 0, cost_usd: '0', models: [] };
      cur.runs++; if (r.started_at < cur.first_used) cur.first_used = r.started_at; if (r.started_at > cur.last_used) cur.last_used = r.started_at;
      if (r.status === 'failed') cur.failed++; if (r.model && !cur.models!.includes(r.model)) cur.models!.push(r.model);
      m.set(k, cur);
    }
    return [...m.values()];
  });
  const promptGroups = $derived.by<PromptGroup[]>(() => {
    // eslint-disable-next-line svelte/prefer-svelte-reactivity -- local to this derivation
    const by = new Map<string, PromptRow[]>();
    for (const r of promptRows) by.set(r.role, [...(by.get(r.role) ?? []), r]);
    return [...by.entries()].map(([role, rs]) => { const s = [...rs].sort((a, b) => (a.last_used < b.last_used ? 1 : -1)); return { role, current: s[0], earlier: s.slice(1) }; })
      .sort((a, b) => (a.current.last_used < b.current.last_used ? 1 : -1));
  });
  let openRole = $state<string | null>(null);

  // The desk cards: each setting's current value at a glance; "Change it" closes the panel and goes to the control.
  let cardOpen = $state<Record<string, boolean>>({ budget: false, services: false, stop: false, prompts: false, models: false, gatecard: false, changes: false });
  function changeIt(card: string, anchor: string, focusSel?: string) {
    cardOpen[card] = false;
    requestAnimationFrame(() => {
      const el = document.getElementById(anchor);
      el?.scrollIntoView({ behavior: 'smooth', block: 'start' });
      if (focusSel) el?.querySelector<HTMLElement>(focusSel)?.focus({ preventScroll: true });
    });
  }
  const spentNow = $derived(Number(money.data?.spent_today ?? 0));
  const budgetNum = $derived(Number(budgetNow ?? 0));
  const usedNow = $derived(budgetNum > 0 ? spentNow / budgetNum : 0);
  const deepAt = $derived(budgetNum * (1 - (tierShare.deep ?? 0.5)));
  const stdAt = $derived(budgetNum * (1 - (tierShare.standard ?? 0.2)));
  const budgetLine = $derived(money.data ? `${formatUsd(money.data.spent_today)} used today (${share(usedNow)}). Deep jobs run until ${formatUsd(String(deepAt))} is spent, standard ones until ${formatUsd(String(stdAt))}.` : 'Reading the budget.');
  const svcCards = $derived(policyProviders.map((p) => ({ name: service(p.provider), ok: p.usable && !serviceState(p).credit })));
  const svcWorking = $derived(svcCards.filter((s) => s.ok).length);
  const stopLine = $derived(stopMode === 'finish' ? 'Stopping lets running jobs finish and be paid for; nothing new starts.' : 'Stopping cancels running jobs at their next step, keeping what was spent; nothing new starts.');
  const strata = $derived(promptGroups.map((g) => ({ label: job(g.role), earlier: g.earlier.length })));
  const revised = $derived(promptGroups.filter((g) => g.earlier.length > 0).length);
  const newest = $derived(promptGroups[0]?.current.last_used.slice(0, 10) ?? null);

  // Danger Zone (desk only): two irreversible acts, each behind a typed confirmation.
  let priceOpen = $state(false);
  let dropOpen = $state(false);
  let dropId = $state('');
  const dropTarget = $derived(portfolios.data?.find((p) => p.id === dropId) ?? null);
  $effect(() => { if (!dropId && portfolios.data?.length) dropId = portfolios.data.find((p) => p.open_positions === 0)?.id ?? portfolios.data[0].id; });

  // The meme app's chip reads the desk's own mode (GET /meme/api/policy/mode, the same read and key as the Mode
  // control), so it says live once the switch has gone live; until the desk answers it reads the safe word, paper.
  const memeModeQ = createQuery(() => ({ queryKey: ['app-mode', 'meme'], queryFn: () => apiFetch<{ mode: string }>('/meme/api/policy/mode'),
    refetchInterval: 15_000, enabled: segment === 'meme' }));
  const memeChip = $derived(`Meme Desk · ${memeModeQ.data?.mode === 'live' ? 'live' : 'paper'}`);
</script>

<Screen views platform id="tune" title="Settings">
  {#snippet decision()}
    <div class="stack">
      <Segmented size="md" label="Settings for" value={segment} onchange={pickSegment} options={[{ value: 'platform', label: 'Platform' }, { value: 'research', label: 'Research' }, { value: 'meme', label: 'Meme Desk' }]} />
      {#if segment === 'meme'}
        <AppSegment app="meme" chip={memeChip} extraWords={{ sources: 'turn back on keep on never switch off exempt retro switched off feeds', my_wallets: 'my wallets addresses add address label sweep remove rename' }}>
          {#snippet extra(id: string)}{#if id === 'sources'}<MemeSources />{:else if id === 'my_wallets'}<MyWallets />{/if}{/snippet}
        </AppSegment>
      {:else}
      <div class="lead">
        {#if tasks || providers.data}
          <Lede kicker="Settings" figure={tasks?.length ? tasks.length : null} head={ledeHead} detail={ledeDetail} />
        {:else}<Skeleton lines={2} />{/if}
      </div>

      <section class="desk-wrap" aria-labelledby="desk-h">
        <BlockHead id="desk-h" label="Your settings at a glance" meta="Open a card to see what it does" />
        <div class="desk">
          <PopCard id="budget" i={0} kicker="Daily budget" title="The daily budget and what it holds back" line={budgetLine} bind:open={cardOpen.budget}>
            {#snippet figure()}{budgetNow ? formatUsd(budgetNow) : 'not known'}<small class="unit">&nbsp;a day</small>{/snippet}
            {#snippet viz()}<BudgetTube used={usedNow} deep={tierShare.deep ?? 0.5} standard={tierShare.standard ?? 0.2} />{/snippet}
            {#snippet detail()}
              <p class="t-body p">We stop starting AI work once the day's spend reaches the budget. Big jobs stop earlier, so a single deep dive can never use the whole day.</p>
              <dl class="tiers">
                <div><dt>Deep jobs</dt><dd class="t-data">until {formatUsd(String(deepAt))} is spent</dd></div>
                <div><dt>Standard jobs</dt><dd class="t-data">until {formatUsd(String(stdAt))}</dd></div>
                <div><dt>Cheap jobs</dt><dd class="t-data">until {budgetNow ? formatUsd(budgetNow) : 'the budget'}</dd></div>
                <div><dt>Spent today</dt><dd class="t-data">{money.data ? formatUsd(money.data.spent_today) : 'not known'}</dd></div>
              </dl>
              <p class="t-secondary note">Resets at 00:00 UTC, the day the AI companies bill on.</p>
              <div class="panel-act"><Button variant="neutral" onclick={() => changeIt('budget', 'daily-budget', 'input')}>Change it</Button></div>
            {/snippet}
          </PopCard>
          <PopCard id="services" i={1} kicker="AI services" title="Which AI services can take jobs" line={ledeDetail || 'Reading the AI services.'} bind:open={cardOpen.services}>
            {#snippet figure()}{#if policyProviders.length}<span class:down={svcWorking === 0}>{svcWorking} of {svcCards.length}</span><small class="unit">&nbsp;working</small>{:else}n/a{/if}{/snippet}
            {#snippet viz()}<Orbit services={svcCards} running={mandate.running} />{/snippet}
            {#snippet detail()}
              {#if providers.data}<Services providers={providers.data} />{:else}<Skeleton lines={3} />{/if}
              <p class="t-secondary note">Each job tries its AIs top to bottom and skips one that is paused or out of credit. The order is yours to set.</p>
              <div class="panel-act">
                <Button variant="neutral" onclick={() => changeIt('services', 'ai-services')}>Turn one on or off</Button>
                <Button variant="link" onclick={() => changeIt('services', 'policy')}>Change the order</Button>
              </div>
            {/snippet}
          </PopCard>
          <PopCard id="stop" i={2} kicker="When you stop" title="What stopping does to running jobs" line={stopLine} bind:open={cardOpen.stop}>
            {#snippet figure()}{stopMode === 'finish' ? 'Finish' : 'Cancel'}<small class="unit">&nbsp;running jobs</small>{/snippet}
            {#snippet viz()}<StopLanes mode={stopMode} />{/snippet}
            {#snippet detail()}
              <p class="t-body p">{stopPreview}</p>
              <dl class="tiers">
                <div><dt>Cancel running jobs</dt><dd>Each job ends at its next step; what it spent so far stays spent.</dd></div>
                <div><dt>Let them finish</dt><dd>Jobs already running complete and are paid for; nothing new starts.</dd></div>
              </dl>
              <div class="panel-act"><Button variant="neutral" onclick={() => changeIt('stop', 'safety')}>Change it</Button></div>
            {/snippet}
          </PopCard>
          <PopCard id="models" i={3} kicker="Models" title="Every model the AI services offer" line={catalog.data ? `${usableModels} models are priced and ready${newModels ? `; ${newModels} new since you looked` : ''}${catalog.data.retiring_soon ? `; ${catalog.data.retiring_soon} retiring soon` : ''}.` : 'Reading the model lists.'} bind:open={cardOpen.models}>
            {#snippet figure()}{catalog.data ? usableModels : 'not known'}<small class="unit">&nbsp;ready</small>{/snippet}
            {#snippet detail()}
              <p class="t-body p">Each AI service lists its models once a day. A model needs a price before a job can use it, so the ledger never records a paid call as free.</p>
              <div class="panel-act"><Button variant="neutral" onclick={() => changeIt('models', 'models')}>See the models</Button></div>
            {/snippet}
          </PopCard>
          <PopCard id="gatecard" i={4} kicker="Safety screen" title="The quick checks every idea passes" line={gate.data ? `Version ${gate.data.thresholds.version}${gate.data.custom ? ', set by you' : ', the defaults'}: at least ${formatUsd(String(gate.data.thresholds.min_liquidity_usd))} in the trading pool.` : 'Reading the safety screen.'} bind:open={cardOpen.gatecard}>
            {#snippet figure()}{gate.data?.custom ? 'Yours' : 'Normal'}{/snippet}
            {#snippet detail()}
              <p class="t-body p">No AI looks at an idea until it passes these checks: enough liquidity in its pool, an old enough pair, spread-out holders and more. Stricter numbers mean fewer, safer ideas.</p>
              <div class="panel-act"><Button variant="neutral" onclick={() => changeIt('gatecard', 'gate')}>Change it</Button></div>
            {/snippet}
          </PopCard>
          <PopCard id="changes" i={5} kicker="History" title="Every change to these settings" line={history.data ? `${recent} ${recent === 1 ? 'change' : 'changes'} in the last 7 days; each can be reverted.` : 'Reading the history.'} bind:open={cardOpen.changes}>
            {#snippet figure()}{history.data ? recent : 'not known'}<small class="unit">&nbsp;this week</small>{/snippet}
            {#snippet detail()}
              <p class="t-body p">Who changed what, when, from what to what. Revert writes the old value back as a new change, so it can be undone too.</p>
              <div class="panel-act"><Button variant="neutral" onclick={() => changeIt('changes', 'history')}>See the history</Button></div>
            {/snippet}
          </PopCard>
          <PopCard id="prompts" i={6} span={3} kicker="Instructions" title="The instructions each AI runs with" line={promptGroups.length ? `Each AI job follows a numbered set of instructions; ${revised} of ${promptGroups.length} have been revised${newest ? `, the latest in use on ${short(newest)}` : ''}.` : 'No AI session has run yet, so no instructions version has been used.'} bind:open={cardOpen.prompts}>
            {#snippet figure()}{promptGroups.length}<small class="unit">&nbsp;AI jobs</small>{/snippet}
            {#snippet viz()}<VersionStrata rows={strata} />{/snippet}
            {#snippet detail()}
              <p class="t-secondary note top">{prompts.data ? 'Every version used, newest first.' : 'From the newest 50 AI sessions.'}</p>
              {#if promptGroups.length}
                <ul class="prompts">
                  {#each promptGroups as g (g.role)}
                    <li data-role={g.role}>
                      <div class="p-row">
                        <span class="who"><span class="name">{job(g.role)}</span><span class="t-caption muted">{(g.current.models ?? []).map(modelName).filter((m) => m !== 'not known').join(', ') || 'No AI model recorded'}</span></span>
                        <span class="cost">{#if prompts.data}<CostTip cost={{ cost_usd: g.current.cost_usd, scope: `${job(g.role)}, ${g.current.version}` }} />{:else}<span class="t-data muted">n/a</span>{/if}</span>
                        <span class="t-data meta"><span class="in-use">In use</span> <span class="ver" title={g.current.version}>{g.current.version}</span><span class="muted"> · {g.current.runs} {g.current.runs === 1 ? 'session' : 'sessions'} · last {short(g.current.last_used.slice(0, 10))}</span></span>
                      </div>
                      {#if g.earlier.length}
                        <button type="button" class="link t-caption disc" aria-expanded={openRole === g.role} onclick={() => (openRole = openRole === g.role ? null : g.role)}>{openRole === g.role ? 'Hide' : 'Show'} {g.earlier.length} earlier {g.earlier.length === 1 ? 'version' : 'versions'}</button>
                        {#if openRole === g.role}
                          <ul class="earlier">
                            {#each g.earlier as e (e.version)}<li class="t-data muted">{e.version} · {e.runs} sessions · {short(e.first_used.slice(0, 10))} to {short(e.last_used.slice(0, 10))}</li>{/each}
                          </ul>
                        {/if}
                      {/if}
                    </li>
                  {/each}
                </ul>
              {:else if prompts.isPending || runs.isPending}<Skeleton lines={3} />
              {:else}<p class="t-secondary muted note">No AI session has run yet, so no instructions version has been used.</p>{/if}
            {/snippet}
          </PopCard>
        </div>
      </section>

      <section aria-labelledby="services-h" id="ai-services" class="full">
        <BlockHead id="services-h" label="AI services" meta="switch one off and nothing is sent to it" />
        <p class="t-secondary muted intro">Turning a service off takes effect at its next request: the worker skips it in every job's list and never retries it. Keys stay secret files; this page only shows whether each key is there.</p>
        {#if services.data}
          <ServiceCards services={services.data} dailyBudget={budgetNow ? Number(budgetNow) : null} />
        {:else if services.isError}
          <p class="t-secondary muted">The AI service switches need a newer core; they appear here once it is updated.</p>
        {:else}<Skeleton lines={4} />{/if}
      </section>

      <section aria-labelledby="models-h" id="models" class="full rise" {@attach reveal(0)}>
        <BlockHead id="models-h" label="Models" meta={catalog.data ? `${catalog.data.models.length} listed` : 'the AI services\' own lists'} />
        {#if catalog.data}<ModelCatalog catalog={catalog.data} />{:else if catalog.isError}<p class="t-secondary muted">The model lists need a newer core.</p>{:else}<Skeleton lines={4} />{/if}
      </section>

      <Columns>
        {#snippet main()}
          <section aria-labelledby="policy-h" id="policy" class="rise" {@attach reveal(0)}>
            <BlockHead id="policy-h" label="Which AI does each job" meta={source === 'database' ? `version ${policy.data?.version?.id ?? ''}, saved in Settings` : source === 'settings' ? 'your saved order' : 'the worker\'s policy file'} />
            <p class="t-secondary muted intro">One model from each AI service per job, tried top to bottom; an AI that is paused, at its own cap or out of credit is skipped, and a deep or standard tier needs enough of today's budget left. Drag a row, or use its arrows; a row's switch keeps that service out of the job. After the list, <a class="u" href="#research">Move to another AI service when one reaches its cap</a> tries the services the list does not name.</p>
            {#if tasks && tasks.length}
              <PolicyEditor {tasks} providers={policyProviders} {shareLeft} {tierShare} onsave={savePolicy} catalog={catalog.data?.models ?? []}
                taskInfo={catalog.data?.tasks ?? []} resolved={resolved.data?.jobs ?? []} {proposal} sizes={sizes.data ?? []} />
              {#if catalog.data}
                <h3 class="t-label subhead">Change many jobs at once</h3>
                <BulkActions catalog={catalog.data.models} {inUse} onload={(p) => { proposal = p; document.getElementById('policy')?.scrollIntoView({ behavior: 'smooth', block: 'start' }); }} />
              {/if}
            {:else if policy.isPending && settings.isPending}
              <Skeleton lines={5} />
            {:else}
              <div class="missing" data-policy-missing>
                <p class="t-body">The worker is running on its own policy file, which this version of the API does not serve.</p>
                <p class="t-secondary muted">It shows here, ready to reorder, once the core is updated; saving an order here then overrides the file. Until then each job keeps the order in that file.</p>
              </div>
            {/if}
          </section>
        {/snippet}
        {#snippet side()}
          <section aria-labelledby="budget-h" id="daily-budget" class="rise" {@attach reveal(1)}>
            <BlockHead id="budget-h" label="Daily budget" meta="UTC day" />
            {#if money.data}
              <div class="budget">
                <UsdField label="Spend at most" bind:value={budgetText} bind:error={budgetError} description="Resets 00:00 UTC daily. AI work waits once it is spent." />
                <div class="preview" data-preview="budget" aria-live="polite">
                  <p class="t-label muted">{budgetChanged ? 'Preview at the new amount' : 'Today'}</p>
                  <div role="img" aria-label={`${formatUsd(money.data.spent_today)} of ${formatUsd(String(previewBudget))} used`}>
                    <BudgetTube used={previewUsed} deep={tierShare.deep ?? 0.5} standard={tierShare.standard ?? 0.2} />
                  </div>
                  <p class="t-secondary">Spent <CostTip cost={{ cost_usd: money.data.spent_today, scope: 'UTC day today' }} type="t-body" /> of {formatUsd(String(previewBudget))}; {tierLine}</p>
                </div>
                <div class="actions">
                  <Button variant="neutral" unavailable={!budgetChanged ? 'Change the amount to save it.' : undefined} onclick={saveBudget}>Save budget</Button>
                  {#if budgetChanged}<Button variant="link" onclick={() => { budgetText = formatUsd(budgetNow).replace('$', ''); budgetError = ''; }}>Reset</Button>{/if}
                </div>
              </div>
            {:else}<Skeleton lines={3} />{/if}
          </section>

          <section aria-labelledby="ctl-h" id="controls" class="rise" {@attach reveal(2)}>
            <BlockHead id="ctl-h" label="Pause controls" meta="running work finishes" />
            <ControlsPanel compact />
          </section>

          <section aria-labelledby="stop-h" id="safety" class="rise" {@attach reveal(2)}>
            <BlockHead id="stop-h" label="Kill switch" meta={mandate.state === 'paused' ? 'stopped' : 'running'} />
            <div class="stopblock">
              <p class="t-body">{mandate.sentence()}</p>
              <div>
                {#if mandate.paused}
                  <Button variant="primary" allowWhilePaused onclick={killButton}>Resume</Button>
                {:else}
                  <Button variant="destructive" unavailable={mandate.state === 'unknown' ? 'Cannot reach Mandate' : undefined} onclick={killButton}>Stop everything</Button>
                {/if}
              </div>
              <span class="t-label muted" id="stopmode-l">When you stop</span>
              <Segmented label="When you stop" bind:value={stopChoice} options={[{ value: 'abort', label: 'Cancel running jobs' }, { value: 'finish', label: 'Let them finish' }]} onchange={(v) => setStopMode(v as 'abort' | 'finish')} />
              <p class="t-secondary muted" data-preview="stop" aria-live="polite">{stopPreview}</p>
              {#if stopError}<p class="t-caption err" role="status">{stopError}</p>{/if}
            </div>
          </section>

          <section aria-labelledby="display-h" id="display" class="rise" {@attach reveal(3)}>
            <BlockHead id="display-h" label="Display" meta="this browser" />
            <div class="display">
              <ThemeChoice />
              <div class="sw"><ShortcutsSwitch /><p class="t-secondary muted">G then a letter moves between screens; J and K move through lists. Ctrl or Cmd K always works.</p></div>
            </div>
          </section>
        {/snippet}
      </Columns>

      <section aria-labelledby="budgets-h" id="budgets" class="full rise" {@attach reveal(0)}>
        <BlockHead id="budgets-h" label="Budgets" meta="beside the daily budget above" />
        {#if budgets.data}<BudgetsPanel budgets={budgets.data.budgets} spend={budgets.data.spend} />{:else if budgets.isError}<p class="t-secondary muted">The budgets need a newer core.</p>{:else}<Skeleton lines={3} />{/if}
      </section>

      {#snippet knobSection(id: string, label: string, meta: string, skip: string[] = [], anchor: string = id)}
        {@const sec = sectionOf(id)}
        <section aria-labelledby={`${id}-h`} id={anchor} class="full rise" {@attach reveal(0)}>
          <BlockHead id={`${id}-h`} {label} {meta} />
          {#if sec}<KnobForm section={sec} {skip} />{:else if knobs.isError}<p class="t-secondary muted">These settings need a newer core.</p>{:else}<Skeleton lines={3} />{/if}
          {#if id === 'research'}
            <h3 class="t-label subhead" id="research-team">The research team</h3>
            {#if team.data}<TeamTable team={team.data} />{:else}<Skeleton lines={3} />{/if}
          {/if}
        </section>
      {/snippet}

      {@render knobSection('research', 'Research behaviour', 'each AI session and each case', ['research_team', 'research_roles'])}
      {@render knobSection('discovery', 'Finding coins', 'the feeds and how often they look', [], 'feeds')}

      <section aria-labelledby="gate-h" id="gate" class="full rise" {@attach reveal(0)}>
        <BlockHead id="gate-h" label="Safety screen" meta="checks before any AI looks" />
        {#if gate.data}<GateForm gate={gate.data} />{:else if gate.isError}<p class="t-secondary muted">The safety screen needs a newer core.</p>{:else}<Skeleton lines={3} />{/if}
      </section>

      {@render knobSection('deciding', 'Waiting on you', 'what reaches the decision queue', [], 'waiting-on-you')}

      <section aria-labelledby="trading-h" id="trading" class="full rise" {@attach reveal(0)}>
        <BlockHead id="trading-h" label="Paper trading" meta="no real money moves" />
        {#if trading.data}<TradingForm trading={trading.data} />{:else if trading.isError}<p class="t-secondary muted">The trading rules need a newer core.</p>{:else}<Skeleton lines={3} />{/if}
      </section>

      {@render knobSection('portfolio', 'Portfolio and watchlist', 'prices and dead coins')}
      {@render knobSection('asks', 'Asking about an asset', 'questions on an asset\'s page; off until you switch it on')}
      {@render knobSection('rhythm', 'Time and schedules', 'your time zone and the nightly jobs', [], 'schedules')}
      <!-- Alerts (15 Oct 2026): where alerts go and the quiet hours stay settings; which kinds reach you is the Notify me
           grid, one row per notification kind with In app and Later channels (it keeps alert_events in step). -->
      <section aria-labelledby="alerts-h" id="alerts" class="full rise" {@attach reveal(0)}>
        <BlockHead id="alerts-h" label="Alerts" meta="where they go, when, and what notifies you" />
        {#if sectionOf('alerts')}<KnobForm section={sectionOf('alerts')!} skip={['alert_events']} />{:else if knobs.isError}<p class="t-secondary muted">These settings need a newer core.</p>{:else}<Skeleton lines={3} />{/if}
        <h3 class="t-label subhead" id="notify-me">Notify me</h3>
        {#if notePrefs.data}<NotifyGrid prefs={notePrefs.data} />{:else if notePrefs.isError}<p class="t-secondary muted">Notify me needs a newer core.</p>{:else}<Skeleton lines={4} />{/if}
      </section>
      {@render knobSection('money', 'Money checks', 'our figures against the services\'', [], 'money-checks')}

      <section aria-labelledby="connections-h" id="connections" class="full rise" {@attach reveal(0)}>
        <BlockHead id="connections-h" label="Connections" meta="status only, never a key" />
        <SessionRow />
        {#if connections.data}<Connections connections={connections.data.connections} backupNote={connections.data.backup_note} exportHref={exportUrl} />{:else if connections.isError}<p class="t-secondary muted">Connections need a newer core.</p>{:else}<Skeleton lines={3} />{/if}
      </section>

      {@render knobSection('housekeeping', 'Housekeeping', 'what is kept and for how long', ['running_jobs_when_stopped'])}
      {@render knobSection('console', 'This console', 'how the pages open and move')}

      <section aria-labelledby="history-h" id="history" class="full rise" {@attach reveal(0)}>
        <BlockHead id="history-h" label="History" meta="newest first, each with Revert" />
        {#if history.data}<HistoryList changes={history.data} />{:else if history.isError}<p class="t-secondary muted">The history needs a newer core.</p>{:else}<Skeleton lines={3} />{/if}
      </section>
      {/if}
    </div>
  {/snippet}
  {#snippet note()}{/snippet}
  {#snippet list()}
      {#if segment === 'meme'}{:else if desk.current}
        <section class="danger rise" aria-labelledby="danger-h" id="danger" {@attach reveal(0)}>
          <h2 class="t-label danger-h" id="danger-h">Danger Zone</h2>
          <div class="d-row">
            <p class="t-body">Price every AI call that has no price yet with the price list {prices.data?.version ?? 'in force'}. Their costs join the totals and cannot be repriced later.</p>
            <Button variant="destructive" unavailable={!prices.data ? 'The price list is not answering.' : undefined} onclick={() => (priceOpen = true)}>Price them now</Button>
          </div>
          <div class="d-row">
            <div class="d-text">
              <p class="t-body">Delete a tracked portfolio and its whole log.</p>
              {#if portfolios.data?.length}
                <label class="sr-only" for="drop-sel">Portfolio to delete</label>
                <select id="drop-sel" class="sel" bind:value={dropId}>
                  {#each portfolios.data as p (p.id)}<option value={p.id}>{p.name}{p.open_positions ? ` (${p.open_positions} open)` : ''}</option>{/each}
                </select>
              {:else}
                <p class="t-secondary muted">No portfolio is tracked.</p>
              {/if}
            </div>
            <Button variant="destructive" unavailable={!dropTarget ? 'No portfolio to delete.' : dropTarget.open_positions > 0 ? 'Delete is unavailable while it holds open positions. Sell them first.' : undefined} onclick={() => (dropOpen = true)}>Delete portfolio</Button>
          </div>
        </section>
      {:else}
        <p class="t-secondary muted hand-note">The Danger Zone is on the desk layout only, so an irreversible act never sits under a thumb.</p>
      {/if}
  {/snippet}
  {#snippet inspector()}<Inspector open={false} kind="Change" />{/snippet}
</Screen>

{#if pending}
  <ConfirmDialog bind:open={dialogOpen} key={pending.key} kind={pending.kind} title={pending.title} body={pending.body} rows={pending.rows ?? []} confirm={pending.confirm}
    variant="neutral" pendingLabel={pending.pendingLabel} onconfirm={() => apply(pending!)} />
{/if}
<DangerDialog bind:open={priceOpen} key="price-unpriced" title="Price every call with no price yet?" token={prices.data?.version ?? 'not known'}
  body={`Every call without a price gets list ${prices.data?.version ?? 'not known'} stamped on it; calls the list covers gain a cost and join today's and past totals, including ${money.data ? formatUsd(money.data.spent_today) : 'not known'} spent today. This cannot be undone.`}
  confirm="Price them now" pendingLabel="Pricing..." onconfirm={async () => { const r = await postPriceUnpriced(); toast(`Priced ${r.priced} of ${r.visited} calls with list ${r.version}.`); }} />
<DangerDialog bind:open={dropOpen} key="delete-portfolio" title={`Delete the ${dropTarget?.name ?? 'not known'} portfolio?`} token={dropTarget?.name ?? 'not known'} loose
  body="Removes the portfolio, its position log and its value history from the console. No AI spend is touched ($0.000 at stake). This cannot be undone."
  confirm="Delete portfolio" pendingLabel="Deleting..." onconfirm={async () => { await deletePortfolio(dropId); toast(`Deleted the ${dropTarget?.name ?? ''} portfolio.`); portfolios.refetch(); }} />

<style>
  .stack { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-12); }
  .lead { display: grid; }
  .muted { color: var(--fg-muted); }
  .intro { margin: var(--size-3) 0 0; max-width: 72ch; }
  .intro .u { color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; }
  .note { margin: var(--size-3) 0 0; color: var(--fg-muted); max-width: 64ch; }
  .note.top { margin: 0 0 var(--size-2); }
  .p { margin: 0 0 var(--size-4); max-width: 60ch; }
  .missing { display: grid; gap: var(--size-1); margin-top: var(--size-4); padding: var(--size-4) var(--size-5); border-left: 2px solid var(--fg); max-width: 72ch; }
  .missing p { margin: 0; }

  /* The desk: three cards on a desk with the instructions spread across the row, two on a tablet, one in the hand. */
  .desk { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-5); margin-top: var(--size-4); }
  @media (width < 1024px) { .desk { grid-template-columns: repeat(2, minmax(0, 1fr)); } .desk :global(.cell) { grid-column: auto; } .desk :global(.cell[data-span="3"]) { grid-column: 1 / -1; } }
  @media (width < 640px) { .desk { grid-template-columns: minmax(0, 1fr); } }
  .unit { margin-left: 0.25em; font-size: var(--text-h2); letter-spacing: 0; color: var(--fg-muted); font-weight: 400; }
  .down { color: var(--fg-danger); }
  .tiers { display: grid; margin: 0; border-top: 1px solid var(--border-subtle); }
  .tiers div { display: grid; grid-template-columns: minmax(0, 200px) minmax(0, 1fr); gap: var(--size-4); padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  .tiers dt { font-weight: 500; }
  .tiers dd { margin: 0; color: var(--fg-muted); }
  .panel-act { margin-top: var(--size-4); display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-3); }
  .full { display: grid; min-width: 0; scroll-margin-top: var(--size-8); }
  .subhead { margin: var(--size-6) 0 0; color: var(--fg-muted); }

  /* The instructions list inside its panel: name and models, the cost, then the version on its own line. */
  .prompts { margin: 0; padding: 0; list-style: none; border-top: 1px solid var(--border-subtle); }
  .prompts > li { padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  .p-row { display: grid; grid-template-columns: minmax(0, 1fr) auto; column-gap: var(--size-4); row-gap: 2px; align-items: center; }
  .who { display: grid; min-width: 0; }
  .name { font-weight: 500; }
  .who .t-caption { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .cost { justify-self: end; }
  .meta { grid-column: 1 / -1; display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 4px; min-width: 0; white-space: nowrap; }
  .ver { max-width: 100%; overflow: hidden; text-overflow: ellipsis; }
  .in-use { font-family: var(--font-sans); font-size: var(--text-label); color: var(--fg-success); }
  .disc { margin-top: var(--size-1); background: none; border: 0; padding: 0; color: var(--fg-muted); cursor: pointer; }
  .earlier { margin: var(--size-1) 0 0; padding: 0 0 0 var(--size-4); list-style: none; display: grid; gap: 2px; }

  .budget, .stopblock { display: grid; gap: var(--size-3); padding-top: var(--size-3); justify-items: start; }
  .budget p, .stopblock p { margin: 0; }
  .preview { display: grid; gap: var(--size-2); width: 100%; padding: var(--size-3); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); }
  .preview p { margin: 0; }
  .actions { display: flex; align-items: center; gap: var(--size-3); }
  .err { color: var(--fg-danger); }
  .display { display: grid; gap: var(--size-5); padding-top: var(--size-3); }
  .sw { display: grid; gap: var(--size-1); }
  .sw p { margin: 0; }
  .hand-note { margin: 0; }
  .danger { display: grid; padding-top: var(--size-3); border-top: 2px solid var(--solid-danger); }
  .danger-h { margin: 0 0 var(--size-2); color: var(--fg-danger); }
  .d-row { display: flex; align-items: center; justify-content: space-between; gap: var(--size-6); min-height: 56px; padding-block: var(--size-2); border-bottom: 1px solid var(--border-subtle); }
  .d-row p { margin: 0; max-width: 72ch; }
  .d-text { display: flex; align-items: center; flex-wrap: wrap; gap: var(--size-2) var(--size-3); }
  .sel { height: var(--size-8); padding: 0 var(--size-2); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg); font: inherit; cursor: pointer; }

  /* The control sections rise into place as they scroll in, like the cards above them. */
  @media (prefers-reduced-motion: no-preference) {
    .rise:global([data-reveal="wait"]) { opacity: 0; }
    .rise:global([data-reveal="in"]) { animation: settings-rise 560ms calc(var(--i, 0) * 70ms) var(--ease-studio) both; }
  }
  @keyframes -global-settings-rise { from { opacity: 0; transform: perspective(1200px) translateY(28px) rotateX(6deg); } }
</style>
