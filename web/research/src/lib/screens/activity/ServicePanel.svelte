<!--
  ServicePanel: the AI services as a status panel. One row each: the company's name in ink 500 with a status
  lozenge (Usable, Paused, No key), the cause and its reach (out of credit, 63 jobs waiting, paused 8 times today),
  the fix, when it is next tried in mono, and the company's own message behind a disclosure. A service that first
  renders paused glitches in once (effects skill: a provider row when it turns degraded) and keeps a faint split;
  the words carry the meaning. With `actions` (System status) a paused row offers Use it now and a usable row offers
  Pause for 1 hour, and each row carries id="provider-{name}" so the digest's provider links land on it.
  Props: services, now (ms), actions, onrelease(provider), onpause(provider), pending (provider in flight).
-->
<script lang="ts" module>
  /** Providers already shown degraded in this tab: the glitch plays once per provider, never on every refetch. */
  // eslint-disable-next-line svelte/prefer-svelte-reactivity -- module bookkeeping, never rendered
  const seen = new Set<string>();
</script>

<script lang="ts">
  import type { ActivityService } from '#lib/api';
  import { formatUsd } from '#lib/money';
  import StatusLozenge from '#lib/components/StatusLozenge.svelte';
  import Button from '#lib/components/Button.svelte';
  import Term from '#lib/components/Term.svelte';
  import Signal from './Signal.svelte';
  import RawDisclosure from './RawDisclosure.svelte';
  import { hhmm } from './copy';
  let { services, now, actions = false, onrelease, onpause, pending = null }: {
    services: ActivityService[]; now: number; actions?: boolean; onrelease?: (p: string) => void; onpause?: (p: string) => void; pending?: string | null;
  } = $props();
  let fresh = $state<Record<string, boolean>>({});
  $effect(() => {
    for (const s of services) {
      if (s.state !== 'paused' || seen.has(s.provider)) continue;
      seen.add(s.provider);
      fresh[s.provider] = true;
      setTimeout(() => { fresh[s.provider] = false; }, 300);
    }
  });
  const reach = (s: ActivityService) => {
    const parts: string[] = [];
    if (s.cause) parts.push(s.cause);
    if (s.waiting) parts.push(`${s.waiting} ${s.waiting === 1 ? 'job' : 'jobs'} waiting`);
    if (s.pauses_today) parts.push(`paused ${s.pauses_today} ${s.pauses_today === 1 ? 'time' : 'times'} today`);
    if (s.state === 'usable') parts.push(s.calls_today ? `${s.calls_today} calls today, ${formatUsd(s.spent_today)}` : 'no calls today');
    return parts.join(' · ');
  };
  const LOZ = { usable: 'done', paused: 'cooldown', no_key: 'waiting' } as const;
</script>

<ul class="svc" data-rows data-component="ServicePanel">
  {#each services as s (s.provider)}
    <li class="row" data-row data-state={s.state} id={actions ? `provider-${s.provider.toLowerCase()}` : undefined}>
      <div class="line">
        <Signal state={s.state === 'paused' ? 'degraded' : 'live'} fresh={!!fresh[s.provider]} block={false}><span class="name">{s.name}</span></Signal>
        <StatusLozenge status={LOZ[s.state]} word={s.word} />
      </div>
      <p class="t-secondary reach">{reach(s)}</p>
      {#if s.state === 'paused' && s.resumes_at}
        <p class="t-secondary next">{#if Date.parse(s.resumes_at) > now}<Term slug="cooldown">Paused</Term> for now; next try at{:else}Due for a try since{/if} <span class="t-data">{hhmm(s.resumes_at)} UTC</span></p>
      {/if}
      {#if s.fix}<p class="t-secondary fix">{s.fix}</p>{/if}
      {#if s.raw}<RawDisclosure label={`Show ${s.name}'s message`} text={s.raw} code={s.code} />{/if}
      {#if actions && s.state !== 'no_key'}
        <div class="verbs">
          {#if s.state === 'paused'}
            <Button size="sm" variant="neutral" pending={pending === s.provider} pendingLabel="Starting..." onclick={() => onrelease?.(s.provider)}>Use it now</Button>
          {:else}
            <Button size="sm" variant="neutral" pending={pending === s.provider} pendingLabel="Pausing..." onclick={() => onpause?.(s.provider)}>Pause for 1 hour</Button>
          {/if}
        </div>
      {/if}
    </li>
  {/each}
</ul>

<style>
  .svc { margin: var(--size-2) 0 0; padding: 0; list-style: none; }
  .row { display: grid; gap: var(--size-1); padding: var(--size-3) 0; border-bottom: 1px solid var(--border-subtle); }
  .row:first-child { padding-top: var(--size-1); }
  .line { display: flex; align-items: center; justify-content: space-between; gap: var(--size-3); }
  .name { font-weight: 500; }
  .reach { margin: 0; color: var(--fg); }
  .row[data-state="paused"] .reach { color: var(--fg-danger); }
  .next, .fix { margin: 0; color: var(--fg-muted); }
  .next .t-data { color: var(--fg); }
  .verbs { display: flex; gap: var(--size-2); margin-top: var(--size-1); }
</style>
