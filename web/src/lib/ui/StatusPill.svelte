<!-- help: the word is its own help mark (dotted) when the copy file has a sentence for it; pass help={false} when
     the pill sits inside a button or link (a mark is never put inside another control).
     The status pill (the prototype's stamp): tinted and round, a dot or glyph, one word, an optional time.
     kind: '' (red: broken, stopped, refused), warn, ok, pen (people), ink (neutral). -->
<script lang="ts">
  import Icon from './Icon.svelte';
  import Help from './Help.svelte';
  import type { GlyphName } from './glyphs';
  let { text, date = '', kind = '', icon, lg = false, settle = false, help = true }: { help?: boolean; text: string; date?: string; kind?: '' | 'warn' | 'ok' | 'pen' | 'ink'; icon?: GlyphName; lg?: boolean; settle?: boolean } = $props();
</script>

<span class="stampmark {kind}" class:lg class:stamp-in={settle}><b>{#if icon}<Icon name={icon} />{/if}{#if help}<span class="nohelp-click" role="presentation" onclick={(e) => e.stopPropagation()}><Help label={text}>{text}</Help></span>{:else}{text}{/if}</b>{#if date}<span>{date}</span>{/if}</span>
