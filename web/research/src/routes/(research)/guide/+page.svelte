<script lang="ts">
  /*
    Guide (build/guide, 11 Oct 2026): how the mandate works and what every word means, for someone new to it. The
    hero (decision region) opens with the six parts as pills; the list region holds the parts: How it works (the
    film and the scroll story), You stay in charge and Finding and following (illustrated features, updated 13 Oct
    2026 for sign-off, controls, step budgets, restarts, sources, lists, the asset page, stocks, theses and themes),
    A tour of the pages, Words you will see (the glossary, deep linked as /guide#term-<slug>) and Keys.
    Reads, all GET: the budgets, controls, sign-off, the Find new stage and the knobs, so every figure it quotes is
    the mandate's own (live.svelte.ts). It writes nothing.
  */
  import { Screen } from '#lib/components';
  import GuideHero from '#lib/screens/guide/GuideHero.svelte';
  import GuideBody from '#lib/screens/guide/GuideBody.svelte';
  import { terms } from '#lib/copy/glossary';
  import { tour } from '#lib/screens/guide/pages';
  import { stages } from '#lib/screens/guide/journey';
  import { shortcutRows } from '#lib/nav/shortcuts.svelte';

  const parts = [
    { href: '#how-it-works', label: 'How it works' }, { href: '#in-charge', label: 'You stay in charge' },
    { href: '#following', label: 'Finding and following' }, { href: '#tour', label: 'The pages' },
    { href: '#words', label: 'Words you will see' }, { href: '#keys', label: 'Keys' },
  ];
  const stats = [
    { n: stages.length, label: 'Steps' }, { n: tour.length, label: 'Pages' },
    { n: terms.length, label: 'Words' }, { n: shortcutRows.length, label: 'Shortcuts' },
  ];
</script>

<Screen id="guide" title="Guide" mastMeta={`${terms.length} words explained`}>
  {#snippet decision()}<GuideHero {stats} {parts} />{/snippet}
  {#snippet note()}{/snippet}
  {#snippet list()}<GuideBody />{/snippet}
  {#snippet inspector()}{/snippet}
</Screen>
