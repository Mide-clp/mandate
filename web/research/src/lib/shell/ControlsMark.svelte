<!--
  ControlsMark: the top bar's way into the pause controls (migration 0032). While nothing is paused it is a quiet
  sliders glyph; while any section is paused it becomes a warning pill that says how many ("2 paused", "All paused"),
  so a paused mandate is never a surprise. Either opens the Controls sheet (a right overlay, like the shortcut sheet)
  with the overview. The paused set is read from the settings rows the shell already loads, so the bar adds no
  request; the sheet fetches GET /api/controls only while it is open. While nothing is paused but your own jobs wait
  because every AI service they may use is at its own cap or off (13 Oct 2026), the pill says that instead
  ("6 wait for AI"), its label the core's sentence ("6 deep dives wait for an AI service: DeepSeek's cap is reached").
  Props: paused (stage keys), waiting (GET /api/needs_you service_wait, or null), hand (44 px target on the phone bar).
-->
<script lang="ts">
  import { Dialog } from 'bits-ui';
  import Glyph from '#lib/components/Glyph.svelte';
  import Button from '#lib/components/Button.svelte';
  import ControlsPanel from '#lib/screens/controls/ControlsPanel.svelte';
  import type { StageKey } from '#lib/screens/controls/api';

  let { paused = [], waiting = null, hand = false }: { paused?: StageKey[]; waiting?: { count: number; sentence: string; pill: string } | null; hand?: boolean } = $props();
  let open = $state(false);
  const all = $derived(paused.includes('all'));
  const svc = $derived(!paused.length && !!waiting && waiting.count > 0);
  const on = $derived(paused.length > 0 || svc);
  const words = $derived(all ? 'All paused' : paused.length ? `${paused.length} paused` : svc ? waiting!.pill : 'Controls');
  const tail = $derived(waiting && waiting.count > 0 ? ` ${waiting.sentence}` : '');
  const label = $derived(all ? `Everything is paused.${tail} Open the controls` : paused.length ? `${paused.length} ${paused.length === 1 ? 'section is' : 'sections are'} paused.${tail} Open the controls` : svc ? `${waiting!.sentence} Open the controls` : 'Open the pause controls');
</script>

<button type="button" class="mark" class:hand class:on data-component="ControlsMark" data-paused={paused.length || undefined} data-service-wait={svc ? waiting!.count : undefined}
  aria-label={label} data-tip={label} aria-haspopup="dialog" onclick={() => (open = true)}>
  <Glyph name={paused.length ? 'pause' : svc ? 'clock' : 'sliders-horizontal'} size={hand ? 20 : 16} />{#if on}<span class="t-label w">{words}</span>{/if}
</button>

<Dialog.Root bind:open>
  <Dialog.Portal>
    <Dialog.Overlay class="sheet-scrim" />
    <Dialog.Content class="sheet-panel" data-motion="enter exit" data-sheet="controls">
      <header class="head">
        <Dialog.Title class="t-heading">Controls</Dialog.Title>
        <Dialog.Close>{#snippet child({ props })}<Button {...props} glyph="x" iconOnly aria-label="Close the controls">Close</Button>{/snippet}</Dialog.Close>
      </header>
      <ControlsPanel compact onnavigate={() => (open = false)} />
      <p class="t-secondary more"><a class="u" href="/research/admin/controls" onclick={() => (open = false)}>Open the full controls page</a></p>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>

<style>
  .mark { display: inline-flex; align-items: center; gap: var(--size-1); height: var(--size-8); min-width: var(--size-8); padding: 0 var(--size-2); justify-content: center; border: 0; border-radius: var(--radius-pill); background: none; color: var(--fg-muted); cursor: pointer; flex: none; }
  .mark.hand { height: var(--row-touch); min-width: var(--row-touch); }
  .mark.on { background: var(--bg-warning-subtle); color: var(--fg-warning-strong); box-shadow: inset 0 0 0 1px var(--border-warning-subtle); }
  .w { white-space: nowrap; }
  @media (hover: hover) { .mark:not(.on):hover { color: var(--fg); background: var(--bg-element-hover); } .mark.on:hover { background: var(--bg-warning); } }
  .mark:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .head { display: flex; align-items: center; justify-content: space-between; height: var(--size-12); }
  .more { margin: var(--size-4) 0 0; color: var(--fg-muted); }
  .u { color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; }
</style>
