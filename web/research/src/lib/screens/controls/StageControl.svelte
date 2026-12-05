<!--
  StageControl: a stage page's own on and off switch, wired (pause controls, migration 0032). The one line a stage page
  needs at its top: <StageControl stage="research" variant="banner" />. Reads GET /api/controls/{stage}, writes POST
  /api/controls/{stage}/pause or /resume through StageSwitch's confirm, toasts the change and refreshes the queue,
  Needs you and the top bar mark. Props: stage (a stable key), variant (banner by default), help, budget (also show the
  stage's daily AI budget under the switch, editable in place, as on Controls; the Themes page uses it).
-->
<script lang="ts">
  import { toast } from 'svelte-sonner';
  import StageSwitch from '#lib/components/StageSwitch.svelte';
  import StageBudget from './StageBudget.svelte';
  import { useStage, useStageWrite } from './query';
  import type { StageKey } from './api';

  let { stage, variant = 'banner', help = false, budget = false }: { stage: StageKey; variant?: 'row' | 'banner'; help?: boolean; budget?: boolean } = $props();
  const q = useStage(() => stage);
  const write = useStageWrite();
  async function onset(paused: boolean) {
    const a = await write.mutateAsync({ key: stage, paused });
    const name = a.stage.key === 'all' ? 'Everything' : a.stage.label;
    toast(a.changed ? `${name} ${paused ? 'paused' : 'resumed'}. ${a.stage.behind}.` : `${name} was already ${paused ? 'paused' : 'running'}.`);
  }
</script>

{#if budget && q.data}
  <StageSwitch view={q.data} {variant} {help} {onset}><StageBudget view={q.data} /></StageSwitch>
{:else}
  <StageSwitch view={q.data} {variant} {help} {onset} error={q.isError ? (q.error as Error).message : undefined} />
{/if}
