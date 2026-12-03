<!-- The status pill (the prototype's stamp): tinted and round, a dot or glyph, one word, an optional time.
     kind: '' (red: broken, stopped, refused), warn, ok, pen (people), ink (neutral). -->
<script lang="ts">
  import Icon from './Icon.svelte';
  import type { GlyphName } from './glyphs';
  let { text, date = '', kind = '', icon, lg = false, settle = false }: { text: string; date?: string; kind?: '' | 'warn' | 'ok' | 'pen' | 'ink'; icon?: GlyphName; lg?: boolean; settle?: boolean } = $props();
</script>

<span class="stampmark {kind}" class:lg class:stamp-in={settle}><b>{#if icon}<Icon name={icon} />{/if}{text}</b>{#if date}<span>{date}</span>{/if}</span>
