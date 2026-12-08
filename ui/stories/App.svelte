<!--
  The stories app: each shared component in each state, in Paper and Night, with motion full, reduced or none.
  The address selects them: #story=<id>&theme=paper|night&motion=full|reduced|none. With no story, it lists all stories.
  Each story file is stories/<id>.story.svelte, with a module export `meta` ({ title, group }).
  The story tests (tests/stories.spec.ts) open each story in the two themes and in reduced motion.
  They run axe and capture frames.
-->
<script lang="ts">
  import type { Component } from 'svelte';
  import { UiProvider, clock } from '../src';
  import { motion } from '../src/motion/motion.svelte';

  type Meta = { title: string; group: string; note?: string };
  type Mod = { default: Component; meta: Meta };
  const mods = import.meta.glob<Mod>('./*.story.svelte', { eager: true });
  const stories = Object.entries(mods)
    .map(([path, m]) => ({ id: path.replace('./', '').replace('.story.svelte', ''), ...m.meta, C: m.default }))
    .sort((a, b) => a.group.localeCompare(b.group) || a.title.localeCompare(b.title));

  const read = () => new URLSearchParams(location.hash.slice(1));
  let params = $state(read());
  const id = $derived(params.get('story'));
  const theme = $derived(params.get('theme') === 'night' ? 'night' : 'paper');
  const mode = $derived((params.get('motion') ?? 'full') as 'full' | 'reduced' | 'none');
  const current = $derived(stories.find((s) => s.id === id));

  $effect(() => {
    document.documentElement.dataset.theme = theme;
    document.documentElement.dataset.motion = mode;
    motion.pref = mode;
  });
  motion.start();
  clock.start();
  const go = (next: Record<string, string>) => {
    const p = read();
    for (const [k, v] of Object.entries(next)) p.set(k, v);
    location.hash = p.toString();
  };
  const groups = $derived([...new Set(stories.map((s) => s.group))]);
</script>

<svelte:window onhashchange={() => (params = read())} />

<UiProvider>
  <div class="frame">
    <header class="bar">
      <a class="home" href="#index">Platform UI</a>
      {#if current}<span class="t-label crumb">{current.group} · {current.title}</span>{/if}
      <span class="sp"></span>
      <div class="seg" role="group" aria-label="Theme">
        <button type="button" aria-pressed={theme === 'paper'} onclick={() => go({ theme: 'paper' })}>Paper</button>
        <button type="button" aria-pressed={theme === 'night'} onclick={() => go({ theme: 'night' })}>Night</button>
      </div>
      <div class="seg" role="group" aria-label="Motion">
        {#each ['full', 'reduced', 'none'] as m (m)}
          <button type="button" aria-pressed={mode === m} onclick={() => go({ motion: m })}>{m}</button>
        {/each}
      </div>
    </header>
    <main class="main" data-story={current?.id ?? 'index'}>
      {#if current}
        {#key current.id}<current.C />{/key}
      {:else}
        <h1 class="t-title">Platform UI</h1>
        <p class="muted">{stories.length} stories. The shared design system both consoles import.</p>
        {#each groups as g (g)}
          <section class="grp">
            <h2 class="t-label">{g}</h2>
            <ul>
              {#each stories.filter((s) => s.group === g) as s (s.id)}
                <li><a href={`#story=${s.id}&theme=${theme}&motion=${mode}`} data-story-link={s.id}>{s.title}</a>{#if s.note}<span class="muted"> · {s.note}</span>{/if}</li>
              {/each}
            </ul>
          </section>
        {/each}
      {/if}
    </main>
  </div>
</UiProvider>

<style>
  .frame { min-height: 100dvh; background: var(--bg-app); color: var(--fg); }
  .bar { position: sticky; top: 0; z-index: 10; display: flex; align-items: center; gap: var(--size-3); height: 48px; padding: 0 var(--size-6); background: var(--bg-app); border-bottom: 1px solid var(--border-subtle); }
  .home { font-weight: 600; text-decoration: none; }
  .crumb { color: var(--fg-muted); }
  .sp { flex: 1; }
  .seg { display: inline-flex; gap: 2px; padding: 3px; border-radius: var(--radius-control); background: var(--bg-element); }
  .seg button { height: 26px; padding: 0 10px; border: 1px solid transparent; border-radius: calc(var(--radius-control) - 2px); background: none; color: var(--fg-muted); font: inherit; font-size: var(--text-secondary); font-weight: 500; }
  .seg button[aria-pressed='true'] { background: var(--bg-surface); border-color: var(--border-subtle); color: var(--fg); box-shadow: var(--shadow-xs); }
  .main { max-width: 1408px; margin: 0 auto; padding: var(--size-8) var(--size-6) 96px; }
  .grp { margin-top: var(--size-8); padding-top: var(--size-3); border-top: 1px solid var(--border-subtle); }
  .grp ul { margin: var(--size-2) 0 0; padding: 0; list-style: none; display: grid; gap: var(--size-1); }
  @media (width < 640px) { .bar { padding: 0 var(--size-4); flex-wrap: wrap; height: auto; padding-block: var(--size-2); } .main { padding: var(--size-6) var(--size-4) 64px; } }
</style>
