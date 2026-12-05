<!--
  ControlsPanel: the pause controls overview (migration 0032; wireframe docs/design/wireframes/signoff-controls.md).
  One sentence for the state, Pause everything as a banner switch, then one switch per section in pipeline order with
  what waits behind each and who paused it, then the sign-off switch's state and how many finds wait, and the line
  that tells Pause from Stop everything. Each section's row carries its daily AI budget (migration 0033): a meter of
  today's spend, the amount editable in place (StageBudget), or "No AI, no cost"; the Pause everything banner carries
  the daily cap, the ceiling, with the stage budgets added up and a warning when they come to more. Under the sections,
  the AI services with their own caps (ServiceCaps); a section whose every usable service is capped or off says why.
  Used in the top bar's Controls sheet (compact: no help lines), on /controls
  and in Settings. Every write goes through StageSwitch's confirm with the core's own words.
  Props: compact, onnavigate (called when a link inside is followed, so a sheet can close).
-->
<script lang="ts">
  import { toast } from 'svelte-sonner';
  import StageSwitch from '#lib/components/StageSwitch.svelte';
  import Skeleton from '#lib/components/Skeleton.svelte';
  import StageBudget from './StageBudget.svelte';
  import ServiceCaps from './ServiceCaps.svelte';
  import { money } from './api';
  import { useControls, useStageWrite } from './query';
  import type { StageKey } from './api';

  let { compact = false, onnavigate }: { compact?: boolean; onnavigate?: () => void } = $props();
  const q = useControls();
  const write = useStageWrite();
  const b = $derived(q.data);
  async function set(key: StageKey, paused: boolean) {
    const a = await write.mutateAsync({ key, paused });
    const name = a.stage.key === 'all' ? 'Everything' : a.stage.label;
    toast(a.changed ? `${name} ${paused ? 'paused' : 'resumed'}.` : `${name} was already ${paused ? 'paused' : 'running'}.`);
  }
</script>

<div class="cp" data-component="ControlsPanel" data-any-paused={b?.any_paused ? 'true' : 'false'}>
  {#if b}
    <p class="t-body lead" role="status">{b.sentence}{#if b.kill_switch} Mandate is stopped (Stop everything), so nothing starts until you resume it in the top bar.{/if}</p>
    <StageSwitch view={b.all} variant="banner" onset={(p) => set('all', p)}>
      {#if b.budget}
        <p class="t-secondary cap" data-cap={b.budget.over ? 'over' : 'ok'}>
          Daily cap <b class="t-data">{money(b.budget.daily_usd)}</b>, the ceiling for every stage. Stage budgets add up to <b class="t-data">{money(b.budget.sum_usd)}</b>; spent today <b class="t-data">{money(b.budget.spent_usd)}</b>.
        </p>
        {#if b.budget.warning}<p class="t-secondary warn" role="status" data-budget-warning>{b.budget.warning}</p>{/if}
      {/if}
    </StageSwitch>
    <p class="t-secondary diff">Pausing lets running sessions finish and starts nothing new. Stop everything, in the top bar, is the emergency stop: it cancels what is running.</p>
    <ul class="list" aria-label="Sections">
      {#each b.stages as s (s.key)}
        <li>
          <StageSwitch view={s} help={!compact} onset={(p) => set(s.key, p)}>
            <StageBudget view={s} daily={b.budget?.daily_usd} sum={b.budget?.sum_usd} />
          </StageSwitch>
        </li>
      {/each}
    </ul>
    {#if b.services?.length}<ServiceCaps services={b.services} resets={b.resets} {compact} {onnavigate} fallback={b.fallback} chains={b.chains ?? []} />{/if}
    <p class="t-secondary so" data-signoff={b.signoff.on ? 'on' : 'off'}>
      {#if b.signoff.on}
        Ask me before each deep dive is <b>on</b>: {b.signoff.waiting === 1 ? '1 idea waits' : `${b.signoff.waiting} ideas wait`} for your approval.
      {:else}
        Ask me before each deep dive is <b>off</b>: ideas the initial screen rates high go straight to deep research.
      {/if}
      <a class="u" href="/research/signoff" onclick={() => onnavigate?.()}>Open research approvals</a>
    </p>
  {:else if q.isError}
    <p class="t-secondary muted">The controls are not answering: {(q.error as Error).message}.</p>
  {:else}
    <Skeleton lines={6} />
  {/if}
</div>

<style>
  .cp { display: grid; gap: var(--size-3); }
  .cp p { margin: 0; }
  .lead { color: var(--fg); text-wrap: pretty; }
  .diff, .so, .muted { color: var(--fg-muted); text-wrap: pretty; }
  .so b { color: var(--fg); font-weight: 500; }
  .list { margin: 0; padding: 0; list-style: none; border-top: 1px solid var(--border-subtle); }
  .cap { margin-top: var(--size-1); color: var(--fg-muted); text-wrap: pretty; }
  .cap b { color: var(--fg); font-weight: 500; }
  .warn { color: var(--fg-warning); text-wrap: pretty; }
  .u { margin-left: var(--size-1); color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; }
</style>
