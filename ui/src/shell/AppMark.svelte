<!--
  AppMark: an app's mark, the one part of an app's look that is its own. 20 px by default, currentColor, the
  platform's 1.5 px stroke, decorative (the name always sits beside it). Each app brings its own mark as the `mark`
  snippet: the shapes drawn inside a 24 by 24 viewBox, which inherit the stroke. Tare, Half-Life and Steward each
  pass theirs from their own web/src/lib. Built in: the platform's four tiles around a hub (every app on one
  platform), the research app's ledger grid and Meme Desk's candlesticks; any other app without a mark gets a plain
  square.
  Props: app (an app id such as tare, half-life, steward, or platform), size, mark (optional snippet).
  Example:
    <AppMark app="tare">{#snippet mark()}<path d="M4 12h16M12 4v16" />{/snippet}</AppMark>
-->
<script lang="ts">
  import type { Snippet } from 'svelte';

  let { app, size = 20, mark }: { app: string; size?: number; mark?: Snippet } = $props();
</script>

<svg class="app-mark" width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false" data-app-mark={app}>
  {#if mark}
    {@render mark()}
  {:else if app === 'platform'}
    <rect x="3" y="3" width="7" height="7" rx="1.5" /><rect x="14" y="3" width="7" height="7" rx="1.5" />
    <rect x="3" y="14" width="7" height="7" rx="1.5" /><rect x="14" y="14" width="7" height="7" rx="1.5" />
    <circle cx="12" cy="12" r="1.6" fill="currentColor" stroke="none" />
  {:else if app === 'research'}
    <rect x="3" y="3" width="18" height="18" rx="1" /><path d="M3 9h18M9 9v12M13 13h5M13 17h5" />
  {:else if app === 'meme'}
    <path d="M7.5 3v4M7.5 17v4M16.5 2.5v5M16.5 14v4.5" /><rect x="4.75" y="7" width="5.5" height="10" rx="1" /><rect x="13.75" y="7.5" width="5.5" height="6.5" rx="1" />
  {:else}
    <rect x="4" y="4" width="16" height="16" rx="2" />
  {/if}
</svg>
