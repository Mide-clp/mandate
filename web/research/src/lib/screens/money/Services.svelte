<!--
  Services: each AI service's state in plain words (cause and fix, plain-language rule 6), the raw reason on hover.
  Working in the success hue; out of credit in danger with the company's top up page as the row's verb.
  Props: providers (Provider[]), spentBy (AI service to today's our count, optional).
-->
<script lang="ts">
  import type { Provider } from '#lib/api';
  import Glyph from '#lib/components/Glyph.svelte';
  import Tip from '#lib/components/tips/Tip.svelte';
  import { service, serviceState, TOP_UP } from './words';
  import { hhmm } from './days';
  let { providers }: { providers: Provider[] } = $props();
  const code = (r: string | null) => { const m = /\b([45]\d\d)\b/.exec(r ?? ''); return m ? `${m[1]} from the company` : 'no status code'; };
</script>

<ul class="svc" data-component="Services">
  {#each providers as p (p.provider)}
    {@const s = serviceState(p)}
    <li data-service={p.provider} data-tone={s.tone}>
      <span class="who">
        <span class="name">{service(p.provider)}</span>
        {#if s.credit}<span class="t-secondary why">{p.usable ? 'No credit left; retried now and then.' : 'No credit left.'}</span>
        {:else if !p.usable && p.cooldown_until}<span class="t-secondary why">Paused until {hhmm(p.cooldown_until)}, then tried again.</span>
        {:else if p.usable}<span class="t-secondary why">Taking jobs.</span>
        {:else}<span class="t-secondary why">Paused after errors.</span>{/if}
      </span>
      {#if p.reason}
        <Tip text={`${code(p.reason)}: ${p.reason.slice(0, 160)}`}>
          {#snippet trigger(tp)}<button {...tp} type="button" class="word reason" data-tone={s.tone} aria-label={`${s.word}; show the reason`}><Glyph name={s.tone === 'success' ? 'check' : s.credit ? 'octagon-alert' : 'pause'} />{s.word}</button>{/snippet}
        </Tip>
      {:else}
        <span class="word" data-tone={s.tone}><Glyph name={s.tone === 'success' ? 'check' : 'pause'} />{s.word}</span>
      {/if}
      {#if s.credit && TOP_UP[p.provider]}
        <a class="verb" href={TOP_UP[p.provider]} target="_blank" rel="noopener noreferrer">Top up<span class="sr-only"> {service(p.provider)} (opens in a new tab)</span></a>
      {/if}
    </li>
  {/each}
</ul>

<style>
  .svc { margin: 0; padding: 0; list-style: none; }
  li { display: grid; grid-template-columns: minmax(0, 1fr) auto auto; align-items: center; column-gap: var(--size-3); min-height: 56px; padding-block: var(--size-2); border-bottom: 1px solid var(--border-subtle); }
  .who { display: grid; min-width: 0; }
  .name { font-weight: 500; }
  .why { color: var(--fg-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  li[data-tone="danger"] .name { color: var(--fg-danger); }
  .word { display: inline-flex; align-items: center; gap: 6px; font-size: var(--text-secondary); line-height: var(--text-secondary-lh); white-space: nowrap; border-radius: var(--radius-md); }
  .reason { padding: 0; border: 0; background: none; font: inherit; cursor: default; }
  .word:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .word[data-tone="success"] { color: var(--fg-success); }
  .word[data-tone="warning"] { color: var(--fg-warning); }
  .word[data-tone="danger"] { color: var(--fg-danger); }
  .verb { display: inline-flex; align-items: center; height: var(--size-6); padding: 0 var(--size-2); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); color: var(--fg); font-size: var(--text-label); font-weight: 500; text-decoration: none; }
  @media (hover: hover) { .verb:hover { border-color: var(--border-hover); } }
  .verb:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; box-shadow: 0 0 0 6px var(--ring-contrast); }
  @media (width < 1024px) { .verb { height: var(--row-touch); padding: 0 var(--size-3); } }
</style>
