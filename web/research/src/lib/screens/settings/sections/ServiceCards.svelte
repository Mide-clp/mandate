<!--
  ServiceCards: one card per AI service (Settings plan section 1). Each card says whether the service can take jobs
  and why not, shows its key's presence (never the key), when it last worked and its last error, the credit the
  service reports where it reports one (DeepSeek), and today's spend against its own cap as a dial that sweeps in.
  The switch turns the service off at once (the worker sends it nothing from the next request; Undo puts it back);
  turning it on spends money, so it asks first. Caps save with Undo. "Check for new models" asks the service for its
  list (read only). Cards are Newsprint cards (fx-card) and rise in as they scroll into view.
  Props: services (ServiceCard[]), dailyBudget (USD a day, for a service with no cap of its own).
-->
<script lang="ts">
  import { toast } from 'svelte-sonner';
  import Button from '#lib/components/Button.svelte';
  import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
  import RelativeTime from '#lib/components/RelativeTime.svelte';
  import { reveal } from '#lib/motion/reveal';
  import { formatUsd } from '#lib/money';
  import Toggle from '../controls/Toggle.svelte';
  import { useSettingsWrite } from '../write';
  import { putService, refreshCatalog, NO_AI, type ServiceCard } from '#lib/api/settings';
  import { ApiError } from '#lib/api';

  let { services, dailyBudget }: { services: ServiceCard[]; dailyBudget: number | null } = $props();
  const w = useSettingsWrite();

  const STATE: Record<string, string> = { usable: 'Taking jobs', off: 'Off', cooldown: 'Paused', over_cap: 'Over its cap', no_key: 'No key' };
  const cap = (s: ServiceCard) => (s.daily_cap_usd ? Number(s.daily_cap_usd) : dailyBudget ?? 0);
  const used = (s: ServiceCard) => { const c = cap(s); return c > 0 ? Math.max(0, Math.min(1, Number(s.spent_today) / c)) : 0; };

  let errors = $state<Record<string, string>>({});
  let busy = $state<Record<string, boolean>>({});
  let confirmOn = $state<ServiceCard | null>(null);
  let confirmOpen = $state(false);

  async function setEnabled(s: ServiceCard, on: boolean) {
    errors[s.provider] = '';
    if (on) { confirmOn = s; confirmOpen = true; return; }
    const last = services.every((x) => x.provider === s.provider || !x.enabled);
    const r = await w.run(() => putService(s.provider, { enabled: false, reason: 'turned off in Settings' }),
      last ? `${s.name} is off. ${NO_AI}` : `${s.name} is off. Nothing is sent to it; each job uses the next AI in its list.`, `Undone. ${s.name} is on again.`);
    if (!r.ok) errors[s.provider] = r.error;
  }
  async function turnOn() {
    const s = confirmOn;
    if (!s) return;
    const r = await w.run(() => putService(s.provider, { enabled: true }), `${s.name} is on. Jobs can use it from the next AI session.`, `Undone. ${s.name} is off again.`);
    if (!r.ok) { errors[s.provider] = r.error; throw new Error(r.error); }
  }

  // Caps: the card's values until the user types; only edits are held here, saved together.
  type Caps = { daily: string; monthly: string; most: string };
  let edits = $state<Record<string, Partial<Caps>>>({});
  const fromCard = (s: ServiceCard): Caps => ({ daily: s.daily_cap_usd ? Number(s.daily_cap_usd).toFixed(2) : '', monthly: s.monthly_cap_usd ? Number(s.monthly_cap_usd).toFixed(2) : '', most: s.max_concurrent ? String(s.max_concurrent) : '' });
  const capsOf = (s: ServiceCard): Caps => ({ ...fromCard(s), ...(edits[s.provider] ?? {}) });
  const edit = (p: string, k: keyof Caps, v: string) => { edits[p] = { ...(edits[p] ?? {}), [k]: v }; };
  const money = (t: string) => /^\d+(\.\d{1,2})?$/.test(t.trim().replace(/^\$/, ''));
  async function saveCaps(s: ServiceCard) {
    const c = capsOf(s);
    errors[s.provider] = '';
    if ((c.daily && !money(c.daily)) || (c.monthly && !money(c.monthly))) { errors[s.provider] = 'Enter caps in USD with up to two decimals, or leave them empty for no cap.'; return; }
    if (c.most && !/^\d+$/.test(c.most.trim())) { errors[s.provider] = 'Most sessions at once is a whole number, or empty for no limit.'; return; }
    busy[s.provider] = true;
    const body = {
      ...(c.daily ? { daily_cap_usd: c.daily.replace(/^\$/, '') } : { clear_daily_cap: true }),
      ...(c.monthly ? { monthly_cap_usd: c.monthly.replace(/^\$/, '') } : { clear_monthly_cap: true }),
      ...(c.most ? { max_concurrent: Number(c.most) } : { clear_max_concurrent: true }),
    };
    const r = await w.run(() => putService(s.provider, body), `${s.name}'s caps saved: ${c.daily ? `${formatUsd(c.daily)} a day` : 'no daily cap'}, ${c.monthly ? `${formatUsd(c.monthly)} a month` : 'no monthly cap'}, ${c.most ? `${c.most} at once` : 'no limit at once'}.`);
    busy[s.provider] = false;
    if (r.ok) delete edits[s.provider];
    else errors[s.provider] = r.error;
  }
  async function check(s: ServiceCard) {
    busy[`m-${s.provider}`] = true;
    try {
      const { results } = await refreshCatalog(s.provider);
      const r = results[0];
      if (!r) toast(`${s.name} was not asked.`);
      else if (r.skipped) toast(`${s.name} was checked a moment ago.`);
      else if (r.error) toast(`${s.name} did not answer: ${r.error}`);
      else toast(`${s.name} lists ${r.models} models${r.new ? `, ${r.new} new` : ''}${r.gone ? `, ${r.gone} gone` : ''}.`);
      await w.refresh();
    } catch (e) { toast(`Could not check: ${e instanceof ApiError ? e.message : 'no connection'}.`); }
    busy[`m-${s.provider}`] = false;
  }
  const ring = (v: number) => `${(v * 100).toFixed(1)} 100`;
</script>

{#if services.length && services.every((s) => !s.enabled)}
  <p class="t-body alloff" role="status" data-all-off>{NO_AI}</p>
{/if}
<div class="cards" data-component="ServiceCards">
  {#each services as s, i (s.provider)}
    {@const u = used(s)}
    {@const c = capsOf(s)}
    <article class="card fx-card" data-service={s.provider} data-state={s.state} aria-labelledby={`svc-${s.provider}`} {@attach reveal(i)}>
      <header class="head">
        <div class="title">
          <h3 class="t-h2 name" id={`svc-${s.provider}`}>{s.name}</h3>
          <p class="t-label state" data-state={s.state}><span class="dot" aria-hidden="true"></span>{STATE[s.state] ?? s.state}</p>
        </div>
        <Toggle label={`Use ${s.name}`} hideLabel checked={s.enabled} onchange={(v) => setEnabled(s, v)} />
      </header>
      <p class="t-secondary why">{s.why}</p>

      <div class="dialrow">
        <svg class="dial" viewBox="0 0 42 42" role="img" aria-label={`${formatUsd(s.spent_today)} spent today of ${s.daily_cap_usd ? `its own cap of ${formatUsd(s.daily_cap_usd)}` : `the ${formatUsd(String(dailyBudget ?? 0))} daily budget`}`}>
          <circle class="track" cx="21" cy="21" r="15.9155" />
          <circle class="val" cx="21" cy="21" r="15.9155" pathLength="100" stroke-dasharray={ring(u)} data-over={u >= 1 ? 'true' : undefined} />
        </svg>
        <dl class="facts">
          <div><dt>Spent today</dt><dd class="t-data">{formatUsd(s.spent_today)}{s.daily_cap_usd ? ` of ${formatUsd(s.daily_cap_usd)}` : ''}</dd></div>
          <div><dt>This month</dt><dd class="t-data">{formatUsd(s.spent_month)}{s.monthly_cap_usd ? ` of ${formatUsd(s.monthly_cap_usd)}` : ''}</dd></div>
          {#if s.credit}
            <div data-credit><dt>Credit left</dt><dd class="t-data">{s.credit.balances.map((b) => `${b.total} ${b.currency}`).join(', ') || 'not known'}{s.credit.available ? '' : ' · the service says calls cannot go through'}</dd></div>
          {/if}
        </dl>
      </div>

      <dl class="facts small">
        <div><dt>Key</dt><dd>{s.key === 'present' ? 'Present' : s.key === 'missing' ? 'Missing' : 'Not reported yet'}{s.key_reported_by ? ` (seen by the ${s.key_reported_by})` : ''}</dd></div>
        <div><dt>Last worked</dt><dd>{#if s.last_success}<RelativeTime at={s.last_success} />{:else}Not yet{/if}</dd></div>
        {#if s.last_error}<div><dt>Last error</dt><dd class="err-text" title={s.last_error}>{s.last_error}</dd></div>{/if}
        <div><dt>Models listed</dt><dd>{s.models}{#if s.catalog_checked_at} · checked <RelativeTime at={s.catalog_checked_at} />{/if}</dd></div>
      </dl>

      <fieldset class="caps">
        <legend class="t-label">Its own limits</legend>
        <label><span class="t-caption">A day (USD)</span><input class="in t-data" inputmode="decimal" placeholder="No cap" value={c.daily} oninput={(e) => edit(s.provider, 'daily', e.currentTarget.value)} /></label>
        <label><span class="t-caption">A month (USD)</span><input class="in t-data" inputmode="decimal" placeholder="No cap" value={c.monthly} oninput={(e) => edit(s.provider, 'monthly', e.currentTarget.value)} /></label>
        <label><span class="t-caption">Sessions at once</span><input class="in t-data" inputmode="numeric" placeholder="No limit" value={c.most} oninput={(e) => edit(s.provider, 'most', e.currentTarget.value)} /></label>
      </fieldset>
      {#if errors[s.provider]}<p class="t-caption err" role="alert">{errors[s.provider]}</p>{/if}
      <div class="acts">
        <Button size="sm" pending={busy[s.provider]} pendingLabel="Saving..." onclick={() => saveCaps(s)}>Save limits</Button>
        <Button size="sm" variant="link" pending={busy[`m-${s.provider}`]} pendingLabel="Asking..." onclick={() => check(s)}>Check for new models</Button>
      </div>
    </article>
  {/each}
</div>

{#if confirmOn}
  <ConfirmDialog bind:open={confirmOpen} key="service-on" kind="AI SERVICE" title={`Turn ${confirmOn.name} back on?`}
    body={`Jobs can send work to ${confirmOn.name} again from the next AI session, and it can spend money${confirmOn.daily_cap_usd ? `, up to ${formatUsd(confirmOn.daily_cap_usd)} a day` : ' within the daily budget'}.`}
    confirm={`Turn ${confirmOn.name} on`} variant="primary" pendingLabel="Turning on..." onconfirm={turnOn} />
{/if}

<style>
  .alloff { margin: var(--size-3) 0 0; padding: var(--size-3) var(--size-4); border-left: 2px solid var(--fg); background: var(--bg-subtle); max-width: 72ch; }
  .cards { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-5); padding-top: var(--size-3); }
  @media (width < 1200px) { .cards { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
  @media (width < 640px) { .cards { grid-template-columns: minmax(0, 1fr); } }
  .card { display: grid; align-content: start; gap: var(--size-3); padding: var(--size-4); border-radius: var(--radius-lg); min-width: 0; }
  .head { display: flex; align-items: flex-start; justify-content: space-between; gap: var(--size-3); }
  .title { display: grid; gap: 2px; min-width: 0; }
  .name { margin: 0; }
  .state { margin: 0; display: inline-flex; align-items: center; gap: 6px; color: var(--fg-muted); }
  .dot { width: 8px; height: 8px; border-radius: var(--radius-pill); background: var(--fg-muted); }
  .state[data-state="usable"] { color: var(--fg-success); }
  .state[data-state="usable"] .dot { background: var(--fg-success); }
  .state:is([data-state="cooldown"], [data-state="over_cap"], [data-state="no_key"]) { color: var(--fg-danger); }
  .state:is([data-state="cooldown"], [data-state="over_cap"], [data-state="no_key"]) .dot { background: var(--fg-danger); }
  .card[data-state="off"] .name { color: var(--fg-muted); }
  .why { margin: 0; color: var(--fg-muted); }
  .dialrow { display: grid; grid-template-columns: 64px minmax(0, 1fr); align-items: center; gap: var(--size-3); }
  .dial { width: 64px; height: 64px; rotate: -90deg; }
  .track { fill: none; stroke: var(--border-subtle); stroke-width: 5; }
  .val { fill: none; stroke: var(--fg); stroke-width: 5; stroke-linecap: round; }
  .val[data-over="true"] { stroke: var(--fg-danger); }
  .facts { margin: 0; display: grid; gap: 2px; min-width: 0; }
  .facts div { display: grid; grid-template-columns: minmax(0, 108px) minmax(0, 1fr); gap: var(--size-2); }
  .facts dt { color: var(--fg-muted); font-size: var(--text-secondary); }
  .facts dd { margin: 0; min-width: 0; overflow-wrap: anywhere; }
  .facts.small { padding-top: var(--size-2); border-top: 1px solid var(--border-subtle); font-size: var(--text-secondary); }
  .err-text { color: var(--fg-danger); display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
  .caps { margin: 0; padding: var(--size-2) 0 0; border: 0; border-top: 1px solid var(--border-subtle); display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-2); }
  .caps legend { padding: 0; margin-bottom: var(--size-1); color: var(--fg-muted); }
  .caps label { display: grid; gap: 2px; min-width: 0; }
  .in { width: 100%; height: var(--size-8); padding: 0 var(--size-2); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg); font: inherit; min-width: 0; }
  .in:focus-visible { outline: 2px solid var(--ring); outline-offset: 1px; }
  @media (width < 1024px) { .in { height: var(--row-touch); } }
  .acts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-3); }
  .err { margin: 0; color: var(--fg-danger); }
  @media (prefers-reduced-motion: no-preference) {
    .card:global([data-reveal="wait"]) { opacity: 0; }
    .card:global([data-reveal="in"]) { animation: settings-rise 560ms calc(var(--i, 0) * 70ms) var(--ease-studio) both; }
    .card:global([data-reveal="in"]) .val { animation: settings-dial 900ms calc(200ms + var(--i, 0) * 70ms) var(--ease-studio) both; }
  }
  @keyframes -global-settings-dial { from { stroke-dasharray: 0 100; } }
</style>
