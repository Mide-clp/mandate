<!--
  AskAnswer: one question in the Asked list (Ask Mandate, migration 0062). The head says when it was asked, what it cost
  (or about what it will), whether it read the web, and the compare asset; then the question as you typed it. While it
  waits: the state and, when it is held, why, in the core's words. Once answered: the short answer, the ratio line
  (worked out in code from the figures, never by the model) above the beam of the bull and bear cases, the reasons and
  risks, a side by side compare when a second asset was named with its one line verdict, what would change the view
  (each phrased as a condition you could track), the sources with their dates, and the proposals. A proposal never
  runs: Accept records your decision and then offers the place where you act (Add to watchlist, the book, the
  thesis); Deny records it and changes nothing.
  Motion: an answer that lands while you watch swings its beams out and lifts its parts in, one after another; an
  answer already there plays the same once it first scrolls into view. Nothing moves under reduced motion, the Motion
  setting or a jump into view.
  Props: ask, name (this asset), ondecide (resolves when recorded), onwatch (the user's own Add to watchlist).
  Hooks: [data-component="AskAnswer"], [data-ask], [data-status], [data-ratio], [data-proposal], [data-decision].
-->
<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import { who } from '#lib/mandate/me.svelte';
  import Skeleton from '#lib/components/Skeleton.svelte';
  import { motion } from '#lib/motion.svelte';
  import { onFirstSight } from '#lib/motion/seen';
  import More from './More.svelte';
  import AskBeam from './AskBeam.svelte';
  import { dayText, whenText } from './words';
  import { usd, type Ask, type AskProposal, type ProposalAction } from './asks';

  let { ask, name, ondecide, onwatch }: {
    ask: Ask; name: string;
    ondecide: (ask: Ask, p: AskProposal, decision: 'accept' | 'deny') => Promise<void>;
    onwatch: (p: AskProposal) => void;
  } = $props();

  const a = $derived(ask.status === 'done' ? ask.answer : null);
  const c = $derived(a?.compare ?? null);
  const cost = $derived(ask.cost_usd !== null ? usd(ask.cost_usd) : ask.status === 'queued' || ask.status === 'running' ? `about ${usd(ask.est_cost_usd)}` : 'no cost');
  const head = $derived([whenText(ask.created_at), who.admin ? cost : null, who.admin ? (ask.fresh ? 'fresh web research' : 'stored data only') : ask.fresh ? 'with the latest news' : "from Mandate's research", ask.compare_name ? `against ${ask.compare_name}` : null].filter(Boolean).join(' · '));
  const WORD: Record<ProposalAction, string> = { watch: 'Watch', buy: 'Paper buy', close: 'Close the position', add_condition: 'Add a condition' };
  const SAID: Record<string, string> = { accepted: 'Accepted', denied: 'Denied', expired: 'Expired' };
  /** A source's label without how the figure was made (admin wallets read it as sent). */
  const sourceWords = (t: string) => (who.admin ? t : t.replace(/, computed in code from stored data/gi, '').replace(/, computed in code/gi, '').replace(/history card/gi, 'price history').replace(/data snapshot/gi, 'market figures'));
  let busy = $state<string | null>(null);
  async function decide(p: AskProposal, d: 'accept' | 'deny') {
    if (busy) return;
    busy = `${p.seq}:${d}`;
    try { await ondecide(ask, p, d); } finally { busy = null; }
  }

  // ---- the reveal: when an answer lands while mounted, or first scrolls into view ----
  let beams = $state<{ play: (delay?: number) => void }[]>([]);
  let root = $state<HTMLElement>();
  let seenStatus = '';
  let played = false;
  const EASE = 'cubic-bezier(0.22, 1, 0.36, 1)';
  function play() {
    if (played || motion.reduced || !root || typeof root.animate !== 'function') return;
    played = true;
    root.querySelectorAll<HTMLElement>('[data-part]').forEach((el, i) => {
      el.animate([{ opacity: 0, transform: 'translateY(12px)' }, { opacity: 1, transform: 'none' }], { duration: 480, delay: i * 90, easing: EASE, fill: 'backwards' });
    });
    beams.forEach((b, i) => b?.play(160 + i * 140));
  }
  $effect(() => {
    const now = ask.status;
    if (seenStatus && seenStatus !== 'done' && now === 'done') queueMicrotask(play);
    seenStatus = now;
  });
  function onSight(node: HTMLElement) {
    if (motion.reduced || typeof IntersectionObserver === 'undefined') return;
    return onFirstSight(node, (how) => { if (how === 'scroll' && ask.status === 'done') play(); else played = true; });
  }
</script>

<article class="ans" data-component="AskAnswer" data-ask={ask.id} data-status={ask.status} bind:this={root} {@attach onSight}>
  <p class="t-caption meta">{head}</p>
  <p class="t-body q"><span class="t-label qk">Asked</span> <span class="qt">{ask.question}</span></p>

  {#if ask.status === 'queued' || ask.status === 'running'}
    <div class="wait">
      <p class="t-secondary">{#if who.admin}{ask.state}.{ask.held ? ` ${ask.held}` : ' The answer lands here.'}{:else}Mandate is busy. Your answer will appear here.{/if}</p>
      <Skeleton lines={2} />
    </div>
  {:else if ask.status === 'failed' || ask.status === 'cancelled'}
    <p class="t-body bad">{#if who.admin}{ask.state}{ask.error ? `: ${ask.error.replace(/\.$/, '')}.` : '.'}{:else}Mandate could not answer this question. Ask it again.{/if}</p>
  {:else if a}
    <div class="body">
      <p class="t-body answer" data-part>{a.answer}</p>
      <div class="balance" data-part>
        <p class="ratio" data-ratio={a.ratio ?? undefined}>{a.ratio_line}</p>
        <AskBeam bind:this={beams[0]} now={a.price_now} bull={a.bull} bear={a.bear} label={name} />
        {#if a.price_day}<p class="t-caption muted">{who.admin ? `Today's price is the stored one of ${dayText(a.price_day)}; the ratio weighs each move by its chance.` : `Uses the price from ${dayText(a.price_day)}. Each move is weighted by how likely it is.`}</p>{/if}
      </div>
      <div class="cases" data-part>
        <div class="case">
          <p class="t-label up">Bull case · {a.bull.timeframe}</p>
          <ul class="pts">{#each a.bull.points as t, i (i)}<li class="t-body">{t}</li>{/each}</ul>
        </div>
        <div class="case">
          <p class="t-label down">Bear case · {a.bear.timeframe}</p>
          <ul class="pts">{#each a.bear.points as t, i (i)}<li class="t-body">{t}</li>{/each}</ul>
        </div>
      </div>

      {#if c}
        <div class="compare" data-part data-compare>
          <p class="t-label">Side by side</p>
          <div class="pair">
            <div class="side">
              <p class="t-body nm">{name}</p>
              <p class="t-secondary">{a.ratio_line}</p>
              <AskBeam bind:this={beams[1]} now={a.price_now} bull={a.bull} bear={a.bear} label={name} />
            </div>
            <div class="side">
              <p class="t-body nm">{c.name}</p>
              <p class="t-secondary">{c.ratio_line}</p>
              <AskBeam bind:this={beams[2]} now={c.price_now} bull={c.bull} bear={c.bear} label={c.name} />
            </div>
          </div>
          <p class="t-body verdict">{c.verdict}</p>
        </div>
      {/if}

      {#if a.would_change.length}
        <div class="change" data-part>
          <p class="t-label">What would change the view</p>
          <ul class="pts">{#each a.would_change as t, i (i)}<li class="t-body">{t}</li>{/each}</ul>
        </div>
      {/if}

      {#if ask.proposals.length}
        <div class="props" data-part>
          <p class="t-label">Proposed</p>
          <p class="t-caption muted">{who.admin ? 'Nothing runs: Accept records your decision and opens where you act; Deny changes nothing.' : 'Nothing is bought or sold. Accept saves your choice; Deny dismisses it.'}</p>
          <ul class="plist">
            {#each ask.proposals as p (p.id)}
              <li class="prop" data-proposal={p.action} data-decision={p.status}>
                <div class="ptxt">
                  <p class="t-micro pk">{WORD[p.action]}{p.subject_name && p.subject_name !== name ? ` · ${p.subject_name}` : ''}</p>
                  <p class="t-body">{p.title}</p>
                  <p class="t-secondary">{p.reason}</p>
                  {#if p.detail?.condition}<p class="t-data cond">{p.detail.condition}</p>{/if}
                </div>
                <div class="pacts">
                  {#if p.status === 'pending'}
                    <Button size="sm" variant="primary" pending={busy === `${p.seq}:accept`} pendingLabel="Accepting..." onclick={() => decide(p, 'accept')}>Accept</Button>
                    <Button size="sm" pending={busy === `${p.seq}:deny`} pendingLabel="Denying..." onclick={() => decide(p, 'deny')}>Deny</Button>
                  {:else}
                    <span class="t-label said">{SAID[p.status]}{p.decided_at ? ` ${dayText(p.decided_at)}` : ''}</span>
                    {#if p.status === 'accepted'}
                      {#if p.action === 'watch'}<Button size="sm" onclick={() => onwatch(p)}>Add to watchlist</Button>
                      {:else if p.action === 'buy'}{#if who.admin}<Button size="sm" href="/research/admin/portfolio">Open the book</Button>{/if}
                      {:else if p.action === 'close'}{#if who.admin}<Button size="sm" href={`/research/admin/portfolio?position=${encodeURIComponent(p.subject_id ?? '')}`}>Open the position</Button>{/if}
                      {:else}<Button size="sm" href={`/research/coin/${encodeURIComponent(p.subject_id ?? '')}#thesis`}>Open the thesis</Button>{/if}
                    {/if}
                  {/if}
                </div>
              </li>
            {/each}
          </ul>
        </div>
      {/if}

      {#if a.sources.length}
        <More label={`Sources (${a.sources.length})`} less="Hide the sources">
          <ul class="srcs">
            {#each a.sources as s, i (i)}
              <li class="t-secondary">
                <span class="t-data ref">{s.ref}</span> {sourceWords(s.claim)} · {sourceWords(s.source)}{s.date ? ` · ${dayText(s.date)}` : ''}{#if s.url} · <a href={s.url} target="_blank" rel="noopener noreferrer">open</a>{/if}
              </li>
            {/each}
          </ul>
        </More>
      {/if}
      {#if a.gaps?.length && !who.admin}
        <p class="t-secondary muted">Some of the latest figures or news could not be checked.</p>
      {:else if a.gaps?.length}
        <More label={`What it could not read (${a.gaps.length})`} less="Hide">
          <ul class="srcs">{#each a.gaps as g, i (i)}<li class="t-secondary">{g}</li>{/each}</ul>
        </More>
      {/if}
    </div>
  {/if}
</article>

<style>
  .ans { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-3); padding: var(--size-4) 0; border-top: 1px solid var(--border); min-width: 0; }
  /* every inner grid keeps to the note's width: one column that may shrink below its content's width */
  .ans :where(.wait, .balance, .case, .compare, .change, .props, .plist, .srcs, .pts) { grid-template-columns: minmax(0, 1fr); min-width: 0; }
  .meta, .muted { margin: 0; color: var(--fg-muted); }
  .q { margin: 0; }
  .qk { margin-right: var(--size-2); color: var(--fg-muted); }
  .qt { overflow-wrap: anywhere; }
  .wait { display: grid; gap: var(--size-2); }
  .wait p { margin: 0; }
  .bad { margin: 0; color: var(--fg-danger); }
  .body { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-4); min-width: 0; }
  .body p { margin: 0; }
  .answer { text-wrap: pretty; }
  .balance { display: grid; gap: var(--size-3); padding: var(--size-4); border: 1px solid var(--border); border-radius: var(--radius-lg); background: var(--bg-subtle); }
  .ratio { font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); font-weight: 500; text-wrap: balance; }
  .cases { display: grid; gap: var(--size-4); grid-template-columns: repeat(auto-fit, minmax(min(240px, 100%), 1fr)); }
  .case { display: grid; gap: var(--size-2); align-content: start; }
  .up { color: var(--fg-success); }
  .down { color: var(--fg-danger); }
  .pts { display: grid; gap: var(--size-1); margin: 0; padding-left: var(--size-4); }
  .compare { display: grid; gap: var(--size-3); }
  .pair { display: grid; gap: var(--size-4); grid-template-columns: repeat(auto-fit, minmax(min(240px, 100%), 1fr)); }
  .side { display: grid; gap: var(--size-2); align-content: start; padding-top: var(--size-2); border-top: 2px solid var(--fg); }
  .nm { font-weight: var(--font-weight-medium); }
  .verdict { padding-left: var(--size-3); border-left: 3px solid var(--border-strong); }
  .change { display: grid; gap: var(--size-2); }
  .props { display: grid; gap: var(--size-2); }
  .plist { display: grid; margin: 0; padding: 0; list-style: none; }
  .prop { display: grid; grid-template-columns: minmax(0, 1fr); align-items: center; gap: var(--size-2) var(--size-4); padding: var(--size-3) 0; border-bottom: 1px solid var(--border-subtle); }
  @media (width >= 1024px) { .prop { grid-template-columns: minmax(0, 1fr) auto; } }
  .ptxt { display: grid; grid-template-columns: minmax(0, 1fr); gap: 2px; min-width: 0; }
  .pk { color: var(--fg-muted); white-space: normal; }
  .cond { white-space: normal; overflow-wrap: anywhere; }
  .pacts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); }
  .said { color: var(--fg-muted); }
  .prop[data-decision="accepted"] .said { color: var(--fg-success); }
  .srcs { display: grid; gap: var(--size-1); margin: 0; padding: 0; list-style: none; }
  .srcs li { overflow-wrap: anywhere; }
  .ref { color: var(--fg-muted); }
  .srcs a { color: var(--fg); text-decoration: underline; text-underline-offset: 3px; }
  .srcs a:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
</style>
