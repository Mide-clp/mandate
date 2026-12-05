<!--
  The error page: any route the console does not have (404) or a page that failed to load. It keeps the shell (the
  sidebar, the top bar, the tab bar) so the way back is always on screen, says in one plain sentence what happened
  with the empty state's lede look, then offers the sections as links (from the screens registry) and the command
  bar. The status figure prints in mono and the section links deal in one by one (nav-unfold); reduced motion shows
  them at once.
-->
<script lang="ts">
  import { page } from '$app/state';
  import Empty from '#lib/components/Empty.svelte';
  import Kbd from '#lib/components/Kbd.svelte';
  import { navScreens } from '#lib/nav/screens';
  const missing = $derived(page.status === 404);
  const heading = $derived(missing ? 'This page does not exist' : 'This page could not load');
  const line = $derived(missing
    ? `Nothing in the console lives at ${page.url.pathname}. It may have moved; every screen is listed below.`
    : `${page.error?.message ?? 'Something went wrong'}. Reload to try again, or open another screen.`);
</script>

<div class="err" data-error={page.status}>
  <p class="code t-data" aria-hidden="true">{page.status}</p>
  <Empty status="success" count={0} type="no-results" look="lede" eyebrow={missing ? 'Not found' : 'Error'} {heading} {line} screen="error" replacesHeading />
  <nav aria-label="Every section" class="ways">
    <ul>
      {#each navScreens() as s, i (s.id)}
        <li style:--i={i}><a href={s.path}>{s.label}</a></li>
      {/each}
    </ul>
  </nav>
  <p class="t-secondary hint">Or search for an asset or a page with <Kbd keys="mod+k" />.</p>
</div>

<style>
  .err { display: grid; gap: var(--size-6); max-width: 640px; padding-top: var(--size-12); }
  .code { margin: 0; font-family: var(--font-mono); font-size: var(--text-display-hand); line-height: var(--text-display-hand-lh); letter-spacing: var(--tracking-label); color: var(--fg-muted); }
  @media (--bp-desk) { .code { font-size: var(--text-display); line-height: var(--text-display-lh); } }
  .ways ul { display: flex; flex-wrap: wrap; gap: var(--size-2); margin: 0; padding: 0; list-style: none; }
  .ways a { display: inline-flex; align-items: center; min-height: var(--row-touch); padding: 0 var(--size-4); border: 1px solid var(--border); border-radius: var(--radius-pill); color: var(--fg); text-decoration: none; cursor: pointer; }
  @media (hover: hover) { .ways a:hover { border-color: var(--border-hover); } }
  @media (prefers-reduced-motion: no-preference) { .ways li { animation: nav-unfold var(--motion-fill) var(--ease-enter) both; animation-delay: calc(var(--i) * 40ms); } }
  .hint { display: flex; align-items: center; gap: var(--size-2); flex-wrap: wrap; margin: 0; color: var(--fg-muted); }
</style>
