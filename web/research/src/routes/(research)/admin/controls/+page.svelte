<script lang="ts">
  /*
    Controls (12 Oct 2026; the operator: "the ability to pause mandate in general and also ability to pause section like
    'find new' 'research' etc"). Wireframe docs/design/wireframes/signoff-controls.md. The overview at full width: the
    state in one sentence, Pause everything, one switch per section with what waits behind it and who paused it, and
    the sign-off switch. The same panel opens from the top bar. A pause lets running work finish; Stop everything in
    the top bar stays the emergency stop.
  */
  import { Screen, BlockHead, Inspector } from '#lib/components';
  import ControlsPanel from '#lib/screens/controls/ControlsPanel.svelte';
</script>

<Screen id="controls" title="Controls">
  {#snippet decision()}
    <section aria-labelledby="ctl-h" class="wrap">
      <BlockHead id="ctl-h" label="Pause controls" meta="running work always finishes" />
      <ControlsPanel />
    </section>
  {/snippet}
  {#snippet note()}{/snippet}
  {#snippet list()}{/snippet}
  {#snippet inspector()}<Inspector open={false} kind="Section" />{/snippet}
</Screen>

<style>
  .wrap { display: grid; gap: var(--size-4); max-width: var(--layout-content-max); }
</style>
