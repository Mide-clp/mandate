<!-- S00 Set up (HANDOFF "Changes since approval", frames F90 and F91; prototype setup.html): what a copy shows in place of
     every page while a key it needs is missing. No navigation. Each key with what it does, Added or Missing, and the one
     file to add; one action, Check again (core reads the keys folder every 2 seconds, so a key added while it runs is
     used at once). Once every needed key is in, the ready state says when the first notes are written and when the
     first results come, computed from GET /api/guide and GET /api/record, never typed. Mandate does not try a key
     before it starts, so this screen never says a key did not work. -->
<script lang="ts">
  import { api } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import type { Mode } from '$lib/types';
  import Screen from './Screen.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import StatusPill from '$lib/ui/StatusPill.svelte';
  import { hhmm, day } from '$lib/format';

  let { ready = false, onhome }: { ready?: boolean; onhome: () => void } = $props();
  let busy = $state(false);
  let starting = $state(false);
  let steps = $state<[string, string][]>([]);
  let lead = $state('');

  const keys = $derived(app.mode?.setup?.keys ?? []);
  const need = $derived(keys.filter((k) => !k.optional));
  const left = $derived(need.filter((k) => k.state !== 'added').length);
  const checked = $derived(app.mode?.setup?.checked_at ? `Last checked ${hhmm(app.mode.setup.checked_at)} UTC` : '');

  async function again() {
    busy = true;
    try {
      app.mode = await api<Mode>('/api/mode');
      starting = false;
    } catch {
      // between the setup screen and the full start, Mandate answers nothing for a moment
      starting = true;
    }
    busy = false;
  }

  const short7 = (t: Date) => day(t.toISOString()).replace(/ \d{4}$/, '');
  function dayWord(t: Date) {
    const now = new Date();
    const d0 = Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate());
    const n = Math.round((Date.UTC(t.getUTCFullYear(), t.getUTCMonth(), t.getUTCDate()) - d0) / 864e5);
    return n === 0 ? 'Today' : n === 1 ? 'Tomorrow' : short7(t);
  }
  $effect(() => {
    if (!ready) return;
    Promise.all([
      api<{ daily_check_hour: number; horizon_days: number }>('/api/guide'),
      api<{ first_notes_at?: string | null }>('/api/record')
    ]).then(([g, r]) => {
      const now = new Date();
      const at = r.first_notes_at ? new Date(r.first_notes_at) : null;
      const first = at && at > now ? at : now;
      const results = new Date(first.getTime() + g.horizon_days * 864e5);
      const check = new Date(Date.UTC(first.getUTCFullYear(), first.getUTCMonth(), first.getUTCDate() + 1, g.daily_check_hour));
      lead = at && at > now
        ? `It writes its first notes at ${hhmm(at.toISOString())} UTC${dayWord(at) === 'Today' ? '' : ` on ${short7(at)}`} and checks them every day. First results on ${short7(results)}.`
        : `It is writing its first notes now and checks them every day. First results on ${short7(results)}.`;
      steps = [
        [at && at > now ? `${dayWord(at)}, ${hhmm(at.toISOString())} UTC` : 'Now', 'First notes, on the Record as soon as they are written'],
        [`${dayWord(check)}, ${hhmm(check.toISOString())} UTC`, 'First daily check of their conditions'],
        [short7(results), 'First results: the first calls are a week old']
      ];
    }, () => (lead = 'It writes its first notes and checks them every day.'));
  });

  const verdict = $derived(ready ? 'Mandate is ready.' : `Mandate needs ${left} more ${left === 1 ? 'key' : 'keys'} before it can start.`);
  const sub = $derived(ready ? lead : starting ? 'Mandate is starting. Check again in a moment.' : 'Add each one as a file, then check again. Nothing is checked or written until they are in.');
</script>

<svelte:head><title>Set up Mandate</title></svelte:head>
<div class="frame bare setup">
  <Screen title="Set up Mandate" {verdict} {sub}>
    {#if !ready}
      <section class="sheet keys" aria-label="Keys">
        <div class="bar"><span>Keys</span><span class="faint">{need.length - left} of {need.length} added</span></div>
        {#each keys as k (k.file)}
          <div class="krow {k.state}">
            <span class="ic"><Icon name={k.state === 'added' ? 'check' : 'dot'} /></span>
            <div>
              <h3>{k.name}{#if k.optional}<span class="opt">Optional</span>{/if}</h3>
              <p>{k.does}</p>
              {#if k.state !== 'added'}<p class="file">{k.what}, in <code>{app.mode?.setup?.where ?? 'data/keys'}/{k.file}</code></p>{/if}
            </div>
            <StatusPill text={k.state === 'added' ? 'Added' : 'Missing'} kind={k.state === 'added' ? 'ok' : 'warn'} help={false} />
          </div>
        {/each}
      </section>
      <div class="how">
        <p>Each key goes in its own file, in the <code>data/keys</code> folder next to Mandate, or in the folder <code>KEYS_DIR</code> names in <code>.env</code>. A key added while Mandate runs is used at once.</p>
        <div class="acts"><button class="btn lg" disabled={busy} onclick={again}><Icon name="refresh" />Check again</button>{#if checked}<span class="faint">{checked}</span>{/if}</div>
      </div>
    {:else}
      {#if steps.length}
        <section class="sheet ready" aria-label="What happens next">
          <div class="bar"><span>What happens next</span></div>
          <ol class="dates">{#each steps as [w, what] (w)}<li><b>{w}</b><span>{what}</span></li>{/each}</ol>
        </section>
      {/if}
      <div class="how"><div class="acts"><button class="btn lg" onclick={onhome}><Icon name="right" />Go to Home</button></div></div>
    {/if}
  </Screen>
</div>

<style>
  .keys, .ready { max-width: 880px; }
  .krow { display: grid; grid-template-columns: 28px minmax(0, 1fr) auto; gap: 14px; align-items: start; padding: 16px 18px; border-top: 1px solid var(--rule); }
  .bar + .krow { border-top: 0; }
  .krow .ic { width: 28px; height: 28px; border-radius: 50%; display: grid; place-items: center; background: var(--stock); color: var(--ink-faint); }
  .krow .ic :global(svg) { width: 15px; height: 15px; }
  .krow.added .ic { background: var(--accent-tint); color: var(--accent-ink); }
  .krow.missing .ic { color: var(--warn); }
  .krow h3 { margin: 0; font: 600 16px/1.35 var(--f-form); }
  .krow p { margin: 4px 0 0; font-size: 14px; color: var(--ink-soft); line-height: 1.45; }
  .krow .file { margin-top: 8px; font-size: 13px; }
  .krow .file code, .how code { font-family: var(--f-machine); font-size: 13px; background: var(--stock); padding: 2px 6px; border-radius: 6px; color: var(--ink); }
  .krow .opt { font-weight: 400; font-size: 13px; color: var(--ink-faint); margin-left: 6px; }
  .how { max-width: 880px; margin-top: var(--s4); display: grid; gap: 10px; }
  .how p { margin: 0; font-size: 15px; }
  .how .acts { display: flex; gap: 10px; flex-wrap: wrap; align-items: center; margin-top: 4px; }
  .how .acts .faint { font-size: 13px; }
  .ready { margin-top: var(--s4); }
  .dates { list-style: none; margin: 0; padding: 4px 18px 14px; }
  .dates li { display: grid; grid-template-columns: 180px minmax(0, 1fr); gap: 12px; padding: 10px 0; border-top: 1px solid var(--rule); font-size: 14px; }
  .dates li:first-child { border-top: 0; }
  .dates span { color: var(--ink-soft); }
  @media (max-width: 1023px) {
    .krow { grid-template-columns: 28px minmax(0, 1fr); padding: 14px; }
    .krow > :global(:last-child) { grid-column: 2; justify-self: start; }
    .dates { padding: 4px 14px 12px; }
    .dates li { grid-template-columns: 1fr; gap: 2px; }
  }
</style>
