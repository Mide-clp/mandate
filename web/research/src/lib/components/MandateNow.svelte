<!--
  MandateNow: the side column's first answer, "is anything wrong?" (docs/design/wireframes/home.md flow step 1).
  The live state (sessions running, jobs waiting, the next look for new coins), then each AI service as a row: its
  name, Usable or Paused with the plain cause and fix, and for a paused one with work waiting the Use it now verb
  (the release decision, moved here from the queue so coins and machinery stop sharing one list). A paused service
  whose row exists keeps the queue's hooks (li[data-row="release:id"], [data-verb]) so its dialog and tests work.
  Under the services, the nightly backup: when it last finished and its size, or that it is missed or has never
  reported (GET /api/ops/backup, read only), so a lost night shows on the desk and not only in System status.
  Props: running, queued, nextAt (ISO or null), providers, releases (the release Decision rows), pending, onverb,
  backup (BackupStatus or null).
-->
<script lang="ts">
  import type { BackupStatus, Decision, Provider } from '#lib/api';
  import Button from './Button.svelte';
  import { serviceName } from '#lib/copy/providers';
  import RelativeTime from './RelativeTime.svelte';
  import { rowIn, rowOut } from '#lib/motion/list';
  let { running, queued, nextAt = null, providers, releases, pending = null, onverb, backup = null }: {
    running: number; queued: number; nextAt?: string | null; providers: Provider[]; releases: Decision[];
    pending?: { key: string; verb: string } | null; onverb: (row: Decision, verb: string, index: number) => void; backup?: BackupStatus | null;
  } = $props();
  const size = (b?: number) => (!b ? '' : b >= 1e9 ? `${(b / 1e9).toFixed(1)} GB` : b >= 1e6 ? `${Math.round(b / 1e6)} MB` : `${Math.max(1, Math.round(b / 1e3))} kB`);
  const backupState = $derived(!backup ? null : !backup.present ? 'none' : backup.ok && !backup.stale ? 'ok' : 'bad');
  const rowFor = (id: string) => releases.find((r) => r.entity_id === id);
  const off = (p: Provider) => p.enabled === false;
  const usable = (p: Provider) => !off(p) && (p.available || p.usable);
  const allOff = $derived(providers.length > 0 && providers.every(off));
</script>

<div class="now" data-component="MandateNow">
  <dl class="state">
    <div><dt class="t-label">Running</dt><dd class="t-data" class:live={running > 0}>{running} AI session{running === 1 ? '' : 's'}</dd></div>
    <div><dt class="t-label">Waiting</dt><dd class="t-data">{queued} job{queued === 1 ? '' : 's'}</dd></div>
    {#if nextAt}<div><dt class="t-label">Next look</dt><dd class="t-data"><RelativeTime at={nextAt} /></dd></div>{/if}
  </dl>
  {#if allOff}
    <p class="t-secondary alloff" data-all-off>No AI service is on: AI jobs wait in the queue and nothing is spent until you turn one back on. <a class="u" href="/research/platform/settings#ai-services">Turn one on in Settings</a></p>
  {/if}
  <ul class="svc">
    {#each providers as p (p.provider)}
      {@const r = rowFor(p.provider)}
      <li class="fx-row" in:rowIn out:rowOut data-row={r ? `release:${p.provider}` : undefined} data-kind={r ? 'release' : undefined}>
        <span class="name">{serviceName(p.provider)}</span>
        <span class="word t-secondary" class:ok={usable(p)} class:bad={!usable(p) && !off(p)} class:off={off(p)}>{off(p) ? 'Off' : usable(p) ? 'Usable' : 'Paused'}</span>
        {#if r}
          <span class="why t-secondary">{r.why}</span>
          {#each r.verbs.filter((v) => v === 'Use it now') as v (v)}
            <Button size="sm" variant="neutral" pending={pending?.key === `release:${p.provider}` && pending.verb === v} data-verb={v} onclick={() => onverb(r, v, 0)}>{v}</Button>
          {/each}
        {/if}
      </li>
    {/each}
  </ul>
  {#if backupState}
    <p class="backup t-secondary" data-backup={backupState}>
      <span class="t-label bk">Backup</span>
      {#if backupState === 'ok' && backup?.finished_at}<span class="word ok">Saved</span> <RelativeTime at={backup.finished_at} />{#if backup.total_bytes}, {size(backup.total_bytes)}{/if}{#if backup.kept}; {backup.kept} kept{/if}.
      {:else if backupState === 'bad'}<span class="word bad">Missed</span> {backup?.error ? `The last run failed: ${backup.error}.` : backup?.finished_at ? 'The last good one is more than a day and a half old.' : 'The last run did not finish.'}
      {:else}<span class="word off">Not set up</span> No backup has reported yet.{/if}
    </p>
  {/if}
</div>

<style>
  .now { display: grid; gap: var(--size-4); margin-top: var(--size-3); }
  .state { margin: 0; display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-3); }
  .state div { display: grid; gap: 2px; }
  .state dt { color: var(--fg-muted); }
  .state dd { margin: 0; color: var(--fg); }
  .live::before { content: ""; display: inline-block; width: 6px; height: 6px; margin-right: 6px; border-radius: var(--radius-pill); background: var(--fg-success); vertical-align: 1px; }
  .svc { margin: 0; padding: 0; list-style: none; }
  li { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: baseline; column-gap: var(--size-3); row-gap: 2px; padding: 10px 0; border-bottom: 1px solid var(--border-subtle); }
  /* The verb hangs from the reason's first line rather than centring on a two-line reason (system v2 alignment). */
  li > :global(.btn-wrap) { align-self: start; justify-self: end; margin-top: -4px; }
  .name { font-weight: 500; }
  .word { justify-self: end; display: inline-flex; align-items: center; gap: 6px; }
  .word::before { content: ""; width: 6px; height: 6px; border-radius: var(--radius-pill); background: currentColor; }
  .ok { color: var(--fg-success); }
  .bad { color: var(--fg-danger); }
  .why { color: var(--fg-muted); }
  .off { color: var(--fg-muted); }
  .backup { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--size-1) var(--size-2); margin: 0; color: var(--fg-muted); }
  .backup .bk { color: var(--fg-muted); margin-right: var(--size-1); }
  .alloff { margin: 0; padding-left: var(--size-3); border-left: 2px solid var(--fg); }
</style>
