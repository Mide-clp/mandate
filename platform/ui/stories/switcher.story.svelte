<script lang="ts" module>
  export const meta = { title: 'AppSwitcher, PlatformBell, AppMark', group: 'Shell', note: 'one switcher and one bell for every app (D37)' };
</script>
<script lang="ts">
  import { AppSwitcher, PlatformBell, AppMark, BlockHead, type PlatformApps } from '../src';
  let killed = $state(0);
  let count = $state(3);
  const apps: PlatformApps = $derived({
    apps: [
      { id: 'research', name: 'Research', line: 'coins and stocks, deep research', href: '/', state: 'running', reachable: true },
      { id: 'meme', name: 'Meme Desk', line: 'memecoins, paper trading', href: '/meme/', state: 'paper', reachable: true },
    ],
    services: [
      { id: 'alerts', name: 'Notifications', href: '/platform/notifications' },
      { id: 'settings', name: 'Settings', href: '/platform/settings' },
      { id: 'money', name: 'Spend by app', href: '/platform/spend' },
      { id: 'keys', name: 'Keys and models', href: '/platform/settings#platform' },
    ],
    platform: { name: 'Platform', href: '/platform' },
    bell: { count, by_app: { research: Math.max(0, count - 2), meme: Math.min(count, 1), platform: Math.min(Math.max(count - 1, 0), 1) } },
    kill: { stopped: false, since: null },
  });
</script>

<BlockHead label="AppMark" meta="research, Meme Desk, platform" />
<div class="row marks">
  <span><AppMark app="research" /> Research</span><span><AppMark app="meme" /> Meme Desk</span><span><AppMark app="platform" /> Platform</span>
</div>
<BlockHead label="AppSwitcher" meta="Meme Desk's bar, the research bar, a platform page" />
<div class="bars">
  <div class="bar"><AppSwitcher {apps} current="meme" launcher="/" onkill={() => killed++} onsignout={() => {}} /><span class="t-secondary">Meme Desk</span></div>
  <div class="bar"><AppSwitcher {apps} current="research" onkill={() => killed++} onsignout={() => {}} /><span class="t-secondary">Research</span></div>
  <div class="bar"><AppSwitcher {apps} current={null} here="/platform/settings" onkill={() => killed++} /><span class="t-secondary">Platform, on Settings</span></div>
  <div class="bar"><AppSwitcher apps={undefined} current="meme" onkill={() => killed++} /><span class="t-secondary">The platform not answering</span></div>
</div>
{#if killed}<p class="t-secondary" data-killed>Kill switch asked {killed} {killed === 1 ? 'time' : 'times'}.</p>{/if}
<BlockHead label="PlatformBell" meta="the platform-wide unread, split by app" />
<div class="row">
  <PlatformBell bell={apps.bell} href="#bell" />
  <PlatformBell bell={apps.bell} href="#bell" top="needs_you" size="touch" />
  <PlatformBell bell={{ count: 0 }} href="#bell" current />
  <button type="button" class="t-secondary more" onclick={() => (count += 1)}>One more unread</button>
</div>

<style>
  .row { display: flex; flex-wrap: wrap; gap: var(--size-4); align-items: center; margin: var(--size-3) 0 var(--size-8); }
  .marks span { display: inline-flex; gap: var(--size-2); align-items: center; }
  .bars { display: grid; gap: var(--size-3); margin: var(--size-3) 0 var(--size-8); padding-bottom: 420px; }
  .bar { display: flex; gap: var(--size-3); align-items: center; height: 48px; padding: 0 var(--size-3); border-bottom: 1px solid var(--border-subtle); }
  .more { border: 1px solid var(--border); border-radius: var(--radius-md); background: none; color: var(--fg); padding: var(--size-1) var(--size-3); cursor: pointer; }
</style>
