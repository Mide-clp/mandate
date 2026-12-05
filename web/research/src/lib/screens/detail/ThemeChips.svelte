<!--
  ThemeChips: the asset page's themes block (docs/plan/themes.md): the market themes this coin belongs to, from GET
  /api/subjects/{id}/themes, each a tag to the theme's page with this coin's role. Its own small block, apart from the
  header's label chips; it renders nothing at all while loading, on an error, or when the coin belongs to no theme.
  Props: subjectId.
-->
<script lang="ts">
  import BlockHead from '#lib/components/BlockHead.svelte';
  import ThemeTags from '#lib/components/themes/ThemeTags.svelte';
  import { useSubjectThemes } from '#lib/screens/themes/query';
  let { subjectId }: { subjectId: string } = $props();
  const q = useSubjectThemes(() => subjectId);
  const themes = $derived(q.data?.themes ?? []);
</script>

{#if themes.length}
  <section aria-labelledby="themes-h" data-block="themes">
    <BlockHead id="themes-h" label="Themes" meta={themes.length === 1 ? 'the narrative it moves with' : 'the narratives it moves with'} />
    <ThemeTags {themes} />
  </section>
{/if}
