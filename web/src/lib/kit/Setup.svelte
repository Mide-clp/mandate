<!-- Set up: what a new copy shows in place of every page until its keys are in. For the person running the copy.
     Each key is one file; a key added while Mandate runs is used at once, so the one action is "Check again".
     No key is ever typed into the page or shown on it. -->
<script lang="ts">
  import { api } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import type { Mode } from '$lib/types';
  import { hhmm } from '$lib/format';
  import Icon from './Icon.svelte';
  import Mark from './Mark.svelte';
  import Foot from './Foot.svelte';

  let { ready = false, onhome }: { ready?: boolean; onhome: () => void } = $props();
  let busy = $state(false);
  let starting = $state(false);
  let guide = $state<{ daily_check_hour: number; horizon_days: number } | null>(null);

  type Key = NonNullable<Mode['setup']>['keys'][number];
  const keys = $derived((app.mode?.setup?.keys ?? []) as Key[]);
  const where = $derived((app.mode?.setup?.where ?? 'data/keys').replace(/\/+$/, ''));
  const need = $derived(keys.filter((k) => !k.optional));
  const left = $derived(need.filter((k) => k.state !== 'added').length);
  const bad = $derived(keys.find((k) => k.state === 'bad'));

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
  $effect(() => {
    if (ready) api<{ daily_check_hour: number; horizon_days: number }>('/api/guide').then((g) => (guide = g), () => (guide = null));
  });

  const head = $derived(ready ? 'Mandate is ready.' : bad ? `The ${bad.name} did not work.` : `Mandate needs ${left} more ${left === 1 ? 'key' : 'keys'} before it can start.`);
  const sub = $derived(
    ready
      ? 'It researches the coins people bring, and no others. Nothing is written until somebody signs in or enters an address.'
      : starting
        ? 'Mandate is starting. Check again in a moment.'
        : bad
          ? 'Check that all of it was copied, with nothing before or after it, then check again.'
          : 'Add each one as a file, then check again. Nothing is read or written until they are in.'
  );
</script>

<svelte:head><title>Set up Mandate · Mandate</title></svelte:head>
<header class="ph"><p class="eyebrow">Set up Mandate · for the person running this copy</p><h1 class="h1">{head}</h1><p class="lede">{sub}</p></header>
{#if !ready}
  <section class="sec">
    <header><h2 class="h2">Keys</h2><span class="by">{need.length - left} of {need.length} added</span></header>
    <ul class="rows keys">
      {#each keys as k (k.file)}
        <li class:bad={k.state === 'bad'}>
          <Icon name={k.state === 'added' ? 'check' : k.state === 'bad' ? 'cross' : 'dash'} />
          <div>
            <h3>{k.name}{#if k.optional}<span class="tag">Optional</span>{/if}</h3>
            <p>{k.does}</p>
            {#if k.state !== 'added'}<p class="file">{k.what}, in <code>{where}/{k.file}</code></p>{/if}
          </div>
          {#if k.state === 'added'}<Mark st="holds" word="Added" />{:else if k.state === 'bad'}<Mark st="broken" word="Did not work" />{:else if k.optional}<span class="faint na">Not added</span>{:else}<Mark st="out" word="Missing" />{/if}
        </li>
      {/each}
    </ul>
  </section>
  <div class="how">
    <p>Each key goes in its own file, in the <code>{where}</code> folder next to Mandate, with nothing else in the file. A key added while Mandate runs is used at once. Mandate never shows a key on a page, and you never paste one here.</p>
    <div class="acts"><button class="btn go lg" disabled={busy} onclick={again}>Check again</button>{#if app.mode?.setup?.checked_at}<span class="faint">Last checked {hhmm(app.mode.setup.checked_at)} UTC</span>{/if}</div>
  </div>
{:else}
  <section class="sec">
    <header><h2 class="h2">What happens next</h2></header>
    {#if guide}
      <ul class="rows next">
        <li><b>When a wallet or a coin is brought</b><span>The facts in seconds, then a note in about a minute a coin</span></li>
        <li><b>The day after, from {String(guide.daily_check_hour).padStart(2, '0')}:00 UTC</b><span>The first daily check of that note's conditions</span></li>
        <li><b>{guide.horizon_days} days after a note</b><span>Its call is marked right or wrong. First results then.</span></li>
      </ul>
    {/if}
    <p class="open"><button class="btn go lg" onclick={onhome}>Open Mandate<Icon name="right" /></button></p>
  </section>
{/if}
<Foot />

<style>
  .keys > li { grid-template-columns: 26px minmax(0, 1fr) 150px; align-items: start; }
  .keys h3 { font: 600 16px var(--sans); }
  .keys h3 .tag { margin-left: 8px; vertical-align: 2px; }
  .keys p { color: var(--ink-2); font-size: 15px; margin-top: 2px; }
  .keys .file { font-size: 14px; margin-top: 8px; }
  .keys code, .how code { font: 500 13.5px var(--mono); background: var(--sunk); padding: 2px 6px; border-radius: 4px; overflow-wrap: anywhere; }
  .keys li.bad { background: var(--red-wash); box-shadow: -12px 0 0 var(--red-wash), 12px 0 0 var(--red-wash); }
  .keys > li > :global(.ic) { margin-top: 3px; }
  .na { font-size: 14px; }
  .how { margin-top: 24px; }
  .how p { color: var(--ink-2); max-width: 64ch; }
  .how .acts { display: flex; gap: 16px; align-items: center; flex-wrap: wrap; margin-top: 18px; }
  .next > li { grid-template-columns: 200px 1fr; }
  .next b { font-weight: 600; }
  .open { margin-top: 24px; }
  @media (max-width: 860px) {
    .keys > li { grid-template-columns: 26px 1fr; }
    .keys > li > :global(.mk), .na { grid-column: 2; }
    .next > li { grid-template-columns: 1fr; gap: 2px; }
    .keys li.bad { box-shadow: -20px 0 0 var(--red-wash), 20px 0 0 var(--red-wash); }
  }
</style>
