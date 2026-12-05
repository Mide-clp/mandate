<!--
  StepPanel: the AI session page's detail panel for the selected step (interaction-feel: the panel swap). Which step
  of how many and when, the action's name, the one-line summary of what it touched, and exactly what it sent, pretty
  printed; the close look shows the whole input instead of its first lines. With no step selected (a session that took
  no action), it says so and shows how the session ended. Children swap in 45 ms apart when the step changes.
  Props: key, dir, index, total, tool, at, summary, input (JSON text), full (close look on), ending (last line).
-->
<script lang="ts">
  import { swapIn } from './swap';
  let { key, dir, index, total, tool, at, summary, input, full, ending }: { key: string; dir: number; index: number; total: number; tool: string | null; at: string | null; summary: string; input: string; full: boolean; ending: string } = $props();
  const shown = $derived(full ? input : input.split('\n').slice(0, 14).join('\n') + (input.split('\n').length > 14 ? '\n...' : ''));
</script>

<article class="card" use:swapIn={{ key, dir }} data-block="lede" data-component="StepPanel">
  {#if tool}
    <p class="t-label eyebrow">Step {index} of {total}{at ? ` · ${at} UTC` : ''}</p>
    <h2 class="name">{tool}</h2>
    <p class="lead t-secondary" data-mono>{summary || 'no arguments'}</p>
    <h3 class="t-label sect">What it sent</h3>
    <pre class="input" data-raw>{shown}</pre>
  {:else}
    <p class="t-label eyebrow">No step selected</p>
    <h2 class="name">No actions</h2>
    <p class="lead">This session took no action before it ended.</p>
  {/if}
  <h3 class="t-label sect">How it ended</h3>
  <p class="t-secondary end">{ending}</p>
</article>

<style>
  .card { display: flex; flex-direction: column; padding-left: 2px; }
  .eyebrow { margin: 0; color: var(--fg-muted); }
  .name { margin: var(--size-1) 0 0; font-size: var(--text-h1); line-height: var(--text-h1-lh); letter-spacing: var(--tracking-h1); overflow-wrap: anywhere; }
  .lead { margin: var(--size-2) 0 0; white-space: normal; overflow-wrap: anywhere; color: var(--fg-muted); }
  .sect { margin: var(--size-4) 0 0; padding-top: var(--size-3); border-top: 1px solid var(--border-subtle); color: var(--fg-muted); }
  .input { margin: var(--size-2) 0 0; padding: var(--size-3); background: var(--bg-subtle); border-radius: var(--radius-md); font-size: var(--text-label); line-height: var(--text-label-lh); white-space: pre-wrap; overflow-wrap: anywhere; }
  .end { margin: var(--size-2) 0 0; }
</style>
