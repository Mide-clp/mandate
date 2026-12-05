<!--
  TurnPill: the stage's precise control for its main axis (interaction-feel: the turn pill). A rounded group of
  three: back, a middle button or label, forward. The Subject page turns the medallion a quarter left, a full circle
  and a quarter right; the Deep dive and AI session pages step through roles and steps.
  Props: label (group name), back and forward ({ label, icon, onclick }), middle ({ label, text, onclick? }).
-->
<script lang="ts">
  type B = { label: string; icon: string[]; onclick: () => void };
  let { label, back, forward, middle }: { label: string; back: B; forward: B; middle: { label: string; text: string; onclick?: () => void } } = $props();
</script>

<div class="turn" role="group" aria-label={label} data-component="TurnPill">
  <button type="button" aria-label={back.label} onclick={back.onclick}><svg viewBox="0 0 24 24" role="presentation">{#each back.icon as d (d)}<path {d} />{/each}</svg></button>
  {#if middle.onclick}<button type="button" class="mid t-data" aria-label={middle.label} onclick={middle.onclick}>{middle.text}</button>{:else}<span class="mid t-data" aria-label={middle.label}>{middle.text}</span>{/if}
  <button type="button" aria-label={forward.label} onclick={forward.onclick}><svg viewBox="0 0 24 24" role="presentation">{#each forward.icon as d (d)}<path {d} />{/each}</svg></button>
</div>

<style>
  .turn { display: flex; align-items: center; gap: 2px; padding: 3px var(--size-1); border-radius: var(--radius-pill); background: var(--bg-app); border: 1px solid var(--border-subtle); }
  button { height: 30px; min-width: 30px; padding: 0 var(--size-2); border-radius: var(--radius-pill); display: grid; place-items: center; cursor: pointer; }
  button:hover { background: var(--layer-hover); }
  button:active { scale: 0.96; }
  .mid { padding: 0 var(--size-2); white-space: nowrap; }
  svg { width: 16px; height: 16px; fill: none; stroke: currentColor; stroke-width: 1.5; stroke-linecap: round; stroke-linejoin: round; }
</style>
