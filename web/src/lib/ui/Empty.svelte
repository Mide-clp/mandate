<!-- First use: a finished example, labelled "Example", and one action. Never an empty box with nothing to learn from. -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  let { title, body = '', example, action }: { title: string; body?: string; example?: Snippet; action?: Snippet } = $props();
</script>

<div class="empty-m">
  <h2>{title}</h2>
  {#if body}<p class="muted">{body}</p>{/if}
  {#if example}<div class="example-m" aria-label="Example">{@render example()}<span class="exl">Example</span></div>{/if}
  {#if action}<div class="act">{@render action()}</div>{/if}
</div>

<style>
  .empty-m { display: grid; gap: 6px; max-width: 720px; padding: 8px 0; }
  h2 { font: 600 24px/1.25 var(--f-hand); letter-spacing: -0.01em; }
  .muted { margin-bottom: 10px; }
  .example-m { position: relative; background: var(--stock); border-radius: 12px; padding: 4px; opacity: 0.92; margin-top: 10px; }
  .exl { position: absolute; top: -10px; right: 12px; font: 600 12px var(--f-form); background: var(--ink); color: var(--field); padding: 2px 10px; border-radius: 10px; }
  .act { margin-top: 14px; }
</style>
