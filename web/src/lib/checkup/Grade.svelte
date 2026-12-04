<!-- A part's grade on the check-up: Needs work, Good, Could not check, Not graded, Not shown, 2 market days or Not
     checked yet, as a status pill with its glyph. The word is its own help mark. -->
<script lang="ts">
  import StatusPill from '$lib/ui/StatusPill.svelte';
  import type { GradeKey } from '$lib/checkup';
  import type { GlyphName } from '$lib/ui/glyphs';
  let { g, shown = false }: { g: GradeKey; shown?: boolean } = $props();
  const W: Record<GradeKey, [string, '' | 'ok' | 'warn' | 'ink', GlyphName]> = {
    work: ['Needs work', '', 'alert'],
    good: ['Good', 'ok', 'check'],
    unknown: ['Could not check', 'warn', 'clock'],
    none: ['Not graded', 'ink', 'dot'],
    days: ['2 market days', 'ink', 'calendar'],
    notyet: ['Not checked yet', 'ink', 'clock']
  };
  // a row of the signing table that Solana does not show reads Not shown
  const w = $derived(shown && g === 'none' ? (['Not shown', 'ink', 'dot'] as const) : W[g]);
</script>

<StatusPill text={w[0]} kind={w[1]} icon={w[2]} />
