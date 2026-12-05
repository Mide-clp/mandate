<!-- More, the phone tab bar's fifth item: Activity, How it works, and Account (or Sign in for a visitor). -->
<script lang="ts">
  import { app } from '$lib/state/app.svelte';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Icon from '$lib/ui/Icon.svelte';
</script>

<PublicFrame title="More · Mandate">
  <Screen title="More" verdict="The rest of Mandate.">
    <section class="sheet mlist" aria-label="More">
      <a href="/activity"><i><Icon name="roll" /></i><span><b>Activity</b><span>What Mandate did, step by step.</span></span><Icon name="right" /></a>
      <a href="/guide"><i><Icon name="book" /></i><span><b>How it works</b><span>How Mandate reads a coin, writes a call and keeps checking it.</span></span><Icon name="right" /></a>
      {#if app.signedIn}
        <a href="/account"><i><Icon name="person" /></i><span><b>Account</b><span>Your wallet and your teams.</span></span><Icon name="right" /></a>
      {:else}
        <button type="button" onclick={() => app.openSignIn()}><i><Icon name="person" /></i><span><b>Sign in</b><span>Save your wallets, or open your team.</span></span><Icon name="right" /></button>
      {/if}
    </section>
  </Screen>
</PublicFrame>

<style>
  .mlist { display: grid; max-width: 720px; }
  .mlist a, .mlist button { display: grid; grid-template-columns: 40px 1fr 16px; gap: 12px; align-items: center; min-height: 64px; padding: 8px 16px; text-decoration: none; text-align: left; background: none; border: 0; color: inherit; font: inherit; width: 100%; cursor: pointer; }
  .mlist > * + * { border-top: 1px solid var(--rule); }
  .mlist a:hover, .mlist button:hover { background: var(--stock); }
  .mlist i { width: 40px; height: 40px; border-radius: 10px; background: var(--accent-tint); color: var(--accent-ink); display: grid; place-items: center; }
  .mlist i :global(svg) { width: 20px; height: 20px; }
  .mlist b { display: block; font-weight: 600; }
  .mlist span span { color: var(--ink-soft); font-size: 13px; }
  .mlist > * > :global(svg) { width: 16px; height: 16px; color: var(--ink-faint); }
</style>
