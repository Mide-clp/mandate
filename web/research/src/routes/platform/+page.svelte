<script lang="ts">
  /*
    The platform overview (decision D37): the platform's own page, at /platform with the platform layout. The lede
    says how many apps run and what is unread across them; the kill switch block says what stopping does to every
    app and holds the control; then one card per app (its mark, line and state from GET /api/platform/apps, its
    unread from the count's by_app, its spend today from /api/money/home?app=, its last 14 days of spend) with the way
    into it and into its notifications; then the platform's pages, each with what it holds. Words are the platform's:
    every app, never one app's desk. The cards rise in once as they come into view (ui-reveal); reduced motion: drawn.
    Hooks: [data-platform-app={id}], [data-platform-page={id}], [data-platform-kill].
  */
  import { Screen, Inspector, Lede, BlockHead, Skeleton, Empty } from '#lib/components';
  import AppMark from '@platform/ui/shell/AppMark.svelte';
  import { appStateWord, NOTE_SCOPES } from '@platform/ui/shell/platform';
  import Days14 from '@platform/ui/charts/Days14.svelte';
  import { reveal } from '#lib/motion/reveal';
  import { formatUsd } from '#lib/money';
  import { mandate } from '#lib/shell/mandate.svelte';
  import { getKill, usePlatformApps } from '#lib/shell/apps';
  import KillSwitch from '#lib/shell/KillSwitch.svelte';
  import { usePlatformNoteCount } from '#lib/screens/notifications/query';
  import { PLATFORM_NAV } from '#lib/platform/nav';
  import { useAppMoney, useAppDays, perDay } from '#lib/platform/query';

  const kill = getKill();
  const apps = usePlatformApps();
  const count = usePlatformNoteCount();
  const all = useAppMoney('all');
  const money = { research: useAppMoney('research'), meme: useAppMoney('meme') };
  const days = { research: useAppDays('research'), meme: useAppDays('meme') };

  const appList = $derived(apps.data?.apps ?? []);
  const byApp = $derived(count.data?.by_app ?? {});
  const stopped = $derived(apps.data?.kill.stopped ?? mandate.state === 'paused');
  const running = $derived(appList.filter((a) => ['running', 'paper', 'live'].includes(a.state)).length);
  const head = $derived(!apps.data ? 'Every app on one platform.'
    : stopped ? 'Every app is stopped.'
      : running === appList.length ? `${appList.length} apps on the platform, all running.` : `${running} of ${appList.length} apps running.`);
  const split = $derived(NOTE_SCOPES.filter((s) => (byApp[s.id] ?? 0) > 0).map((s) => `${byApp[s.id]} ${s.name}`).join(', '));
  const detail = $derived([
    count.data ? (count.data.unread ? `${count.data.unread} unread across every app${split ? ` (${split})` : ''}.` : 'Nothing unread in any app.') : '',
    all.data ? `${formatUsd(all.data.spent_today)} spent today${all.data.budget_today ? ` of the ${formatUsd(all.data.budget_today)} daily cap` : ''}.` : '',
  ].filter(Boolean).join(' '));
  const appMoney = (id: string) => (id === 'research' || id === 'meme' ? money[id].data : undefined);
  const appDays = (id: string) => (id === 'research' || id === 'meme' ? perDay(days[id].data?.rows) : []);
  const tone = (s: string) => (['running', 'paper'].includes(s) ? 'ok' : s === 'live' ? 'live' : ['halted', 'stopped'].includes(s) ? 'held' : 'off');
</script>

<Screen id="platform" title="Platform" platform>
  {#snippet decision()}
    <Lede kicker="Every app" figure={apps.data ? appList.length : null} {head} {detail} />
  {/snippet}
  {#snippet note()}
    <section class="kill" class:on={stopped} aria-labelledby="kill-h" data-platform-kill>
      <div class="kill-text">
        <h2 class="t-label" id="kill-h">The kill switch</h2>
        <p class="t-body">{stopped ? 'Every app is stopped: no research job runs and Meme Desk takes no new entries. Open positions keep their stop rules.' : 'One switch stops every app at once: research jobs are cancelled or left to finish, as Settings says, and Meme Desk takes no new entries.'}</p>
        <p class="t-secondary muted">Two steps: the switch opens a dialog that names what is running; only its confirm stops anything.</p>
      </div>
      <KillSwitch onstop={kill.stop} onresume={kill.resume} sentence={false} />
    </section>
  {/snippet}
  {#snippet list()}
    <section class="block" aria-labelledby="apps-h">
      <BlockHead id="apps-h" label="Apps" meta="each keeps its own layout; the platform serves them all" />
      {#if apps.isError && !apps.data}
        <Empty status="error" count={0} type="first-use" screen="platform.apps" heading="The platform did not answer." line="GET /api/platform/apps returned an error, so the apps list is unavailable. The pages below still work." />
      {:else if !apps.data}
        <Skeleton lines={4} />
      {:else}
        <div class="apps">
          {#each appList as a, i (a.id)}
            {@const m = appMoney(a.id)}
            <article class="app ui-reveal" data-platform-app={a.id} data-tone={tone(a.state)} {@attach reveal(i)}>
              <header class="app-head">
                <span class="mark"><AppMark app={a.id} size={28} /></span>
                <span class="app-title"><span class="t-heading">{a.name}</span><span class="t-secondary muted">{a.line}</span></span>
                <span class="state t-label" data-state={a.state}><span class="dot" aria-hidden="true"></span>{appStateWord(a.state)}</span>
              </header>
              <dl class="figures">
                <div><dt class="t-label">Unread</dt><dd class="t-data">{byApp[a.id as 'research' | 'meme'] ?? 0}</dd></div>
                <div><dt class="t-label">Spent today</dt><dd class="t-data">{m ? formatUsd(m.spent_today) : 'n/a'}</dd></div>
                <div><dt class="t-label">AI calls today</dt><dd class="t-data">{m?.calls_today ?? 'n/a'}</dd></div>
              </dl>
              <div class="days"><Days14 sessions={appDays(a.id)} fromWord="14 days ago" toWord="today" label={`${a.name}: AI spend on each of the last 14 days, in US dollars.`} /></div>
              <footer class="app-foot">
                <a class="go" href={a.href} data-open-app={a.id}>Open {a.name} <span aria-hidden="true">&rarr;</span></a>
                <a class="u t-secondary" href={`/research/platform/notifications?app=${a.id}`}>Its notifications</a>
                <a class="u t-secondary" href={`/research/platform/settings#${a.id}`}>Its settings</a>
              </footer>
              {#if !a.reachable && a.reachable !== undefined}<p class="t-secondary warn">The platform cannot reach {a.name} right now; its state is the last one known.</p>{/if}
            </article>
          {/each}
        </div>
      {/if}
    </section>
    <section class="block" aria-labelledby="pages-h">
      <BlockHead id="pages-h" label="Platform pages" meta="shared by every app" />
      <div class="pages">
        {#each PLATFORM_NAV.slice(1) as p, i (p.id)}
          <a class="page ui-reveal" href={p.href} data-platform-page={p.id} {@attach reveal(i + 2)}>
            <span class="t-heading">{p.label}</span>
            <span class="t-secondary muted">{p.line}</span>
            {#if p.id === 'notifications' && count.data?.unread}<span class="t-data pill">{count.data.unread} unread</span>{/if}
            <span class="arrow" aria-hidden="true">&rarr;</span>
          </a>
        {/each}
      </div>
    </section>
  {/snippet}
  {#snippet inspector()}<Inspector open={false} kind="App" />{/snippet}
</Screen>

<style>
  .muted { color: var(--fg-muted); }
  .kill { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--size-4); padding: var(--size-4); border: 1px solid var(--border-subtle); border-left: 2px solid var(--fg-danger); border-radius: var(--radius-md); }
  .kill.on { border-left-color: var(--solid-warning); background: var(--bg-element); }
  .kill-text { display: grid; gap: var(--size-1); max-width: 64ch; }
  .kill-text p { margin: 0; }
  .kill-text h2 { margin: 0; }
  .block { display: grid; gap: var(--size-3); min-width: 0; }
  .block + .block { margin-top: var(--size-6); }
  .apps { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 380px), 1fr)); gap: var(--size-4); }
  .app { display: grid; gap: var(--size-3); padding: var(--size-4); border: 1px solid var(--border-subtle); border-radius: var(--radius-lg); background: var(--bg-app); box-shadow: inset 0 2px 0 var(--fg); min-width: 0; }
  .app-head { display: flex; align-items: flex-start; gap: var(--size-3); }
  .mark { display: grid; place-items: center; width: var(--size-12); height: var(--size-12); flex: none; border: 1px solid var(--border); border-radius: var(--radius-md); color: var(--fg); }
  .app-title { display: grid; gap: 2px; flex: 1; min-width: 0; }
  .state { display: inline-flex; align-items: center; gap: var(--size-1); flex: none; color: var(--fg-muted); }
  .dot { width: var(--size-2); height: var(--size-2); border-radius: var(--radius-pill); background: var(--fg-muted); }
  [data-tone='ok'] .dot { background: var(--fg-success); }
  [data-tone='live'] .dot { background: var(--solid-danger); }
  [data-tone='held'] .dot { background: var(--solid-warning); }
  @media (prefers-reduced-motion: no-preference) { [data-tone='ok'] .dot { animation: dot-pulse 1200ms ease-in-out infinite alternate; } }
  .figures { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-3); margin: 0; padding: var(--size-3) 0; border-top: 1px solid var(--border-subtle); border-bottom: 1px solid var(--border-subtle); }
  .figures div { display: grid; gap: 2px; min-width: 0; }
  .figures dt { color: var(--fg-muted); }
  .figures dd { margin: 0; font-size: var(--text-h2); line-height: var(--text-h2-lh); font-variant-numeric: tabular-nums; }
  .days { min-height: var(--size-12); }
  .app-foot { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-4); }
  .go { display: inline-flex; align-items: center; gap: var(--size-1); padding: var(--size-1) var(--size-3); border: 1px solid var(--fg); border-radius: var(--radius-md); color: var(--fg); text-decoration: none; font-weight: 500; }
  @media (hover: hover) { .go:hover { background: var(--bg-element-hover); } }
  .go:focus-visible, .u:focus-visible, .page:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .u { color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; }
  .warn { margin: 0; color: var(--fg-warning); }
  .pages { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 240px), 1fr)); gap: var(--size-3); }
  .page { position: relative; display: grid; gap: var(--size-1); align-content: start; padding: var(--size-4); padding-right: var(--size-8); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); color: var(--fg); text-decoration: none; min-width: 0; }
  @media (hover: hover) { .page:hover { border-color: var(--fg); } }
  .page .arrow { position: absolute; top: var(--size-4); right: var(--size-4); color: var(--fg-muted); }
  @media (hover: hover) and (prefers-reduced-motion: no-preference) { .page .arrow { transition: translate var(--motion-fast) var(--ease-enter); } .page:hover .arrow { translate: 3px 0; color: var(--fg); } }
  .pill { justify-self: start; padding: 0 var(--size-2); border-radius: var(--radius-pill); background: var(--solid-warning); color: var(--solid-warning-contrast); font-size: var(--text-micro); line-height: var(--size-5); }
</style>
