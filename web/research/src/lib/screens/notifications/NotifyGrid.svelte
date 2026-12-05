<!--
  NotifyGrid: Settings, Alerts, "Notify me" (15 Oct 2026). One row per notification kind (core/internal/notify/kinds.go),
  grouped as the core groups them, with two switches: In app (the bell and the Notifications page show it) and Later
  channels (what a channel outside the console may send once one is connected; for the kinds the Which events alert
  setting governs, the core keeps that setting in step). Above the grid the core's sentence says whether any channel is
  connected; none is yet, so Later channels changes nothing today. A switch saves at once (rung 1) with an Undo toast
  that puts the previous value back. Hooks: [data-component="NotifyGrid"], [data-pref={kind}], [data-channel].
  Props: prefs (GET /api/notification-prefs).
-->
<script lang="ts">
  import { toast } from 'svelte-sonner';
  import Toggle from '#lib/screens/settings/controls/Toggle.svelte';
  import { usePutPrefs } from './query';
  import { SEVERITY_WORD } from './words';
  import type { NotePrefs, NotePref, PrefChange } from './api';

  let { prefs }: { prefs: NotePrefs } = $props();
  const put = usePutPrefs();
  const groups = $derived.by(() => {
    const out: { name: string; rows: NotePref[] }[] = [];
    for (const k of prefs.kinds) {
      const g = out.find((x) => x.name === k.group);
      if (g) g.rows.push(k); else out.push({ name: k.group, rows: [k] });
    }
    return out;
  });
  const word = (col: 'in_app' | 'external', on: boolean) => (col === 'in_app' ? (on ? 'shown in the console' : 'hidden from the bell and the page') : on ? 'on for later channels' : 'off for later channels');

  function set(k: NotePref, col: 'in_app' | 'external', on: boolean) {
    const change: PrefChange = { kind: k.kind, [col]: on };
    const back: PrefChange = { kind: k.kind, [col]: k[col] };
    put.mutate([change], {
      onSuccess: () => toast(`${k.label}: ${word(col, on)}.`, { duration: 7000, action: { label: 'Undo', onClick: () => put.mutate([back], {
        onSuccess: () => toast(`Undone. ${k.label} is ${word(col, k[col])} again.`), onError: (e) => toast(`Undo failed: ${(e as Error).message}.`) }) } }),
      onError: (e) => toast(`Could not save it: ${(e as Error).message}.`),
    });
  }
</script>

<div class="nm-wrap" data-component="NotifyGrid">
  <p class="t-secondary channel" data-channel={prefs.channel.connected ? 'connected' : 'none'}>
    <span class="t-label lab">{prefs.channel.connected ? 'A channel is connected' : 'No outside channel yet'}</span>
    {prefs.channel.note}
  </p>
  <table class="nm-table">
    <caption class="sr-only">Notify me: for each kind, whether it shows in the console and whether later channels may send it</caption>
    <thead>
      <tr><th scope="col" class="t-label">Kind</th><th scope="col" class="t-label col">In app</th><th scope="col" class="t-label col">Later channels</th></tr>
    </thead>
    {#each groups as g (g.name)}
      <tbody>
        <tr class="gh"><th scope="colgroup" colspan="3" class="t-label">{g.name}</th></tr>
        {#each g.rows as k (k.kind)}
          <tr data-pref={k.kind} data-in-app={k.in_app} data-external={k.external}>
            <td class="kind"><span class="kw">
              <span class="t-body name">{k.label}</span>
              <span class="t-caption muted">{SEVERITY_WORD[k.severity]}{k.help ? ` · ${k.help}` : ''}</span>
            </span></td>
            <td class="col"><Toggle label={`In app: ${k.label}`} hideLabel checked={k.in_app} onchange={(v) => set(k, 'in_app', v)} unavailable={put.isPending ? 'Saving.' : undefined} /></td>
            <td class="col"><Toggle label={`Later channels: ${k.label}`} hideLabel checked={k.external} onchange={(v) => set(k, 'external', v)} unavailable={put.isPending ? 'Saving.' : undefined} /></td>
          </tr>
        {/each}
      </tbody>
    {/each}
  </table>
</div>

<style>
  .nm-wrap { display: grid; gap: var(--size-3); min-width: 0; }
  .channel { display: grid; gap: var(--size-1); margin: 0; padding: var(--size-3) var(--size-4); border: 1px solid var(--border-subtle); border-left: 3px solid var(--fg-muted); border-radius: var(--radius-md); }
  .channel[data-channel="connected"] { border-left-color: var(--fg-success); }
  .lab, .muted { color: var(--fg-muted); }
  .nm-table { width: 100%; border-collapse: collapse; }
  th, td { padding: var(--size-2) 0; text-align: left; vertical-align: middle; border-bottom: 1px solid var(--border-subtle); }
  thead th { color: var(--fg-muted); font-weight: 500; border-bottom: 1px solid var(--fg); }
  .col { width: 132px; padding-left: var(--size-3); }
  .gh th { padding-top: var(--size-4); color: var(--fg); border-bottom: 1px solid var(--border); }
  .kw { display: grid; gap: 2px; min-width: 0; }
  .name { overflow-wrap: anywhere; }
  @media (width < 640px) { .col { width: 96px; } }
</style>
