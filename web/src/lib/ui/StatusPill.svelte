<!-- The status pill (the prototype's stamp): tinted and round, a dot or glyph, one word, an optional time. A status
     is never a control (cross-check finding 5): the pill is plain words and is not focusable; its help, when the copy
     file has a sentence for it, is a separate "?" mark beside the pill, the two kept together (.hb). help={false}, or
     a pill inside a link or button, shows no mark.
     kind: '' (red: broken, stopped, refused), warn, ok, pen (people), ink (neutral). -->
<script lang="ts">
  import Icon from './Icon.svelte';
  import Help from './Help.svelte';
  import type { GlyphName } from './glyphs';
  let { text, date = '', kind = '', icon, lg = false, settle = false, help = true }: { help?: boolean; text: string; date?: string; kind?: '' | 'warn' | 'ok' | 'pen' | 'ink'; icon?: GlyphName; lg?: boolean; settle?: boolean } = $props();
</script>

{#snippet pill()}<span class="stampmark {kind}" class:lg class:stamp-in={settle}><b>{#if icon}<Icon name={icon} />{/if}{text}</b>{#if date}<span>{date}</span>{/if}</span>{/snippet}
{#if help}<Help label={text}>{@render pill()}</Help>{:else}{@render pill()}{/if}
