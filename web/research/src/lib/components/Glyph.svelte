<!-- Pass-through (decision D23): Glyph lives in platform/ui; this path stays so no screen changes. -->
<script lang="ts" module>
  export { glyphs, glyphNames, type GlyphName } from '@platform/ui/components/Glyph.svelte';
</script>
<script lang="ts">
  import type { ComponentProps } from 'svelte';
  import Shared from '@platform/ui/components/Glyph.svelte';
  let props: ComponentProps<typeof Shared> = $props();
</script>

<Shared {...props} />
