<!-- More (phone): Controls, Daily rounds, How it works, Account. -->
<script lang="ts">
  import { getTeam } from '$lib/state/team.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import type { GlyphName } from '$lib/ui/glyphs';
  const team = getTeam();
  const items: [string, GlyphName, string, string][] = [
    [`/t/${team.id}/controls`, 'controls', 'Controls', 'Switch the agent on or off, and set what it may spend.'],
    [`/t/${team.id}/reviews`, 'roll', "The agent's rounds", 'A few times a day the agent takes a closer look at your treasury.'],
    ['/guide', 'book', 'How it works', 'How Mandate works, built up part by part, and how to use it.'],
    ['/account', 'person', 'Account', 'Your wallet and your teams.']
  ];
</script>

<Screen title="More" verdict="Everything else about your team.">
  <section class="sheet mlist" aria-label="More">
    {#each items as i (i[0])}<a href={i[0]}><i><Icon name={i[1]} /></i><span><b>{i[2]}</b><span>{i[3]}</span></span><Icon name="right" /></a>{/each}
  </section>
</Screen>

<style>
  .mlist { display: grid; }
  .mlist a { display: grid; grid-template-columns: 40px 1fr 16px; gap: 12px; align-items: center; min-height: 64px; padding: 8px 16px; text-decoration: none; }
  .mlist a + a { border-top: 1px solid var(--rule); }
  .mlist a:hover { background: var(--stock); }
  .mlist i { width: 40px; height: 40px; border-radius: 10px; background: var(--accent-tint); color: var(--accent-ink); display: grid; place-items: center; }
  .mlist i :global(svg) { width: 20px; height: 20px; }
  .mlist b { display: block; font-weight: 600; }
  .mlist span span { color: var(--ink-soft); font-size: 13px; }
  .mlist > a > :global(svg) { width: 16px; height: 16px; color: var(--ink-faint); }
</style>
