<!--
  The root layout: only what the research app and the platform pages share.
  One QueryClientProvider, one Toaster, one Tooltip.Provider (200 open, 300 warm, 0 close), the theme, motion, the one
  event stream and its bridge, sign-in, the console's own settings, the favicon, the kill switch's state and its two
  actions (handed down through setKill). Each layout under it draws its own frame: (research)/+layout.svelte the
  research shell (sidebar, top bar, tab bar, command bar), platform/+layout.svelte the neutral platform layout; so a
  platform page is never drawn by the research shell and a research page never by the platform's.
  Keys: one keydown handler through the shortcuts registry (each layout registers its own); character keys are inert
  in inputs.
-->
<script lang="ts">
  import '#lib/app.css';
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { MediaQuery } from 'svelte/reactivity';
  import { QueryClientProvider, createQuery, createMutation } from '@tanstack/svelte-query';
  import { Tooltip } from 'bits-ui';
  import { Toaster } from '#lib/components/ui/sonner';
  import TipLayer from '#lib/shell/TipLayer.svelte';
  import { queryClient } from '#lib/query/client';
  import { keys } from '#lib/query/keys';
  import { listSettings, listJobs, getNeedsYou, postKill, postResume, type Setting, type Job } from '#lib/api';
  import { setResponseListener } from '#lib/api/fetch';
  import { tape } from '#lib/events/store.svelte';
  import { startBridge } from '#lib/events/bridge';
  import { theme } from '#lib/theme.svelte';
  import { motion } from '#lib/motion.svelte';
  import { applyConsolePrefs } from '#lib/shell/prefs.svelte';
  import { getKnobs } from '#lib/api/settings';
  import { pausedFromSettings } from '#lib/screens/controls/api';
  import { signal } from '#lib/motion/signal.svelte';
  import { startIdle } from '#lib/motion/idle.svelte';
  import { shortcuts } from '#lib/nav/shortcuts.svelte';
  import { mandate } from '#lib/shell/mandate.svelte';
  import { freshness } from '#lib/shell/freshness.svelte';
  import { setFavicon } from '#lib/favicon';
  import { setKill } from '#lib/shell/apps';
  import { session } from '#lib/api/session.svelte';
  import { who } from '#lib/mandate/me.svelte';

  let { children } = $props();

  who.start();
  theme.start();
  motion.start();
  shortcuts.start();
  freshness.start();
  // The live event stream is for admin wallets only (the core refuses everyone else), so no other visitor opens it.
  void who.ready.then(() => { if (who.admin) tape.start(); });
  signal.start();
  startIdle();
  startBridge(queryClient);
  setResponseListener((at) => freshness.observe(at));
  // Whether this browser is signed in (the top bar lock, and a write asks before sending when it is not).
  $effect(() => { void session.refresh(); });

  const desk = new MediaQuery('(width >= 1024px)');
  const touch = new MediaQuery('(hover: none) and (pointer: coarse)');

  const settings = createQuery(() => ({ queryKey: keys.settings.all(), queryFn: listSettings, staleTime: 60_000, enabled: who.admin }), () => queryClient);
  const jobs = createQuery(() => ({ queryKey: keys.job.all(), queryFn: listJobs, staleTime: 60_000, enabled: who.admin }), () => queryClient);
  const needs = createQuery(() => ({ queryKey: keys.needs_you.all(), queryFn: getNeedsYou, staleTime: 60_000, enabled: who.admin }), () => queryClient);
  // Kill switch: POST /api/kill only from Stop everything inside the dialog, POST /api/resume
  // only from Resume inside its dialog. Pessimistic: the state flips when the settings refetch lands. It stops every
  // app, so it lives here and both layouts call it.
  const kill = createMutation(() => ({
    mutationFn: (on: boolean) => (on ? postKill() : postResume()),
    onMutate: (on: boolean) => { if (on) mandate.state = 'stopping'; },
    onSettled: () => { for (const k of [keys.settings.all(), keys.job.all(), keys.needs_you.all(), ['platform', 'apps']]) queryClient.invalidateQueries({ queryKey: k }); },
  }), () => queryClient);
  setKill({ stop: () => kill.mutateAsync(true), resume: () => kill.mutateAsync(false) });

  // The console's own settings (motion, density, first page) from Settings. The layout sits outside the query
  // provider it renders, so it reads the shared client directly and re-applies whenever the knobs query updates.
  $effect(() => {
    if (!who.admin) return;
    const key = keys.settings.one('knobs');
    const apply = () => { const d = queryClient.getQueryData<Awaited<ReturnType<typeof getKnobs>>>(key); if (d) applyConsolePrefs(d.sections, page.url.pathname, (to) => goto(to)); };
    queryClient.fetchQuery({ queryKey: key, queryFn: getKnobs, staleTime: 60_000, retry: false }).then(apply, () => undefined);
    return queryClient.getQueryCache().subscribe((e) => { if (e.type === 'updated' && JSON.stringify(e.query.queryKey) === JSON.stringify(key)) apply(); });
  });
  $effect(() => {
    const s = settings.data as Setting[] | undefined;
    const j = (jobs.data as Job[] | undefined) ?? [];
    mandate.queued = j.filter((x) => x.status === 'queued').length;
    mandate.running = j.filter((x) => x.status === 'running').length;
    mandate.needsYou = needs.data?.rows?.length ?? 0;
    mandate.signoff = Number(needs.data?.rows?.find((r) => r.kind === 'signoff')?.number ?? 0) || 0;
    mandate.serviceWait = needs.data?.service_wait ?? null;
    if (kill.isPending && kill.variables) return;
    if (settings.isError || !s) { mandate.state = 'unknown'; return; }
    mandate.pausedStages = pausedFromSettings(s);
    const k = s.find((x) => x.key === 'kill_switch');
    mandate.state = k?.value === true ? 'paused' : 'running';
    mandate.pausedAt = k?.value === true ? k.updated_at : null;
  });

  // Favicon: regenerate on every state change and on every data-theme change.
  let themeAttr = $state(typeof document === 'undefined' ? 'paper' : document.documentElement.dataset.theme);
  $effect(() => {
    const mo = new MutationObserver(() => { themeAttr = document.documentElement.dataset.theme; });
    mo.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
    return () => mo.disconnect();
  });
  $effect(() => {
    void themeAttr;
    setFavicon(mandate.needsYou > 0 ? { kind: 'needs', count: mandate.needsYou } : mandate.paused ? { kind: 'paused' } : mandate.running > 0 ? { kind: 'running' } : { kind: 'idle' });
  });

  function keydown(e: KeyboardEvent) {
    if (['Tab', 'ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', 'Enter', 'Escape', ' '].includes(e.key) || e.key.length === 1) document.documentElement.dataset.input = 'keyboard';
    shortcuts.handle(e);
  }
  // Phone toasts clear the research tab bar and kill bar (56 + 56 + 16); the platform pages have neither. Per side,
  // because a string offset applies to all four sides; mobileOffset because svelte-sonner ignores offset below 600 px.
  const onPlatform = $derived(page.url.pathname === '/research/platform' || page.url.pathname.startsWith('/research/platform/'));
  const phoneOffset = $derived({ bottom: onPlatform ? 'calc(16px + env(safe-area-inset-bottom))' : 'calc(128px + env(safe-area-inset-bottom))', left: '16px', right: '16px' });
</script>

<svelte:window onkeydown={keydown} onpointerdown={() => (document.documentElement.dataset.input = 'pointer')} />

<QueryClientProvider client={queryClient}>
  <Tooltip.Provider delayDuration={200} skipDelayDuration={300} disabled={touch.current}>
    <a class="skip" href="#content">Skip to content</a>
    {@render children()}
  </Tooltip.Provider>
  <TipLayer />
  <Toaster position={desk.current ? 'bottom-right' : 'bottom-center'} visibleToasts={1} duration={4000} expand={false} swipeDirections={[]} richColors={false} closeButton={false} offset={desk.current ? undefined : phoneOffset} mobileOffset={phoneOffset} />
</QueryClientProvider>
