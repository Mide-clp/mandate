<!--
  Connections: one row per outside service, status only (Settings plan, part 2): present or missing, when it last
  worked and its last error. Never a key or a token. Advice is shown where the setup should change (a classic GitHub
  token can write; a read-only fine-grained one is safer, issued by the tech team). A metered key (CoinMarketCap) also
  says its credits used today and this month, the credits by job this month, and what its plan probe learned of each
  endpoint whose Basic plan access the documentation does not state (on the plan, not on the plan, not known yet).
  Ends with the backup line and the export of settings and the book.
  Props: connections, backupNote, exportHref.
  Hooks: [data-connection={name}], [data-credits], [data-jobs] li[data-job], [data-endpoints] li[data-endpoint][data-allowed].
-->
<script lang="ts">
  import RelativeTime from '#lib/components/RelativeTime.svelte';
  import type { Connection, EndpointAccess } from '#lib/api/settings';
  let { connections, backupNote, exportHref }: { connections: Connection[]; backupNote: string; exportHref: string } = $props();
  const word = (c: Connection) => (c.present === true ? 'Present' : c.present === false ? 'Missing' : 'Not reported');
  const n = (v: number) => v.toLocaleString('en-US');
  const credits = (c: NonNullable<Connection['credits']>) =>
    `Credits: ${n(c.today)} today of ${n(c.day_ceiling)}, ${n(c.month)} this month of ${n(c.month_limit)}`;
  const access = (e: EndpointAccess) => (e.allowed === true ? 'On the plan' : e.allowed === false ? 'Not on the plan' : 'Not known yet');
</script>

<ul class="conns" data-component="Connections">
  {#each connections as c (c.name)}
    <li class="row fx-row" data-connection={c.name}>
      <div class="who">
        <span class="t-body name">{c.label}</span>
        {#if c.detail}<span class="t-caption muted">{c.detail}</span>{/if}
        {#if c.advice}<span class="t-caption advice">{c.advice}</span>{/if}
        {#if c.credits}<span class="t-caption" data-credits>{credits(c.credits)}</span>{/if}
        {#if c.jobs?.length}
          <ul class="sub t-caption" data-jobs aria-label="Credits by job this month">
            {#each c.jobs as j (j.job)}<li data-job={j.job}><span>{j.job}</span> <span class="t-data">{n(j.credits)}</span> this month, <span class="t-data">{n(j.today)}</span> today</li>{/each}
          </ul>
        {/if}
        {#if c.endpoints?.length}
          <ul class="sub t-caption" data-endpoints aria-label="What the plan probe learned">
            {#each c.endpoints as e (e.endpoint)}
              <li data-endpoint={e.endpoint} data-allowed={e.allowed === null ? 'unknown' : String(e.allowed)}><span>{e.label}</span>: <span class="access">{access(e)}</span>, asked <RelativeTime at={e.probed_at} /></li>
            {/each}
          </ul>
        {/if}
        {#if c.last_error}<span class="t-caption err" title={c.last_error}>Last error{#if c.last_error_at} <RelativeTime at={c.last_error_at} />{/if}: {c.last_error}</span>{/if}
      </div>
      <div class="state">
        <span class="t-secondary word" data-present={c.present === null ? 'unknown' : String(c.present)}>{word(c)}</span>
        <span class="t-caption muted">{#if c.last_success}worked <RelativeTime at={c.last_success} />{:else}no success recorded{/if}</span>
      </div>
    </li>
  {/each}
</ul>
<p class="t-secondary muted foot">{backupNote} <a class="u" href={exportHref} download>Export settings and the book</a> (no keys or secrets are included).</p>

<style>
  .conns { margin: 0; padding: 0; list-style: none; border-top: 1px solid var(--border-subtle); }
  .row { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--size-2) var(--size-4); align-items: center; padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  .who { display: grid; gap: 2px; min-width: 0; }
  .name { font-weight: 500; }
  .muted { color: var(--fg-muted); }
  .advice { color: var(--fg); }
  .err { color: var(--fg-danger); overflow-wrap: anywhere; }
  .state { display: grid; justify-items: end; gap: 2px; text-align: right; }
  .word { display: inline-flex; align-items: center; gap: 6px; }
  .word::before { content: ""; width: 6px; height: 6px; border-radius: var(--radius-pill); background: currentColor; }
  .word[data-present="true"] { color: var(--fg-success); }
  .word[data-present="false"] { color: var(--fg-danger); }
  .word[data-present="unknown"] { color: var(--fg-muted); }
  .foot { margin: var(--size-3) 0 0; max-width: 72ch; }
  .sub { display: grid; gap: 2px; margin: var(--size-1) 0 0; padding: 0; list-style: none; color: var(--fg-muted); }
  [data-allowed="true"] .access { color: var(--fg-success); }
  [data-allowed="false"] .access { color: var(--fg); }
</style>
