<!-- A condition's state or a check tile's level: colour, word and glyph. -->
<script lang="ts">
  import Icon from '$lib/ui/Icon.svelte';
  import { STATE, LEVEL } from '$lib/desk';
  let { s, text, level = false }: { s: string; text?: string; level?: boolean } = $props();
  const w = $derived((level ? LEVEL[s] : STATE[s]) ?? (level ? LEVEL.unknown : STATE.unknown));
  const cls = $derived(level ? { ok: 'holds', watch: 'out', risk: 'broken', unknown: 'unknown' }[s] ?? 'unknown' : s);
</script>

<span class="stw {cls}"><Icon name={w[1]} />{text ?? w[0]}</span>
