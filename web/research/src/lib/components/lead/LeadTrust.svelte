<!--
  LeadTrust: the lead's track record per type of proposal and the trust switch (the AI audit, 4.2: "till i can trust
  it"). Each row: what the type does, how many were proposed, accepted, denied and expired, the acceptance rate, how the
  accepted ones turned out at 7 and 30 days, and the switch. Every type starts asking you. A low risk type may be let
  accept itself only once its record passes the bar (4 weeks of proposals, at least 20 decided, at least 85% accepted,
  set in Settings); until then the switch says what it still needs. Closing prompts, thesis accepts, theme adoptions
  and the other always-ask types have no switch at all. Letting a type accept itself asks first and is logged; turning
  it back is one press.
  Props: types (GET /api/lead/track-record; undefined while loading), busy (the type in flight), ontrust (type, on).
  Hooks: [data-component="LeadTrust"], [data-type=<action>][data-eligible][data-auto], [data-trust-verb].
-->
<script lang="ts">
  import Button from '../Button.svelte';
  import ConfirmDialog from '../ConfirmDialog.svelte';
  import Skeleton from '../Skeleton.svelte';
  import { pct, type ActionType } from '#lib/screens/lead/api';

  let { types, busy = null, ontrust }: { types: ActionType[] | undefined; busy?: string | null; ontrust?: (type: string, on: boolean) => Promise<unknown> } = $props();

  let ask = $state<ActionType | null>(null);
  let askOpen = $state(false);
  const TIER = ['Always asks', 'Low risk', 'Paper prompt'];
  const outcome = (t: ActionType) => {
    const o = t.record.outcomes;
    if (!o.scored_7d && !o.scored_30d) return 'not graded yet';
    return `${o.good} good, ${o.neutral} neutral, ${o.poor} poor`;
  };
</script>

<div class="trust" data-component="LeadTrust">
  {#if !types}
    <Skeleton lines={5} />
  {:else}
    <div class="scroll">
      <table class="t">
        <caption class="t-caption cap">Every type asks you first. A low risk type may accept itself only once its record passes the bar, and only if you switch it on.</caption>
        <thead>
          <tr><th scope="col">Type</th><th scope="col">Proposed</th><th scope="col">Accepted</th><th scope="col">Outcomes</th><th scope="col">Accept by itself</th></tr>
        </thead>
        <tbody>
          {#each types as t (t.action_type)}
            <tr data-type={t.action_type} data-eligible={t.eligible ? 'true' : 'false'} data-auto={t.auto_accept ? 'true' : 'false'}>
              <th scope="row"><span class="lbl">{t.label}</span><span class="t-caption sub">{TIER[t.tier] ?? ''} · cap {t.daily_cap} a day</span></th>
              <td class="t-data">{t.record.made}</td>
              <td><span class="t-data">{pct(t.record.accept_rate)}</span><span class="t-caption sub">{t.record.accepted} of {t.record.decided} decided</span></td>
              <td class="t-secondary">{outcome(t)}</td>
              <td class="sw">
                {#if t.never_auto || t.tier !== 1}
                  <span class="t-secondary muted" data-trust-never>Always asks you</span>
                {:else if t.auto_accept}
                  <Button size="sm" variant="neutral" glyph="hand" data-trust-verb="off" pending={busy === t.action_type} pendingLabel="Switching..." onclick={() => { void ontrust?.(t.action_type, false); }}>Ask me again</Button>
                {:else if t.eligible}
                  <Button size="sm" variant="primary" glyph="check" data-trust-verb="on" onclick={() => { ask = t; askOpen = true; }}>Let it accept itself</Button>
                {:else}
                  <Button size="sm" variant="neutral" glyph="lock" data-trust-verb="locked" unavailable={`Not eligible yet: ${t.not_yet.join('; ')}.`}>Not eligible yet</Button>
                  <span class="t-caption sub" data-not-yet>{t.not_yet.join('; ')}</span>
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</div>

{#if ask}
  <ConfirmDialog bind:open={askOpen} key="lead-trust" kind="LET IT ACCEPT ITSELF" title={`Let "${ask.label}" accept itself?`}
    body={`From the next reading, a chain made only of this type is accepted without asking, at most ${ask.daily_cap} a day. It still shows here and on the bell as accepted automatically, with its undo. You can switch it back at any time.`}
    rows={[{ label: 'Accepted so far', value: `${ask.record.accepted} of ${ask.record.decided} (${pct(ask.record.accept_rate)})` }, { label: 'Daily cap', value: String(ask.daily_cap) }]}
    backOut="Keep asking me" confirm="Let it accept itself" variant="primary" pendingLabel="Switching..." onconfirm={() => ontrust?.(ask!.action_type, true) ?? Promise.resolve()} />
{/if}

<style>
  .trust { display: grid; gap: var(--size-2); min-width: 0; }
  .scroll { overflow-x: auto; }
  .t { width: 100%; border-collapse: collapse; }
  .cap { caption-side: top; text-align: left; padding-bottom: var(--size-2); color: var(--fg-muted); }
  .t th, .t td { padding: var(--size-2) var(--size-3) var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); text-align: left; vertical-align: top; }
  .t thead th { border-bottom: 1px solid var(--fg); color: var(--fg-muted); }
  .t tbody th { font-weight: 400; text-transform: none; letter-spacing: 0; }
  .lbl { display: block; font-weight: 500; }
  .sub { display: block; color: var(--fg-muted); }
  .muted { color: var(--fg-muted); }
  .sw { min-width: 180px; }
</style>
