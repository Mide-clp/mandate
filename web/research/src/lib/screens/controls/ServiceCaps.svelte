<!--
  ServiceCaps: the AI services beside the stage budgets in Controls (13 Oct 2026; the operator saw Deep research with
  budget left while DeepSeek's own $2.00 cap held six deep dives, and asked Controls to show service caps). One compact
  row per service: its name and switch word (On, Off, At its cap), the core's line ("Over its own $2.00 daily cap until
  00:00 UTC (1:00 pm NZ)"), a small meter of today's spend against its own daily cap with the core's words beside it,
  the month against a monthly cap when one is set, and the credit the service reports. Change edits the daily cap in
  place, then the designed confirm names the old and new cap; it writes PUT /api/settings/providers/{id}, the same API
  as the AI services page. Signed out, Change asks for the sign-in first. Turning a service on or off stays on the AI
  services page (linked), so this section never flips a switch.
  Under the services, whether a step moves to another AI service when one reaches its cap (the setting ai_fallback,
  changed in Settings), and each step's effective chain now in the core's words: "Research runs on Gemini 3.8 Flash:
  DeepSeek reached its cap and Anthropic is off.", then (not compact) the services in the order they are tried, each
  with its state (runs now, backup, at its cap, off, off for this step, cannot do it) and whether the automatic fallback
  added it.
  Props: services (ServiceCap[]), resets (the core's reset words), compact (no help line, no chain lists), onnavigate,
  fallback (the setting, undefined from an older core), chains (StepChain[]).
  Hooks: [data-component="ServiceCaps"], [data-service=<id>][data-state], [data-act="cap-edit"], [data-cap-input],
  [data-fallback], [data-chain=<task>], [data-link-state].
-->
<script lang="ts">
  import { toast } from 'svelte-sonner';
  import { createMutation, useQueryClient } from '@tanstack/svelte-query';
  import Button from '#lib/components/Button.svelte';
  import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
  import { session } from '#lib/api/session.svelte';
  import { putService } from '#lib/api/settings';
  import { keys } from '#lib/query/keys';
  import { money, type ChainLink, type ServiceCap, type StepChain } from './api';
  import { parseUsd } from './budget';

  let { services, resets, compact = false, onnavigate, fallback, chains = [] }: {
    services: ServiceCap[]; resets?: string; compact?: boolean; onnavigate?: () => void; fallback?: boolean; chains?: StepChain[];
  } = $props();
  /** A link's state in a few words. */
  function linkWord(l: ChainLink): string {
    const auto = l.auto ? ', added automatically' : '';
    switch (l.state) {
      case 'runs': return `runs now${auto}`;
      case 'ready': return `backup${auto}`;
      case 'off': return 'off';
      case 'row_off': return 'off for this step';
      default: return l.why ?? l.state;
    }
  }
  const uid = $props.id();
  const qc = useQueryClient();
  const write = createMutation(() => ({
    mutationFn: ({ id, usd, reason }: { id: string; usd: number; reason: string }) => putService(id, { daily_cap_usd: String(usd), reason }),
    onSettled: () => {
      for (const k of [['controls'], keys.settings.all(), keys.job.all(), keys.needs_you.all(), ['stages'], ['signoff']]) qc.invalidateQueries({ queryKey: k });
    },
  }));

  const WORD: Record<ServiceCap['state'], string> = { on: 'On', off: 'Off', daily_cap: 'At its cap', monthly_cap: 'At its cap' };
  let editing = $state<string | null>(null);
  let text = $state('');
  let error = $state('');
  let open = $state(false);
  const svc = $derived(services.find((s) => s.provider === editing) ?? null);
  const next = $derived(parseUsd(text));
  const was = $derived(svc?.daily_cap_usd ?? null);
  const body = $derived(svc ? `Spent today ${money(svc.spent_today_usd)}. Applies from the next AI session; jobs waiting for ${svc.name}'s cap can start once it has room. The daily cap and the stage budgets still apply.${svc.state === 'off' ? ` ${svc.name} is off, so nothing goes to it until you turn it on.` : ''}` : '');

  async function start(s: ServiceCap) {
    if (session.known && !session.signedIn && !(await session.requestSignIn())) return;
    text = s.daily_cap_usd !== null ? s.daily_cap_usd.toFixed(2) : '';
    error = '';
    editing = s.provider;
  }
  const focusOnOpen = (el: HTMLInputElement) => { el.focus(); el.select(); };
  function cancel() { editing = null; error = ''; }
  function ask() {
    if (next === null || next <= 0) { error = 'A dollar amount above $0, like 3.00. To stop using a service, turn it off on the AI services page.'; return; }
    if (next > 10000) { error = 'A service can be given at most $10,000 a day.'; return; }
    if (was !== null && Math.abs(next - was) < 1e-9) { cancel(); return; }
    error = '';
    open = true;
  }
  async function save() {
    if (!svc || next === null) throw new Error(error || 'Nothing to save.');
    const name = svc.name;
    const reason = `Controls: ${name}'s daily cap ${was === null ? 'set to' : `from ${money(was)} to`} ${money(next)}`;
    await write.mutateAsync({ id: svc.provider, usd: next, reason });
    editing = null;
    toast(`${name}: its own cap is ${money(next)} a day.`);
  }
  function onkey(e: KeyboardEvent) {
    if (e.key === 'Enter') { e.preventDefault(); ask(); }
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); cancel(); }
  }
</script>

<section class="sc" data-component="ServiceCaps" aria-labelledby={`${uid}-h`}>
  <h3 class="t-label head" id={`${uid}-h`}>AI services</h3>
  {#if !compact}<p class="t-secondary help">{`Each service has its own daily cap across every stage. A stage with budget left still waits when every service its jobs can use is off or at its cap.${resets ? ` Caps reset at ${resets}.` : ''}`}</p>{/if}
  <ul class="rows">
    {#each services as s (s.provider)}
      <li class="row" data-service={s.provider} data-state={s.state}>
        <p class="top"><b class="name">{s.name}</b><span class="t-caption word" data-word>{WORD[s.state]}</span></p>
        <p class="t-secondary line" data-line>{s.line}</p>
        {#if editing === s.provider}
          <div class="edit">
            <label class="t-secondary field" for={`${uid}-${s.provider}`}>Daily cap</label>
            <span class="in-wrap">
              <span class="t-data cur" aria-hidden="true">$</span>
              <input id={`${uid}-${s.provider}`} {@attach focusOnOpen} class="in t-data" inputmode="decimal" autocomplete="off" bind:value={text} onkeydown={onkey}
                aria-invalid={error ? 'true' : undefined} aria-describedby={error ? `${uid}-err` : undefined} data-cap-input={s.provider} />
            </span>
            <span class="t-secondary per">a day</span>
            <span class="acts">
              <Button size="sm" variant="primary" onclick={ask} data-act="cap-save">Save</Button>
              <Button size="sm" variant="ghost" onclick={cancel} data-act="cap-cancel">Cancel</Button>
            </span>
          </div>
          {#if error}<p class="t-caption err" id={`${uid}-err`} role="alert">{error}</p>{/if}
        {:else}
          <div class="fig">
            {#if s.used !== null}<span class="meter" aria-hidden="true"><i style:width={`${s.used * 100}%`}></i></span>{/if}
            <span class="t-secondary spent" data-spent>{s.spent}</span>
            <Button size="sm" variant="link" onclick={() => start(s)} data-act="cap-edit" aria-label={`Change ${s.name}'s daily cap`}>Change</Button>
          </div>
          {#if s.month || s.credit_text}
            <p class="t-caption more">{[s.month, s.credit_text].filter(Boolean).join(' · ')}</p>
          {/if}
        {/if}
      </li>
    {/each}
  </ul>
  {#if fallback !== undefined}
    <p class="t-secondary fb" data-fallback={fallback ? 'on' : 'off'}>
      Move to another AI service when one reaches its cap: <b>{fallback ? 'on' : 'off'}</b>.
      {fallback ? 'A step whose own list has no service with room moves to another one that can do it, at the same tier, while the daily cap and its stage budget have room.' : 'A step waits when every service in its own list is at its cap or off.'}
      <a class="u" href="/research/platform/settings#research" onclick={() => onnavigate?.()}>Change it in Settings</a>
    </p>
  {/if}
  {#if chains.length}
    <h4 class="t-label head" id={`${uid}-c`}>Which AI runs each step now</h4>
    <ul class="chains" aria-labelledby={`${uid}-c`}>
      {#each chains as c (c.task)}
        <li class="chain" data-chain={c.task} data-runs={c.runs >= 0 ? 'true' : 'false'}>
          <p class="t-secondary csent" data-chain-sentence>{c.sentence}</p>
          {#if !compact}
            <ol class="links" aria-label={`${c.label}, tried in this order`}>
              {#each c.links as l, i (`${l.provider}/${l.model}/${i}`)}
                <li class="t-caption lk" data-link-state={l.state} data-auto={l.auto ? 'true' : undefined}><span class="n">{i + 1}</span> <span class="ln">{l.name}</span> <span class="lw">{linkWord(l)}</span></li>
              {/each}
            </ol>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
  <p class="t-secondary foot"><a class="u" href="/research/platform/settings#ai-services" onclick={() => onnavigate?.()}>Turn services on or off in Settings</a></p>
</section>

{#if svc}
  <ConfirmDialog bind:open key={`cap-${svc.provider}`} kind="AI SERVICE" title={`Set ${svc.name}'s daily cap to ${money(next)}?`} {body}
    rows={[{ label: `${svc.name}, a day`, value: `${was === null ? 'no cap of its own' : money(was)} to ${money(next)}` }]}
    backOut={was === null ? 'Keep no cap' : `Keep ${money(was)}`} confirm={`Set ${money(next)} a day`} variant="primary" pendingLabel="Saving..." onconfirm={save} />
{/if}

<style>
  .sc { display: grid; gap: var(--size-2); min-width: 0; }
  .sc p { margin: 0; }
  .head { margin: 0; color: var(--fg-muted); }
  .help, .foot { color: var(--fg-muted); text-wrap: pretty; }
  .rows { margin: 0; padding: 0; list-style: none; border-top: 1px solid var(--border-subtle); }
  .row { display: grid; gap: 2px; padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); min-width: 0; }
  .top { display: flex; align-items: baseline; gap: var(--size-2); }
  .name { font-weight: 500; }
  .word { color: var(--fg-muted); }
  .row:is([data-state="daily_cap"], [data-state="monthly_cap"]) .word { color: var(--fg-warning-strong); }
  .line { color: var(--fg-muted); text-wrap: pretty; }
  .row:is([data-state="daily_cap"], [data-state="monthly_cap"]) .line { color: var(--fg); }
  .fig { display: flex; flex-wrap: wrap; align-items: center; column-gap: var(--size-3); row-gap: var(--size-1); min-width: 0; }
  .meter { position: relative; flex: none; width: 72px; height: 4px; border-radius: var(--radius-pill); background: var(--border-subtle); overflow: hidden; }
  .meter i { position: absolute; inset: 0 auto 0 0; border-radius: inherit; background: var(--fg); }
  .row:is([data-state="daily_cap"], [data-state="monthly_cap"]) .meter i { background: var(--fg-warning); }
  .spent { color: var(--fg-muted); font-variant-numeric: tabular-nums; }
  .more { color: var(--fg-muted); }
  .edit { display: flex; flex-wrap: wrap; align-items: center; column-gap: var(--size-2); row-gap: var(--size-2); }
  .field, .per { color: var(--fg-muted); }
  .in-wrap { display: inline-flex; align-items: center; height: var(--size-8); padding: 0 var(--size-2); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); }
  .in-wrap:focus-within { outline: 2px solid var(--ring); outline-offset: 1px; }
  .cur { color: var(--fg-muted); margin-inline-end: 2px; }
  .in { width: 7ch; border: 0; padding: 0; background: none; color: var(--fg); font: inherit; outline: none; }
  .acts { display: inline-flex; align-items: center; gap: var(--size-1); }
  .err { color: var(--fg-danger); }
  .u { color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; }
  .fb { color: var(--fg-muted); text-wrap: pretty; }
  .fb b { color: var(--fg); font-weight: 500; }
  .chains { margin: 0; padding: 0; list-style: none; border-top: 1px solid var(--border-subtle); }
  .chain { display: grid; gap: 2px; padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); min-width: 0; }
  .csent { color: var(--fg); text-wrap: pretty; }
  .chain[data-runs="false"] .csent { color: var(--fg-warning-strong); }
  .links { display: flex; flex-wrap: wrap; column-gap: var(--size-3); row-gap: 2px; margin: 0; padding: 0; list-style: none; }
  .lk { color: var(--fg-muted); }
  .lk .n { font-variant-numeric: tabular-nums; }
  .lk[data-link-state="runs"] .ln { color: var(--fg); font-weight: 500; }
  .lk[data-link-state="runs"] .lw { color: var(--fg-success); }
  .lk:is([data-link-state="daily_cap"], [data-link-state="monthly_cap"]) .lw { color: var(--fg-warning-strong); }
  @media (width < 1024px) { .in-wrap { height: var(--row-touch); } }
</style>
