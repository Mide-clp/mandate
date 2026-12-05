<!--
  ThemeReviewCard: the daily theme review's switch and what it costs (operator, 20 Oct 2026: "can we have the mandate
  refresh daily for our theme if anything needs updating"), the same card as the daily portfolio review's. The switch
  "Review my themes every day" (knob themes_review_enabled, on by default: the review itself is code only) never flips
  on a click: it asks in a designed confirm that names the cost. Then when it runs (after the theme scan and the thesis
  checks) and when next, the most a day of its cheap notes costs against the Themes budget, the one rebuild a day (a
  proposal, paid from Portfolio jobs), and the rules it notes, rebuilds and stages by. Every figure and sentence is the
  core's (GET /api/themes/review/settings); the time and the cap are ordinary settings. Run now asks first too.
  Props: settings (ReviewSettings; undefined while loading), onswitch(on) (the page writes the knob), onrun().
  Hooks: [data-component="ThemeReviewCard"][data-on], [data-review-estimate], [data-review-run], [data-review-rules].
-->
<script lang="ts">
  import ConfirmDialog from '../ConfirmDialog.svelte';
  import Button from '../Button.svelte';
  import Skeleton from '../Skeleton.svelte';
  import Toggle from '#lib/screens/settings/controls/Toggle.svelte';
  import type { ReviewSettings } from '#lib/screens/themes/api';

  let { settings, onswitch, onrun }: { settings: ReviewSettings | undefined; onswitch?: (on: boolean) => Promise<void>; onrun?: () => Promise<void> } = $props();
  let open = $state(false);
  let runOpen = $state(false);
  const on = $derived(settings?.enabled ?? false);
  const money = (v: number | null | undefined) => (v === null || v === undefined ? null : v < 0.01 ? `$${v.toFixed(3)}` : `$${v.toFixed(2)}`);
  const daily = $derived(money(settings?.estimate.daily_usd) ?? 'not sized yet');
  const copy = $derived(on
    ? { title: 'Stop the daily theme review?', body: 'Themes get no stage word, no "What changed today" line and no note, and no thesis is rebuilt on their behalf. What was reviewed stays; the scan and the trend radar still run.', confirm: 'Stop reviewing', back: 'Keep it on' }
    : { title: 'Review your themes every day?', body: `Every day at ${settings?.at_words ?? 'its time'} we work out in code what changed in each theme and give it a stage. At most ${settings?.ai_cap ?? 0} cheap notes a day (${daily} at most, from the Themes budget), and at most ${settings?.rebuilds_per_day ?? 1} thesis rebuild, as a proposal you accept or reject.`, confirm: 'Review every day', back: 'Not now' });
  const next = $derived(settings ? new Date(settings.next_run_at).toLocaleString('en-GB', { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit', timeZone: 'UTC' }) + ' UTC' : '');
</script>

<section class="card" data-component="ThemeReviewCard" data-on={on ? 'true' : 'false'} aria-labelledby="th-rv-h">
  <header class="top">
    <div>
      <p class="t-label kick">Themes · daily</p>
      <h2 id="th-rv-h" class="t-heading ttl">Daily theme review</h2>
    </div>
    {#if settings}<Toggle label="Review my themes every day" checked={on} onchange={() => (open = true)} />{/if}
  </header>
  {#if !settings}<Skeleton lines={3} />
  {:else}
    <p class="t-secondary line">{on ? `On: runs every day at ${settings.at_words}, next ${next}.` : 'Off: no theme is reviewed until you turn it on.'} {settings.after}</p>
    {#if settings.paused}<p class="t-secondary warn">Themes is off or paused, or everything is stopped, so the review waits until you resume.</p>{/if}
    <div class="est" data-review-estimate>
      <p class="t-body">{settings.estimate.sentence}</p>
      <p class="t-body">{settings.estimate.rebuild}</p>
    </div>
    <ul class="rules" data-review-rules>
      {#each settings.rules as r (r)}<li class="t-secondary">{r}</li>{/each}
    </ul>
    <div class="go">
      {#if onrun}<Button variant="neutral" size="sm" glyph="rotate-cw" data-review-run aria-haspopup="dialog" onclick={() => (runOpen = true)}>Run the review now</Button>{/if}
      <Button variant="link" size="sm" href="/research/platform/settings#themes">Change its time and cap in Settings</Button>
    </div>
  {/if}
</section>

{#if settings}
  <ConfirmDialog bind:open key="theme-review-switch" kind="DAILY REVIEW" title={copy.title} body={copy.body} backOut={copy.back} confirm={copy.confirm}
    variant={on ? 'neutral' : 'primary'} pendingLabel="Saving..." onconfirm={() => onswitch ? onswitch(!on) : Promise.resolve()} />
  <ConfirmDialog bind:open={runOpen} key="theme-review-run" kind="DAILY REVIEW" title="Run the daily theme review now?"
    body={`It reviews every theme now, in code. Notes are queued only for the themes that changed most, within today's limit of ${settings.ai_cap}; a review already run today is redone in place and nothing is queued twice.`}
    backOut="Not now" confirm="Run it now" variant="primary" pendingLabel="Running..." onconfirm={() => onrun ? onrun() : Promise.resolve()} />
{/if}

<style>
  .card { display: grid; gap: var(--size-3); padding: var(--size-4) var(--size-5); border: 1px solid var(--fg); border-radius: var(--radius-md); box-shadow: 6px 6px 0 var(--card-shadow); background: var(--bg-app); min-width: 0; }
  .top { display: flex; flex-wrap: wrap; align-items: start; justify-content: space-between; gap: var(--size-3); }
  .kick, .line { color: var(--fg-muted); }
  .ttl { margin: var(--size-1) 0 0; }
  p { margin: 0; }
  .warn { color: var(--fg-warning-strong); }
  .est { display: grid; gap: var(--size-1); padding: var(--size-3) 0; border-top: 1px solid var(--border-subtle); border-bottom: 1px solid var(--border-subtle); }
  .rules { display: grid; gap: var(--size-1); margin: 0; padding-left: var(--size-4); }
  .go { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-3); }
  @media (width < 640px) { .card { padding: var(--size-4); } }
</style>
