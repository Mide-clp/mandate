<!--
  InkSection: the one inverted block per screen (component-effects-studio "Inverted ink section"; Newsprint). Ink
  background, paper text, a 4/8 split: the title and an optional call to action on the left, numbered steps on the
  right with mono numerals in the danger accent. The action is a pill whose fill grows from the left on hover and
  focus (260 ms) and inverts its text. Reduced motion: the fill swaps at once.
  Props: kicker, title, steps ({ n, head, line }[]), action ({ label, href } or null).
-->
<script lang="ts">
  import Glyph from './Glyph.svelte';
  let { kicker, title, steps, action = null }: {
    kicker: string; title: string; steps: { n: string; head: string; line: string }[]; action?: { label: string; href: string } | null;
  } = $props();
</script>

<section class="ink" data-component="InkSection" aria-label={title}>
  <div class="lead">
    <p class="t-label kicker">{kicker}</p>
    <h2 class="title">{title}</h2>
    {#if action}
      <a class="pill" href={action.href}><span class="label">{action.label}</span><span class="orb" aria-hidden="true"><Glyph name="arrow-up-right" /></span></a>
    {/if}
  </div>
  <ol class="steps">
    {#each steps as s (s.n)}
      <li><span class="n">{s.n}</span><span class="txt"><b>{s.head}</b><span>{s.line}</span></span></li>
    {/each}
  </ol>
</section>

<style>
  .ink { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-6); padding: var(--size-6); background: var(--fg); color: var(--bg-app); }
  @media (width >= 1024px) { .ink { grid-template-columns: minmax(0, 4fr) minmax(0, 8fr); padding: 28px; } }
  .kicker { margin: 0 0 var(--size-2); opacity: 0.7; }
  .title { margin: 0 0 var(--size-5); font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); font-weight: 500; max-width: 18ch; }
  .steps { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--size-4); }
  li { display: grid; grid-template-columns: 48px minmax(0, 1fr); gap: var(--size-3); align-items: baseline; padding-bottom: var(--size-4); border-bottom: 1px solid color-mix(in oklch, var(--bg-app) 18%, transparent); }
  li:last-child { border-bottom: 0; padding-bottom: 0; }
  .n { font-family: var(--font-figure); font-variant-numeric: var(--figure-numeric); font-size: var(--text-h1); line-height: var(--text-h1-lh); color: var(--effect-on-ink-down); }
  .txt { display: grid; gap: 2px; }
  .txt b { font-weight: 500; }
  .txt span { opacity: 0.74; }
  .pill { position: relative; isolation: isolate; overflow: hidden; display: inline-flex; align-items: center; gap: 10px; height: var(--control-lg); padding: 0 6px 0 20px; border-radius: var(--radius-pill); border: 1px solid color-mix(in oklch, var(--bg-app) 40%, transparent); color: var(--bg-app); text-decoration: none; font-weight: 500; cursor: pointer; }
  .pill::before { content: ""; position: absolute; inset: 0; z-index: -1; border-radius: inherit; background: var(--bg-app); scale: 0 1; transform-origin: right; }
  .pill:hover::before, .pill:focus-visible::before { scale: 1 1; transform-origin: left; }
  .pill:hover, .pill:focus-visible { color: var(--fg); }
  .orb { display: grid; place-items: center; width: var(--control-md); height: var(--control-md); border-radius: var(--radius-pill); background: var(--solid-danger); color: var(--solid-danger-contrast); }
  @media (prefers-reduced-motion: no-preference) {
    .pill::before { transition: scale 260ms var(--ease-enter); }
    .orb { transition: translate 260ms var(--ease-enter); }
    .pill:hover .orb { translate: -2px 0; }
  }
</style>
