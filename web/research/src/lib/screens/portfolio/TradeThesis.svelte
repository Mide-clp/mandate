<!--
  TradeThesis: the position's locked trade thesis, in the file's Thesis tab (operator, 15 Oct 2026: one locked thesis
  per trade, "prompt me to close, don't close yourself"). Reads GET /api/portfolio/positions/{subject}/trade-thesis.
  Leads with "Trade thesis, locked [date]": its state as a chip, the version, scope and stance it froze, the claim,
  then each locked condition with its live state (holding, tripping, broken after two failed checks in a row, cannot
  check, not checked yet). A broken trade shows the exit prompt: which condition failed, Close position (the book's
  own close flow, prefilled with the whole quantity at the price now; the operator confirms there) and, to keep the
  trade, a dismissal that needs a reason. A newer version is compared with the lock: one that only adds or tightens
  conditions is offered as Proposed stricter conditions (accepting re-locks with the union); anything else is shown
  for information, with Re-lock with this thesis behind a required reason. The research view follows when it is
  another version. With nothing locked: "No thesis locked", and Lock this thesis when one exists.
  Each locked condition shows what it compared (operator, 18 Oct 2026: "for when thesis breaks, we don't see the data
  compared"): what it measures, the rule, the latest reading and when, the reading at lock, the gap and the streak
  (Figures); the exit prompt says the figures that broke the trade. A faulty condition (migration 0046) shows
  "Faulty condition, not counted" with why and its figures, and Drop it from the lock, which asks first and re-locks
  on the same thesis without it, the reason kept.
  Props: pid, h (the holding), onclose(qty, price) (opens the close flow).
  Hooks: [data-trade-thesis][data-lock-state], [data-lock-cond={id}][data-state], [data-exit-prompt],
  [data-close-position], [data-dismiss-exit], [data-lock-proposal={verdict}], [data-lock-accept], [data-relock],
  [data-research-view], [data-lock-now], [data-lock-history], [data-drop-cond={id}], [data-exit-figures].
-->
<script lang="ts">
  import { toast } from 'svelte-sonner';
  import Button from '#lib/components/Button.svelte';
  import Chip from '#lib/components/Chip.svelte';
  import Glyph from '#lib/components/Glyph.svelte';
  import Skeleton from '#lib/components/Skeleton.svelte';
  import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
  import Figures from '#lib/components/thesis/Figures.svelte';
  import type { PortfolioHolding } from '#lib/api';
  import { useTradeThesis, useLockWrites } from './query';
  import { lockDay, lockSummary, valueWord, LOCK_TONE, type LockPredicate } from './trade';

  let { pid, h, onclose }: { pid: string; h: PortfolioHolding; onclose?: (qty: number, price: number | null) => void } = $props();
  const id = $props.id();
  const q = useTradeThesis(() => pid, () => h.subject_id);
  const writes = useLockWrites();
  const v = $derived(q.data && q.data.subject_id === h.subject_id ? q.data : null);
  const lock = $derived(v?.lock ?? null);
  const prop = $derived(v?.proposal ?? null);

  const SEV: Record<string, string> = { fatal: 'Fatal', structural: 'Structural', watch: 'Watch' };
  const seen = (p: LockPredicate) => (p.reading ? '' : p.last_value ? ` (seen: ${valueWord(p.last_value, p.unit)})` : '');
  // the faulty condition the operator is dropping from the lock
  let dropping = $state<LockPredicate | null>(null);

  // Dismiss the exit prompt: a reason is required.
  let dismissing = $state(false);
  let reason = $state('');
  let dismissErr = $state('');
  async function dismiss() {
    if (!lock) return;
    if (!reason.trim()) { dismissErr = 'Say why you keep the trade, in a few words.'; return; }
    dismissErr = '';
    try { await writes.dismiss.mutateAsync({ lockId: lock.id, reason: reason.trim() }); dismissing = false; reason = ''; toast(`The exit prompt for ${h.ticker} is dismissed; a condition that breaks later prompts again.`); }
    catch (e) { dismissErr = `Could not dismiss it: ${(e as Error).message}.`; }
  }

  // Re-lock with a looser version: on purpose, with a reason.
  let relocking = $state(false);
  let why = $state('');
  let relockErr = $state('');
  async function relock() {
    if (!lock || !prop) return;
    if (!why.trim()) { relockErr = 'Say why the trade should be judged on this version instead.'; return; }
    relockErr = '';
    try { await writes.relock.mutateAsync({ lockId: lock.id, thesisId: prop.thesis_id, reason: why.trim() }); relocking = false; why = ''; toast(`${h.ticker}'s trade is re-locked on version ${prop.version}; the reason is kept in its history.`); }
    catch (e) { relockErr = `Could not re-lock: ${(e as Error).message}.`; }
  }

  // Accept stricter conditions, or lock a thesis when nothing is locked: each asks first.
  let ask = $state<'tighten' | 'lock' | 'drop' | null>(null);
  let askOpen = $state(false);
  const askCopy = $derived.by(() => {
    if (ask === 'tighten' && lock && prop) return {
      key: 'lock-tighten', kind: 'TRADE THESIS', title: `Re-lock ${h.ticker} with the stricter conditions?`,
      body: `The trade keeps every condition it locked on ${lockDay(lock.locked_at)} and adds or tightens what version ${prop.version} asks. Conditions that did not change keep their checks so far. Nothing is bought or sold.`,
      confirm: 'Accept and re-lock', pending: 'Re-locking...',
    };
    if (ask === 'drop' && lock && dropping) return {
      key: 'lock-drop', kind: 'TRADE THESIS', title: `Drop "${dropping.name ?? dropping.predicate_id}" from ${h.ticker}'s lock?`,
      body: `It is a faulty condition: ${(dropping.faulty_reason ?? '').replace(/\.$/, '')}. The trade re-locks on version ${lock.thesis_version} without it; every other condition keeps its checks so far, and the reason is kept in the thesis history. Nothing is bought or sold.`,
      confirm: 'Drop it from the lock', pending: 'Re-locking...',
    };
    if (ask === 'lock' && v?.can_lock) return {
      key: 'lock-now', kind: 'TRADE THESIS', title: `Lock version ${v.can_lock.version} as ${h.ticker}'s trade thesis?`,
      body: 'Its conditions are frozen for this trade and checked every night; a fatal one failing on two checks in a row prompts you to close. Nothing is bought or sold.',
      confirm: 'Lock this thesis', pending: 'Locking...',
    };
    return null;
  });
  async function confirmAsk() {
    if (ask === 'tighten' && lock && prop) { await writes.tighten.mutateAsync({ lockId: lock.id, thesisId: prop.thesis_id }); toast(`${h.ticker}'s trade is re-locked with the stricter conditions.`); }
    else if (ask === 'drop' && lock && dropping) { const d = dropping; await writes.drop.mutateAsync({ lockId: lock.id, predicateId: d.predicate_id }); dropping = null; toast(`${h.ticker}'s trade is re-locked without the faulty condition "${d.name ?? d.predicate_id}".`); }
    else if (ask === 'lock' && v?.can_lock) { await writes.lockNow.mutateAsync({ pid, subject: h.subject_id, thesisId: v.can_lock.thesis_id }); toast(`Locked version ${v.can_lock.version} as ${h.ticker}'s trade thesis.`); }
  }
  let historyOpen = $state(false);
</script>

<section class="trade" data-trade-thesis={h.ticker} data-lock-state={lock?.state ?? 'none'} aria-labelledby={`${id}-h`}>
  {#if q.isPending}
    <h3 id={`${id}-h`} class="t-label sub">Trade thesis</h3>
    <Skeleton lines={2} />
  {:else if q.isError && !v}
    <h3 id={`${id}-h`} class="t-label sub">Trade thesis</h3>
    <p class="t-secondary muted" role="status">The trade thesis did not load: {(q.error as Error)?.message ?? 'no response'}.</p>
    <div><Button variant="neutral" size="sm" glyph="rotate-cw" onclick={() => q.refetch()}>Retry</Button></div>
  {:else if lock}
    <h3 id={`${id}-h`} class="t-label sub lockk"><Glyph name="lock" />{lock.label}</h3>
    <p class="head"><Chip tone={LOCK_TONE[lock.state]}>{lock.word}</Chip><span class="t-secondary muted">{lockSummary(lock)}</span></p>
    <p class="claim" data-trade-claim>{lock.headline}</p>

    {#if lock.state === 'broken'}
      <div class="exit" data-exit-prompt={lock.exit_prompt ? 'open' : 'dismissed'}>
        <p class="exit-line"><Glyph name="octagon-alert" /><span>The trade thesis broke: {lock.broken.map((p) => `${p.claim.replace(/\.$/, '')}${seen(p)}`).join('; ')}, on two checks in a row. Broken means exit; nothing closes on its own.</span></p>
        {#each lock.broken.filter((p) => p.reading) as p (p.predicate_id)}
          <p class="exit-fig" data-exit-figures={p.predicate_id}>{p.reading?.words.line}</p>
        {/each}
        <div class="acts">
          <Button variant="destructive-solid" size="md" glyph="x" data-close-position onclick={() => onclose?.(v?.close?.qty ?? h.qty, v?.close?.price ?? h.current_price)}>Close position</Button>
          {#if lock.exit_prompt && !dismissing}
            <Button variant="link" size="sm" data-dismiss-exit onclick={() => (dismissing = true)}>Keep the trade open</Button>
          {/if}
        </div>
        {#if dismissing}
          <div class="form">
            <label class="t-label muted" for={`${id}-why`}>Why keep {h.ticker} open?</label>
            <input id={`${id}-why`} class="inp" type="text" maxlength="400" autocomplete="off" placeholder="A reason, in a few words" bind:value={reason}
              aria-invalid={dismissErr ? 'true' : undefined} aria-describedby={`${id}-why-e`} />
            <p class="t-caption err" id={`${id}-why-e`} role="alert">{dismissErr}</p>
            <div class="acts">
              <Button variant="neutral" size="sm" pending={writes.dismiss.isPending} pendingLabel="Dismissing..." data-dismiss-confirm onclick={dismiss}>Dismiss the prompt</Button>
              <Button variant="link" size="sm" onclick={() => { dismissing = false; dismissErr = ''; }}>Cancel</Button>
            </div>
          </div>
        {/if}
        {#if !lock.exit_prompt && lock.exit_dismiss_reason}
          <p class="t-secondary muted" data-exit-dismissed>Prompt dismissed {lockDay(lock.exit_dismissed_at)}: {lock.exit_dismiss_reason}</p>
        {/if}
      </div>
    {/if}

    <h4 class="t-label sub">The locked conditions</h4>
    <ul class="conds">
      {#each lock.conditions as p (p.predicate_id)}
        <li data-lock-cond={p.predicate_id} data-state={p.state}>
          <span class="claim-s">{p.claim}</span>
          <span class="t-label cw"><span class="sev">{SEV[p.severity] ?? p.severity}</span> · <span class="st">{p.state_line}</span></span>
          {#if p.reading}<Figures reading={p.reading} faulty={p.faulty_reason} />{/if}
          {#if p.state === 'faulty'}
            <div class="acts"><Button variant="neutral" size="sm" glyph="x" data-drop-cond={p.predicate_id} pending={writes.drop.isPending && dropping?.predicate_id === p.predicate_id}
              pendingLabel="Re-locking..." onclick={() => { dropping = p; ask = 'drop'; askOpen = true; }}>Drop it from the lock</Button></div>
          {/if}
        </li>
      {/each}
    </ul>
    <p class="t-caption muted">A fatal condition breaks the trade after two failed checks in a row; a structural or watch one only informs. A faulty one never counts. New research never replaces these on its own.</p>

    {#if prop}
      <div class="prop" data-lock-proposal={prop.compare.verdict}>
        <p class="t-label kick">{prop.label}</p>
        <p class="t-secondary">Version {prop.version} ({prop.scope === 'book' ? "the book's" : 'the research'}, {prop.stance}), written {lockDay(prop.created_at)}: {prop.headline}</p>
        <ul class="t-secondary list">
          {#if prop.compare.added.length}<li>Adds: {prop.compare.added.join('; ')}</li>{/if}
          {#if prop.compare.tightened.length}<li>Tightens: {prop.compare.tightened.join('; ')}</li>{/if}
          {#if prop.compare.dropped.length}<li>Drops: {prop.compare.dropped.join('; ')}</li>{/if}
          {#if prop.compare.loosened.length}<li>Loosens: {prop.compare.loosened.join('; ')}</li>{/if}
        </ul>
        {#if prop.can_accept}
          <div class="acts"><Button variant="primary" size="sm" glyph="lock" data-lock-accept pending={writes.tighten.isPending} pendingLabel="Re-locking..." onclick={() => { ask = 'tighten'; askOpen = true; }}>Accept and re-lock</Button></div>
        {:else if !relocking}
          <div class="acts"><Button variant="link" size="sm" data-relock onclick={() => (relocking = true)}>Re-lock with this thesis</Button></div>
        {:else}
          <div class="form">
            <label class="t-label muted" for={`${id}-relock`}>Why judge the trade on version {prop.version} instead?</label>
            <input id={`${id}-relock`} class="inp" type="text" maxlength="400" autocomplete="off" placeholder="A reason, kept in the thesis history" bind:value={why}
              aria-invalid={relockErr ? 'true' : undefined} aria-describedby={`${id}-relock-e`} />
            <p class="t-caption err" id={`${id}-relock-e`} role="alert">{relockErr}</p>
            <div class="acts">
              <Button variant="neutral" size="sm" glyph="lock" pending={writes.relock.isPending} pendingLabel="Re-locking..." data-relock-confirm onclick={relock}>Re-lock with version {prop.version}</Button>
              <Button variant="link" size="sm" onclick={() => { relocking = false; relockErr = ''; }}>Cancel</Button>
            </div>
          </div>
        {/if}
      </div>
    {/if}

    {#if v?.research}
      <p class="t-secondary muted" data-research-view><b class="rv">Research view:</b> version {v.research.version}, {v.research.stance}, written {lockDay(v.research.created_at)}. {v.research.headline}</p>
    {/if}
    {#if v?.history.length}
      <button type="button" class="u t-secondary" aria-expanded={historyOpen} data-lock-history onclick={() => (historyOpen = !historyOpen)}>{historyOpen ? 'Hide' : 'Show'} earlier locks ({v.history.length})</button>
      {#if historyOpen}
        <ol class="hist">
          {#each v.history as l (l.id)}
            <li class="t-secondary"><b>v{l.thesis_version}</b>, locked {lockDay(l.locked_at)}{l.released_at ? `, released ${lockDay(l.released_at)} (${l.release_reason})` : ''}{l.relock_reason ? `: ${l.relock_reason}` : ''}</li>
          {/each}
        </ol>
      {/if}
    {/if}
  {:else}
    <h3 id={`${id}-h`} class="t-label sub lockk"><Glyph name="lock-open" />Trade thesis</h3>
    <p class="none" data-no-lock>{v?.none ?? 'No thesis locked'}</p>
    {#if v?.can_lock}
      <p class="t-secondary muted">Version {v.can_lock.version} ({v.can_lock.scope === 'book' ? "the book's" : 'the research'}, {v.can_lock.stance}) could be this trade's thesis: {v.can_lock.headline}</p>
      <div class="acts"><Button variant="primary" size="sm" glyph="lock" data-lock-now pending={writes.lockNow.isPending} pendingLabel="Locking..." onclick={() => { ask = 'lock'; askOpen = true; }}>Lock this thesis</Button></div>
    {:else}
      <p class="t-secondary muted">The position opened with no thesis to lock, so nothing is checked for this trade. A thesis built from the book can be locked here.</p>
    {/if}
  {/if}
</section>

{#if askCopy}
  <ConfirmDialog bind:open={askOpen} key={askCopy.key} kind={askCopy.kind} title={askCopy.title} body={askCopy.body} backOut="Not now" confirm={askCopy.confirm}
    variant="primary" pendingLabel={askCopy.pending} onconfirm={confirmAsk} />
{/if}

<style>
  .trade { display: grid; gap: var(--size-2); min-width: 0; }
  p, h3, h4 { margin: 0; }
  .muted { color: var(--fg-muted); }
  .sub { color: var(--fg-muted); }
  .lockk { display: inline-flex; align-items: center; gap: 6px; color: var(--fg); }
  .head { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-3); }
  .claim { font-weight: 500; text-wrap: pretty; }
  .exit { display: grid; gap: var(--size-2); padding: var(--size-3); border: 2px solid var(--solid-danger); border-radius: var(--radius-md); background: var(--bg-danger-subtle); }
  .exit-line { display: flex; align-items: baseline; gap: var(--size-2); color: var(--fg-danger-strong); font-weight: 500; text-wrap: pretty; }
  .exit-line :global(.glyph) { align-self: center; }
  .acts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); }
  .form { display: grid; gap: 4px; }
  .inp { width: 100%; height: var(--size-8); padding: 0; border: 0; border-bottom: 1px solid var(--border); background: transparent; color: var(--fg); font: inherit; outline: none; border-radius: 0; }
  .inp:focus-visible { border-bottom: 2px solid var(--fg); }
  .form:has(.inp:focus-visible) { outline: 2px solid var(--ring); outline-offset: 4px; border-radius: var(--radius-md); }
  .inp[aria-invalid="true"] { border-bottom: 2px solid var(--solid-danger); }
  .err { color: var(--fg-danger); }
  .err:empty { display: none; }
  .conds { margin: 0; padding: 0; list-style: none; display: grid; }
  .conds li { display: grid; gap: 2px; padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  .claim-s { text-wrap: pretty; }
  .cw { color: var(--fg-muted); }
  .conds li[data-state="tripping"] .st { color: var(--fg-warning-strong); }
  .conds li[data-state="broken"] .st { color: var(--fg-danger-strong); }
  .conds li[data-state="faulty"] .st { color: var(--fg-warning-strong); }
  .exit-fig { color: var(--fg); text-wrap: pretty; }
  .prop { display: grid; gap: var(--size-2); padding: var(--size-3); border-left: 2px solid var(--fg-warning); background: var(--bg-warning-subtle); }
  .kick { color: var(--fg-warning-strong); }
  .list { margin: 0; padding-left: var(--size-4); display: grid; gap: var(--size-1); }
  .rv { color: var(--fg); font-weight: 500; }
  .none { font-weight: 500; }
  .u { padding: 0; border: 0; background: none; color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; cursor: pointer; justify-self: start; }
  .u:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .hist { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--size-1); }
  .hist b { font-weight: 500; }
</style>
