<!-- A banner: a tinted rounded card with a glyph, one sentence and at most one button.
     kind: '' (amber: paused, stale, reports only), stop (red: stopped), demo (green: recorded data, the demo team). -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import Icon from './Icon.svelte';
  import type { GlyphName } from './glyphs';
  let { kind = '', icon, children, action }: { kind?: '' | 'stop' | 'demo'; icon: GlyphName; children: Snippet; action?: Snippet } = $props();
</script>

<div class="banner {kind}" role={kind === 'stop' ? 'alert' : 'status'}><Icon name={icon} /><span>{@render children()}</span>{#if action}{@render action()}{:else}<span></span>{/if}</div>
