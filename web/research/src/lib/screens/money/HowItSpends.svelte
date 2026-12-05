<!--
  HowItSpends: the one inverted ink section on Money (component-effects-studio: one explanatory block per page in
  reverse). Four numbered steps that say how a dollar is counted, and the block's single call to action as the
  fill-growing pill: top up the first AI service that is out of credit, or open the budget in Settings when none is.
  The step numerals are mono; on night the ink token inverts, so the band reads light.
  Props: topUp ({ label, href } | null), budget (formatted daily budget).
-->
<script lang="ts">
  import GrowPill from '../settings/controls/GrowPill.svelte';
  let { topUp, budget }: { topUp: { label: string; href: string } | null; budget: string } = $props();
  const steps = $derived([
    ['01', 'Priced the moment it runs', 'Every AI call is priced when it happens, at that day\'s price list, to eight decimal places.'],
    ['02', 'Added up by UTC day', 'Days run midnight to midnight UTC, the way the AI companies bill.'],
    ['03', 'Checked against the bills', 'Our count is set beside each company\'s own figure as soon as it arrives.'],
    ['04', `Stops at ${budget} a day`, 'Big jobs need room left in the day\'s budget; when it is spent, AI work waits for 00:00 UTC.'],
  ]);
</script>

<section class="ink" aria-labelledby="how-h" data-component="HowItSpends">
  <div class="lead">
    <h2 id="how-h" class="title">How Mandate spends</h2>
    <p class="t-secondary sub">Our count is Mandate adding up its own AI calls. The bills are what the companies say they charged.</p>
    {#if topUp}
      <GrowPill surface="ink" label={topUp.label} href={topUp.href} external />
    {:else}
      <GrowPill surface="ink" label="Change the daily budget" href="/research/platform/settings#daily-budget" />
    {/if}
  </div>
  <ol class="steps">
    {#each steps as [n, head, line] (n)}
      <li><span class="n">{n}</span><b>{head}</b><span class="t-secondary line">{line}</span></li>
    {/each}
  </ol>
</section>

<style>
  .ink { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-6); padding: var(--size-6) var(--size-5); background: var(--fg); color: var(--bg-app); }
  .title { margin: 0; font-size: var(--text-h1); line-height: var(--text-h1-lh); letter-spacing: var(--tracking-h1); font-weight: 500; }
  .sub { margin: var(--size-2) 0 var(--size-5); max-width: 40ch; color: inherit; opacity: 0.78; }
  .steps { display: grid; grid-template-columns: minmax(0, 1fr); margin: 0; padding: 0; list-style: none; }
  .steps li { display: grid; gap: var(--size-1); padding: var(--size-3) 0; border-top: 1px solid color-mix(in oklch, var(--bg-app) 28%, transparent); }
  .n { font-family: var(--font-mono); font-size: var(--text-h2); line-height: var(--text-h2-lh); font-weight: 500; }
  .line { color: inherit; opacity: 0.78; }
  @media (width >= 1024px) {
    .ink { grid-template-columns: minmax(0, 4fr) minmax(0, 8fr); gap: var(--size-8); padding: var(--size-8) var(--size-8) var(--size-8); }
    .steps { grid-template-columns: repeat(4, minmax(0, 1fr)); border-top: 1px solid color-mix(in oklch, var(--bg-app) 28%, transparent); }
    .steps li { padding: var(--size-4) var(--size-4) 0 0; margin-right: var(--size-4); border-top: 0; border-right: 1px solid color-mix(in oklch, var(--bg-app) 28%, transparent); }
    .steps li:last-child { border-right: 0; margin-right: 0; }
  }
</style>
