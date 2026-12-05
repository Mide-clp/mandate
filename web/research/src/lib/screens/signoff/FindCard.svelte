<!--
  FindCard: one find on the sign-off list (migration 0032; wireframe docs/design/wireframes/signoff-controls.md). Desk:
  the tick box, then the name with what it is and where it was listed and its labels as chips, the Scout's one line and
  its one-line thesis (why it could matter), why a feed listed it, its reasons and red flags, the sources; beside it the Scout's score (figure over a 48 px rule, the rating in words), how long it has waited and
  what its deep dive costs; then the verbs. A waiting find: Research this and Not worth it. A turned down one says who
  and when, with Send back and Research this. An approved one says who and when, where its deep dive stands and, while
  it is queued, what it waits for in the core's plain words (an AI service's own cap, say) with the raw reason behind
  a disclosure, and links to the queue. Hand: one
  column, the verbs 44 px.
  Props: row, estimate (the deep dive's cost in words), selected (bindable; waiting rows only), pending (the verb in
  flight), onverb(verb).
  Hooks: li[data-find][data-state][data-selected], [data-verb], [data-thesis], [data-reason].
-->
<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import Chip from '#lib/components/Chip.svelte';
  import LabelChips from '#lib/components/LabelChips.svelte';
  import { rowIn, rowOut } from '#lib/motion/list';
  import { sourcesOf, waited, type SignoffRow } from './api';
  import RawDisclosure from '#lib/screens/activity/RawDisclosure.svelte';

  let { row: r, estimate, selected = $bindable(false), pending = null, onverb }: {
    row: SignoffRow; estimate: string; selected?: boolean; pending?: string | null; onverb: (verb: 'approve' | 'reject' | 'reopen') => void;
  } = $props();
  const id = $props.id();
  const sources = $derived(sourcesOf(r));
  const when = (iso?: string) => {
    if (!iso) return 'n/a';
    const d = new Date(iso);
    return `${d.getUTCDate()} ${d.toLocaleString('en-GB', { month: 'short', timeZone: 'UTC' })} ${String(d.getUTCHours()).padStart(2, '0')}:${String(d.getUTCMinutes()).padStart(2, '0')} UTC`;
  };
  // a stock (a theme's leader or catch-up) is listed on an exchange, its chain the listing's MIC
  // where an approved find's deep dive stands (job_state from the core)
  const DIVE: Record<string, string> = { queued: 'its deep dive is queued.', running: 'its deep dive is running.', done: 'its deep dive is done.', failed: 'its deep dive stopped.', cancelled: 'its deep dive was cancelled.' };
  const EXCHANGE: Record<string, string> = { xnas: 'Nasdaq', xnys: 'NYSE', xase: 'NYSE American', arcx: 'NYSE Arca', bats: 'Cboe BZX' };
  const what = $derived(r.kind === 'stock'
    ? ['Stock', r.chain ? `on ${EXCHANGE[r.chain.toLowerCase()] ?? r.chain.toUpperCase()}` : ''].filter(Boolean).join(' ')
    : [r.kind === 'token' ? 'Token' : r.kind === 'coin' ? 'Coin' : 'Protocol', r.chain ? `on ${r.chain}` : ''].filter(Boolean).join(' '));
  const busy = $derived(!!pending);
</script>

<li class="card" data-find={r.id} data-state={r.state} data-selected={selected ? 'true' : undefined} in:rowIn out:rowOut aria-labelledby={`${id}-n`}>
  {#if r.state === 'waiting'}
    <span class="pick"><input type="checkbox" id={`${id}-c`} bind:checked={selected} aria-label={`Select ${r.label}`} /></span>
  {:else}<span class="pick" aria-hidden="true"></span>{/if}
  <div class="body">
    <p class="head">
      {#if r.subject_id}<a class="name u" id={`${id}-n`} href={`/research/coin/${r.subject_id}`}>{r.label}</a>{:else}<span class="name" id={`${id}-n`}>{r.label}</span>{/if}
      {#if r.label !== r.name && r.name}<span class="t-secondary full">{r.name}</span>{/if}
      <span class="t-secondary what">{what}{r.feeds.length ? `, listed by ${r.feeds.join(' and ')}` : ''}</span>
      {#if r.labels?.length}<LabelChips labels={r.labels} />{/if}
      {#if r.stuck}<Chip tone="neutral">Picked before approvals began</Chip>{/if}
      {#if r.in_research && r.state === 'waiting'}<Chip tone="ok">Already being researched</Chip>{/if}
    </p>
    {#if r.one_line}<p class="t-body line">{r.one_line}</p>{/if}
    {#if r.thesis}<p class="kv thesis" data-thesis><span class="t-label k">Thesis</span><span>{r.thesis}</span></p>{/if}
    {#if r.reason}<p class="kv t-secondary found" data-reason><span class="t-label k">Found</span><span>{r.reason}</span></p>{/if}
    {#if r.why.length || r.red_flags.length}
      <dl class="reasons">
        {#if r.why.length}<div><dt class="t-label">Why the initial screen rated it</dt><dd><ul>{#each r.why as w (w)}<li>{w}</li>{/each}</ul></dd></div>{/if}
        {#if r.red_flags.length}<div class="flags"><dt class="t-label">Red flags</dt><dd><ul>{#each r.red_flags as w (w)}<li>{w}</li>{/each}</ul></dd></div>{/if}
      </dl>
    {/if}
    {#if sources.length}
      <p class="t-secondary srcs"><span class="t-label">Sources</span>{#each sources as s (s.href)}<a class="u src" href={s.href} target="_blank" rel="noopener noreferrer">{s.label}</a>{/each}</p>
    {/if}
    {#if r.state === 'rejected'}<p class="t-secondary decided" data-decided>Turned down by {r.decided_by ?? 'you'}, {when(r.decided_at)}. It stays listed here.</p>{/if}
    {#if r.state === 'approved'}
      <p class="t-secondary decided" data-decided>Approved by {r.decided_by ?? 'you'}, {when(r.decided_at)}; {DIVE[r.job_state ?? ''] ?? 'its deep dive is in the queue or done.'} <a class="u" href="/research/admin/queue">Open the queue</a></p>
      {#if r.job_wait}<p class="t-secondary jobwait" data-job-wait>{`${r.job_wait}${r.job_next ? ` ${r.job_next}.` : ''}`}</p>{/if}
      {#if r.job_raw}<RawDisclosure label="Show the raw reason" text={r.job_raw} />{/if}
    {/if}
  </div>
  <div class="side">
    <p class="score" data-score={r.score}>
      <span class="t-data fig"><b>{r.score}</b><small>/100</small></span>
      <span class="rule" aria-hidden="true"><i style:width={`${r.score}%`}></i></span>
      <span class="t-secondary rating">Screen rating: {r.rating}</span>
    </p>
    <p class="t-secondary facts">
      {#if r.state === 'waiting'}<span data-waited>Waited {waited(r.waited_s)}</span>{/if}
      <span>Deep dive {estimate}</span>
    </p>
  </div>
  <div class="acts" role="group" aria-label={`Decide on ${r.label}`}>
    {#if r.state === 'waiting'}
      <Button size="sm" variant="primary" glyph="flask-conical" allowWhilePaused pending={pending === 'approve'} pendingLabel="Queuing..." unavailable={busy && pending !== 'approve' ? 'Another decision on this idea is in flight.' : undefined} data-verb="approve" onclick={() => onverb('approve')}>Approve research</Button>
      <Button size="sm" variant="neutral" glyph="ban" pending={pending === 'reject'} pendingLabel="Turning down..." unavailable={busy && pending !== 'reject' ? 'Another decision on this idea is in flight.' : undefined} data-verb="reject" onclick={() => onverb('reject')}>Pass</Button>
    {:else if r.state === 'rejected'}
      <Button size="sm" variant="neutral" glyph="rotate-cw" pending={pending === 'reopen'} pendingLabel="Sending back..." data-verb="reopen" onclick={() => onverb('reopen')}>Send back</Button>
      <Button size="sm" variant="ghost" glyph="flask-conical" pending={pending === 'approve'} pendingLabel="Queuing..." data-verb="approve" onclick={() => onverb('approve')}>Approve research</Button>
    {/if}
  </div>
</li>

<style>
  .card { display: grid; grid-template-columns: var(--size-6) minmax(0, 1fr) 168px auto; align-items: start; column-gap: var(--size-4); padding: var(--size-4) 0; border-bottom: 1px solid var(--border-subtle); background: var(--bg-app); container-type: inline-size; }
  .card[data-selected="true"] { box-shadow: inset 2px 0 0 var(--fg); background: var(--bg-subtle); }
  .card p { margin: 0; }
  .pick { display: grid; place-items: center; height: var(--size-6); }
  .pick input { width: var(--size-4); height: var(--size-4); accent-color: var(--fg); cursor: pointer; }
  .body { display: grid; gap: var(--size-2); min-width: 0; }
  .head { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--size-1) var(--size-2); }
  .name { font-weight: 500; font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); overflow-wrap: anywhere; }
  .full, .what { color: var(--fg-muted); }
  .line { color: var(--fg); text-wrap: pretty; }
  .kv { display: flex; align-items: baseline; gap: var(--size-2); text-wrap: pretty; }
  .kv .k { flex: none; min-width: 6ch; color: var(--fg-muted); }
  .found { color: var(--fg-muted); }
  .reasons { display: flex; flex-wrap: wrap; gap: var(--size-2) var(--size-8); margin: 0; }
  .reasons dt { color: var(--fg-muted); }
  .reasons dd { margin: 2px 0 0; }
  .reasons ul { margin: 0; padding-left: var(--size-4); }
  .flags dd { color: var(--fg-danger); }
  .srcs { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--size-1) var(--size-3); color: var(--fg-muted); }
  .decided { color: var(--fg-muted); }
  .jobwait { color: var(--fg-warning-strong); text-wrap: pretty; }
  .u { color: inherit; text-decoration: underline 1px; text-underline-offset: 3px; }
  .src { color: var(--fg); }
  .side { display: grid; gap: var(--size-2); justify-items: end; text-align: right; }
  .score { display: grid; justify-items: end; gap: 5px; }
  .fig b { font-weight: 500; color: var(--fg); font-size: var(--text-h2); line-height: var(--text-h2-lh); }
  .fig small { font-size: var(--text-micro); color: var(--fg-muted); }
  .rule { position: relative; width: 48px; height: 2px; background: var(--border-subtle); }
  .rule i { position: absolute; inset: 0 auto 0 0; background: var(--fg); }
  .rating, .facts { color: var(--fg-muted); }
  .facts { display: grid; gap: 2px; }
  .acts { display: flex; flex-direction: column; align-items: stretch; gap: var(--size-2); min-width: 140px; }
  @media (width < 1024px) {
    .card { grid-template-columns: var(--size-6) minmax(0, 1fr); row-gap: var(--size-3); }
    .side { grid-column: 2; justify-items: start; text-align: left; grid-template-columns: auto auto; align-items: end; column-gap: var(--size-6); }
    .score { justify-items: start; }
    .acts { grid-column: 2; flex-direction: row; flex-wrap: wrap; min-width: 0; }
  }
</style>
