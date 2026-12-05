<!--
  MemeSources: the meme app's sources in its Settings segment. Every source the meme app reads, from its own
  GET /meme/api/sources, with who last set it. A source the retro switched off on its own numbers shows the retro's
  sentence and a "Turn back on" control: it asks for your reason (TECHNICAL 9.4: re-enabling needs one), then writes
  meme.sources.<id>.enabled true as you, with the reason as the audit note. The desk clears its switch off record on its
  next retro pass and counts only fresh evidence from then. Each source also has the exempt switch,
  meme.sources.<id>.auto_off_exempt: the retro scores it and says when it would have switched it off, but never switches
  it off. The meme app's "Disabled by expectancy" block and the switch off notice link here (#meme-sources, the Signal
  sources section this block closes; AppSegment lands on the section).
-->
<script lang="ts">
  import { createQuery, useQueryClient } from '@tanstack/svelte-query';
  import { toast } from 'svelte-sonner';
  import Button from '#lib/components/Button.svelte';
  import Skeleton from '#lib/components/Skeleton.svelte';
  import Toggle from '../controls/Toggle.svelte';
  import { apiFetch, ApiError } from '#lib/api/fetch';
  import { putSegmentKey } from '#lib/api/platform-settings';

  /** One row of the meme app's GET /api/sources, as far as this block reads it. */
  type MemeSource = {
    id: string; kind: string; label: string | null; enabled: boolean; set_by: 'you' | 'retro' | null; set_at: string | null;
    note?: string | null; auto_off_exempt?: boolean | null; reenabled_at?: string | null;
  };

  const qc = useQueryClient();
  const sourcesQ = createQuery(() => ({ queryKey: ['meme-sources'], queryFn: () => apiFetch<MemeSource[]>('/meme/api/sources') }));
  const rows = $derived(sourcesQ.data ?? []);
  const offByRetro = $derived(rows.filter((s) => !s.enabled && s.set_by === 'retro'));
  const refresh = () => Promise.all([qc.invalidateQueries({ queryKey: ['meme-sources'] }), qc.invalidateQueries({ queryKey: ['platform-settings', 'meme', 'values'] })]);

  const day = (iso: string | null | undefined) => {
    if (!iso) return 'not known';
    const d = new Date(iso);
    return Number.isNaN(d.getTime()) ? 'not known' : new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' }).format(d);
  };
  const name = (s: MemeSource) => s.label ?? s.id;
  const message = (e: unknown) => (e instanceof ApiError ? e.message : 'Could not save. Check the connection and retry.');

  // Turn back on: one open form at a time, the reason required.
  let opening = $state<string | null>(null);
  let reason = $state('');
  let busy = $state<Record<string, boolean>>({});
  let errors = $state<Record<string, string>>({});
  function open(id: string) { opening = id; reason = ''; errors[id] = ''; }
  async function turnOn(s: MemeSource) {
    const why = reason.trim();
    if (!why) { errors[s.id] = 'Say why you are turning it back on; the reason is kept with the change.'; return; }
    busy[s.id] = true;
    errors[s.id] = '';
    try {
      await putSegmentKey(`meme.sources.${s.id}.enabled`, true, undefined, why);
      opening = null;
      reason = '';
      await refresh();
      toast(`${name(s)} is back on. The retro counts only its new signals from now.`);
    } catch (e) { errors[s.id] = message(e); } finally { busy[s.id] = false; }
  }
  async function exempt(s: MemeSource, v: boolean) {
    busy[`x-${s.id}`] = true;
    errors[`x-${s.id}`] = '';
    try {
      await putSegmentKey(`meme.sources.${s.id}.auto_off_exempt`, v, undefined, v ? 'exempt from the retro switch off' : 'the retro may switch it off again');
      await refresh();
      toast(v ? `${name(s)}: the retro will never switch it off.` : `${name(s)}: the retro may switch it off again.`);
    } catch (e) { errors[`x-${s.id}`] = message(e); } finally { busy[`x-${s.id}`] = false; }
  }

  const nonce = $props.id();
</script>

<div class="group" data-group="meme-sources" data-component="MemeSources">
  <div class="g-head">
    <h4 class="t-label g-title">Turn back on and keep on</h4>
    <p class="t-secondary muted">{rows.length ? `${rows.filter((s) => s.enabled).length} of ${rows.length} on · ${offByRetro.length} switched off by the retro` : 'Meme Desk reads these'}</p>
  </div>
  {#if sourcesQ.isError}
    <p class="t-body err" role="alert">Meme Desk's sources are not answering: {message(sourcesQ.error)}</p>
  {:else if !sourcesQ.data}
    <Skeleton lines={3} />
  {:else if !rows.length}
    <p class="t-secondary muted">No source yet. Each source appears here once Meme Desk reads it.</p>
  {:else}
    {#each rows as s (s.id)}
      {@const retroOff = !s.enabled && s.set_by === 'retro'}
      <div class="row" data-source={s.id} data-retro-off={retroOff ? 'true' : 'false'}>
        <div class="text">
          <span class="t-body name">{name(s)}</span>
          <p class="t-secondary muted">{s.kind} · {s.enabled ? 'on' : 'off'}{s.set_by ? `, set by ${s.set_by === 'retro' ? 'the retro' : 'you'} ${day(s.set_at)}` : ''}{s.reenabled_at ? ` · turned back on ${day(s.reenabled_at)}` : ''}</p>
          {#if retroOff}<p class="t-secondary retro-note" data-note>{s.note ?? 'Switched off by the retro on its own numbers.'}</p>{/if}
        </div>
        <div class="ctl">
          {#if retroOff}
            {#if opening === s.id}
              <form class="reason" onsubmit={(e) => { e.preventDefault(); void turnOn(s); }}>
                <label class="t-caption" for={`${nonce}-${s.id}`}>Why turn it back on (kept with the change)</label>
                <input id={`${nonce}-${s.id}`} class="in" bind:value={reason} autocomplete="off" />
                <div class="acts">
                  <Button size="sm" variant="neutral" onclick={() => (opening = null)}>Cancel</Button>
                  <Button size="sm" variant="primary" type="submit" pending={busy[s.id]} pendingLabel="Saving..." unavailable={reason.trim() ? undefined : 'Write your reason first.'}>Turn on</Button>
                </div>
              </form>
            {:else}
              <Button size="sm" onclick={() => open(s.id)}>Turn back on</Button>
            {/if}
            {#if errors[s.id]}<p class="t-caption err" role="alert">{errors[s.id]}</p>{/if}
          {/if}
          <div class="exempt" data-exempt={s.auto_off_exempt ? 'true' : 'false'}>
            <Toggle label={`Never switch ${name(s)} off`} checked={Boolean(s.auto_off_exempt)} onchange={(v) => exempt(s, v)}
              unavailable={busy[`x-${s.id}`] ? 'Saving.' : undefined} />
            <p class="t-caption muted">The retro scores it and says when it would have switched it off, but never switches it off.</p>
            {#if errors[`x-${s.id}`]}<p class="t-caption err" role="alert">{errors[`x-${s.id}`]}</p>{/if}
          </div>
        </div>
      </div>
    {/each}
  {/if}
</div>

<style>
  .group { display: grid; gap: var(--size-2); min-width: 0; padding: var(--size-4); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); background: var(--bg-app); scroll-margin-top: var(--size-8); }
  .g-head { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: var(--size-1) var(--size-4); }
  .g-head p, .text p, .ctl p { margin: 0; }
  .g-title { margin: 0; }
  .muted { color: var(--fg-muted); }
  .row { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: var(--size-2) var(--size-6); padding: var(--size-3) 0; border-bottom: 1px solid var(--border-subtle); align-items: start; }
  @media (width < 1024px) { .row { grid-template-columns: minmax(0, 1fr); } }
  .text { display: grid; gap: 2px; min-width: 0; }
  .name { font-weight: 500; overflow-wrap: anywhere; }
  .retro-note { color: var(--fg-danger); }
  .ctl { display: grid; gap: var(--size-2); min-width: 0; justify-items: start; }
  .reason { display: grid; gap: var(--size-1); width: 100%; max-width: 420px; }
  .acts { display: flex; gap: var(--size-2); justify-content: flex-end; }
  .in { height: var(--size-8); padding: 0 var(--size-2); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg); font: inherit; min-width: 0; width: 100%; }
  .in:focus-visible { outline: 2px solid var(--ring); outline-offset: 1px; }
  @media (width < 1024px) { .in { height: var(--row-touch); } }
  .exempt { display: grid; gap: 2px; }
  .err { margin: 0; color: var(--fg-danger); }
</style>
