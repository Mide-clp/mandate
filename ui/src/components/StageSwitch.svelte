<!--
  StageSwitch: the on and off switch of one pipeline section.
  The switch shows On while the section runs. A click does not change the switch.
  The click opens the confirm dialog with the words of the core: what stops, what keeps running, what waits behind it.
  The switch changes when the core answers.
  The state line and what waits behind it are next to the name. Thus colour is not the only sign of the state.
  The state line is Running, Paused by you at 14:02 UTC, or Held (when all is paused or the app is stopped).
  The switch word is Running or Paused on each row, the same as the state line. Thus the row and its switch agree.
  Variants:
    row: a line in the Controls overview (name, state, what waits, the switch).
    banner: the strip at the top of a stage page (a glyph, the sentence, what waits, the switch). Paused gives it the warning tint.
  With view null, it renders a skeleton line. With error, it says that it cannot read the switch.
  A stage at its daily AI budget still shows Running on its switch, because nobody paused it.
  Next to its name, it says "Waiting for budget until 00:00 UTC (1:00 pm NZ)".
  This uses the info tone, with a clock in the banner. Thus it does not look paused.
  A stage that is off by default (view.off with paused: Themes until you turn it on) shows Off, with no tint.
  Its switch turns it on. If you turn it off again, it is a usual pause with who and when.
  Props: view (StageView from GET /api/controls), variant, help (show the help line of the stage), onset(paused)
  returns a promise (the dialog stays open and shows the API refusal when it rejects), error, children (a line below
  what waits: Controls puts the budget meter of the stage there, and the daily cap on the Pause everything banner).
  Hooks: [data-component="StageSwitch"][data-stage][data-paused][data-held][data-budget], [data-switch] on the control.
-->
<script lang="ts" module>
  /** The dialog for the next change, in the words of the app. */
  export type ConfirmCopy = { kind: string; title: string; body: string; confirm: string; back_out: string };
  /** One section that can be switched, as the controls API of an app describes it. */
  export type SwitchView = {
    key: string; label: string; help: string; paused: boolean; by?: string; at?: string; note?: string; off?: boolean; held?: string;
    queued: number | null; behind: string; state: string; confirm: ConfirmCopy; at_budget?: boolean; waiting?: string;
  };
</script>

<script lang="ts">
  import type { Snippet } from 'svelte';
  import ConfirmDialog from './ConfirmDialog.svelte';
  import Glyph from './Glyph.svelte';
  import Skeleton from './Skeleton.svelte';

  let { view, variant = 'row', help = false, onset, error, children }: {
    view: SwitchView | null | undefined; variant?: 'row' | 'banner'; help?: boolean; onset: (paused: boolean) => Promise<unknown>; error?: string;
    children?: Snippet;
  } = $props();
  let open = $state(false);
  const running = $derived(!!view && !view.paused);
  /** At its daily budget, and nothing else holds it: waiting, not paused. */
  const budgetWait = $derived(!!view && !view.paused && !view.held && !!view.at_budget);
  const name = $derived(view ? (view.key === 'all' ? 'Everything' : view.label) : '');
  /** Off: a stage whose switch was never turned on (Themes, off by default). It is not a pause: no warning tint, the word Off. */
  const off = $derived(!!view?.off && !!view?.paused);
  const sentence = $derived.by(() => {
    if (!view) return '';
    if (off) return `${name} is off`;
    if (view.paused) return `${name} is paused`;
    if (view.held) return `${name} is held`;
    if (budgetWait) return `${name} is waiting for budget`;
    return `${name} is running`;
  });
  const stateLine = $derived(view ? (view.held && !view.paused ? view.held : view.state) : '');
  /** The banner does not repeat a state that its sentence already gives. It adds only who and when (paused) or why (held). */
  const bannerState = $derived(!view ? '' : view.paused || view.held ? stateLine : budgetWait ? (view.waiting ?? stateLine) : view.key === 'all' ? 'Each section follows its own switch.' : '');
</script>

{#if !view}
  <div class="ss" data-component="StageSwitch" data-variant={variant} aria-busy={error ? undefined : 'true'}>
    {#if error}<p class="t-secondary muted">This switch cannot be read: {error}.</p>{:else}<Skeleton lines={1} />{/if}
  </div>
{:else}
  <div class="wrap">
  <div class="ss" class:banner={variant === 'banner'} data-component="StageSwitch" data-variant={variant} data-stage={view.key}
    data-paused={view.paused && !off ? 'true' : 'false'} data-off={off ? 'true' : undefined} data-held={view.held && !view.paused ? 'true' : undefined} data-budget={budgetWait ? 'true' : undefined}>
    {#if variant === 'banner'}<span class="mark" aria-hidden="true"><Glyph name={off ? 'circle-minus' : view.paused ? 'pause' : view.held ? 'hand' : budgetWait ? 'clock' : 'play'} size={20} /></span>{/if}
    <div class="words">
      {#if variant === 'banner'}
        <p class="t-body head"><b>{sentence}.</b> {#if bannerState}<span class="state">{bannerState}</span>{/if}</p>
      {:else}
        <p class="t-body head"><b>{name}</b>{#if view.paused || view.held || budgetWait} <span class="t-secondary state">{stateLine}</span>{/if}</p>
      {/if}
      {#if help}<p class="t-secondary sub">{view.help}</p>{/if}
      <p class="t-secondary sub behind">{view.behind}{#if view.note}<span class="note"> · {view.note}</span>{/if}</p>
      {@render children?.()}
    </div>
    <button type="button" class="switch" role="switch" aria-checked={running} data-switch={view.key}
      aria-label={`${name}: ${running ? 'running' : off ? 'off' : 'paused'}. ${running ? 'Pause' : off ? 'Turn on' : 'Resume'} it`} onclick={() => (open = true)}>
      <span class="t-label word" aria-hidden="true">{running ? 'Running' : off ? 'Off' : 'Paused'}</span>
      <span class="track" aria-hidden="true"><span class="thumb"></span></span>
    </button>
  </div>
  </div>
  {#if error}<p class="t-caption err" role="status">{error}</p>{/if}
  <ConfirmDialog bind:open key={`stage-${view.key}`} kind={view.confirm.kind} title={view.confirm.title} body={view.confirm.body}
    backOut={view.confirm.back_out} confirm={view.confirm.confirm} variant={view.paused ? 'primary' : 'neutral'}
    pendingLabel={off ? 'Turning on...' : view.paused ? 'Resuming...' : 'Pausing...'} onconfirm={() => onset(!view.paused)} />
{/if}

<style>
  .wrap { container-type: inline-size; }
  .ss { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: center; column-gap: var(--size-4); padding: var(--size-3) 0; border-bottom: 1px solid var(--border-subtle); }
  .ss p { margin: 0; }
  .words { display: grid; gap: 2px; min-width: 0; }
  .head b { font-weight: 500; }
  .state, .sub { color: var(--fg-muted); }
  .head .state { margin-inline-start: var(--size-1); }
  .ss[data-paused="true"] .state { color: var(--fg-warning); }
  .ss[data-held="true"] .state { color: var(--fg-warning); }
  .ss[data-budget="true"] .state { color: var(--fg-info); }
  .note { color: var(--fg-muted); }
  .muted { color: var(--fg-muted); }
  .err { margin: var(--size-1) 0 0; color: var(--fg-danger); }

  .banner { grid-template-columns: auto minmax(0, 1fr) auto; padding: var(--size-3) var(--size-4); border: 1px solid var(--border-subtle); border-radius: var(--radius-lg); background: var(--bg-subtle); }
  .banner[data-paused="true"], .banner[data-held="true"] { background: var(--bg-warning-subtle); border-color: var(--border-warning-subtle); }
  .banner .state { color: var(--fg-muted); }
  .mark { display: grid; place-items: center; width: var(--size-8); height: var(--size-8); border-radius: var(--radius-pill); background: var(--bg-element); color: var(--fg); }
  .banner[data-paused="true"] .mark, .banner[data-held="true"] .mark { background: var(--bg-warning); color: var(--fg-warning-strong); }
  .banner[data-budget="true"] { background: var(--bg-info-subtle); border-color: var(--border-info-subtle); }
  .banner[data-budget="true"] .mark { background: var(--bg-info); color: var(--fg-info-strong); }

  .switch { display: inline-flex; align-items: center; gap: var(--size-2); min-height: var(--size-8); padding: 0 0 0 var(--size-2); background: none; border: 0; border-radius: var(--radius-pill); color: var(--fg); cursor: pointer; }
  .switch:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .word { min-width: 7ch; text-align: right; color: var(--fg-muted); }
  .switch[aria-checked="true"] .word { color: var(--fg); }
  .switch[aria-checked="false"] .word { color: var(--fg-warning); }
  .ss[data-off="true"] .switch .word { color: var(--fg-muted); }
  .track { position: relative; display: inline-flex; align-items: center; width: 44px; height: var(--size-6); padding: 2px; border-radius: var(--radius-pill); border: 1px solid var(--border); background: var(--bg-subtle); }
  .switch[aria-checked="true"] .track { background: var(--fg); border-color: var(--fg); }
  .thumb { display: block; width: var(--size-4); height: var(--size-4); border-radius: var(--radius-pill); background: var(--fg-muted); }
  .switch[aria-checked="true"] .thumb { transform: translateX(20px); background: var(--bg-app); }
  @media (hover: hover) { .switch:hover .track { border-color: var(--border-hover); } }
  @media (prefers-reduced-motion: no-preference) { .thumb { transition: transform var(--motion-fast) var(--ease-in-place); } }
  @container (width < 480px) {
    .banner { grid-template-columns: auto minmax(0, 1fr); row-gap: var(--size-2); }
    .banner .switch { grid-column: 1 / -1; justify-self: start; padding-left: 0; }
  }
</style>
