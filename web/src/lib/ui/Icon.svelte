<!-- One glyph from Mandate's drawn set. Decorative: the word beside it carries the meaning. -->
<script lang="ts">
  import { glyphs, type GlyphName } from './glyphs';
  let { name, size, style = '' }: { name: GlyphName; size?: number; style?: string } = $props();
</script>

<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" width={size} height={size} {style}><path d={glyphs[name] ?? glyphs.dot} /></svg>
