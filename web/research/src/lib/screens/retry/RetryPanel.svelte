<!--
  RetryPanel: Try this step again beside why the step stopped (operator: "queue back a step myself from the website in
  case I see a good in it"). Left, why it stopped in plain words with the fix when one is known; right, the action:
  the primary "Try this step again" with what it redoes underneath (the cost is in the confirm, read fresh), or the
  plain reason it cannot run, or, once queued, how it is going as a lozenge and one live sentence (its place in the
  line while it waits its turn, with a link to the Queue page) with Undo while the job has not started. Every sentence comes from the core's preview. compact drops the why (Activity's detail panel
  already shows the cause) and uses the small button. Presentational: the container (RetryStep) owns the requests.
  Props: preview (RetryPreview or null while unknown), compact, asking (the preview is being read for the confirm),
  undoing, onretry, onundo.
-->
<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import StatusLozenge from '#lib/components/StatusLozenge.svelte';
  import RawDisclosure from '#lib/screens/activity/RawDisclosure.svelte';
  import type { RetryPreview } from './api';

  let { preview, compact = false, asking = false, undoing = false, onretry, onundo }: {
    preview: RetryPreview | null; compact?: boolean; asking?: boolean; undoing?: boolean; onretry: () => void; onundo: (retryId: string) => void;
  } = $props();

  const pending = $derived(preview?.pending ?? null);
  const moving = $derived(!!pending && ['queued', 'waiting', 'running'].includes(pending.state));
  const lozenge = $derived(pending?.state === 'running' ? 'running' : pending?.state === 'done' ? 'done' : pending?.state === 'failed' ? 'failed' : 'queued');
  const word = $derived(pending?.state === 'running' ? 'Running again' : pending?.state === 'done' ? 'Done' : pending?.state === 'failed' ? 'Stopped again' : pending?.state === 'waiting' ? 'Waiting' : 'Queued again');
  // the AI state belongs beside the action: with every service off, or the kill switch on, say the job will wait
  const aiLine = $derived(preview && preview.retryable && (preview.cost.all_off || preview.cost.waiting) ? preview.lines.find((l) => /AI service|right now/.test(l)) ?? null : null);
  const why = $derived(compact ? null : preview?.why ?? null);
  const id = $props.id();
</script>

<section class="retry" class:compact data-component="RetryPanel" data-state={moving ? pending!.state : preview?.retryable ? 'ready' : preview ? 'blocked' : 'unknown'} aria-labelledby={`${id}-h`}>
  <h2 class="sr-only" id={`${id}-h`}>Try this step again</h2>
  {#if why}
    <div class="why">
      <p class="t-label k">Why it stopped</p>
      <p class="cause">{why.cause}.</p>
      {#if why.fix}<p class="t-secondary m">{why.fix}</p>{/if}
      {#if why.raw}<RawDisclosure label="Show the raw error" text={why.raw} code={why.code} />{/if}
    </div>
  {/if}
  <div class="act">
    {#if moving && pending}
      <p class="state"><StatusLozenge status={lozenge} {word} /><span class="t-secondary" role="status" data-mask>{pending.progress}</span></p>
      {#if pending.state === 'queued' || pending.state === 'waiting'}
        <a class="m q" href="/research/admin/queue" data-retry="queue">See the queue</a>
      {/if}
      {#if pending.undoable}
        <Button variant="neutral" size="sm" pending={undoing} pendingLabel="Taking back..." onclick={() => onundo(pending.id)} data-retry="undo">Undo</Button>
      {/if}
    {:else}
      {#if pending}<p class="state"><StatusLozenge status={lozenge} {word} /><span class="t-secondary" data-mask>{pending.progress}</span></p>{/if}
      {#if preview?.retryable}
        <div class="go">
          <Button variant="primary" size={compact ? 'sm' : 'md'} glyph="rotate-cw" pending={asking} pendingLabel="Checking..." onclick={onretry} data-retry="ask">Try this step again</Button>
          {#if preview.hint}<p class="t-secondary m hint">{preview.hint}</p>{/if}
          {#if aiLine}<p class="t-secondary m">{aiLine}</p>{/if}
        </div>
      {:else if preview?.blocked}
        <p class="t-secondary m">{preview.blocked}</p>
      {:else if !preview}
        <Button variant="neutral" size={compact ? 'sm' : 'md'} glyph="rotate-cw" pending={asking} pendingLabel="Checking..." onclick={onretry} data-retry="ask">Try this step again</Button>
      {/if}
    {/if}
  </div>
</section>

<style>
  p { margin: 0; }
  .retry { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-3) var(--size-8); padding: var(--size-4) 0; border-top: 2px solid var(--fg); border-bottom: 1px solid var(--border-subtle); }
  @media (width >= 1024px) { .retry:not(.compact):has(.why) { grid-template-columns: minmax(0, 7fr) minmax(0, 5fr); align-items: start; } }
  .retry.compact { padding: var(--size-2) 0 0; border-bottom: 0; border-top: 1px solid var(--border-subtle); }
  .why, .act, .go { display: grid; gap: var(--size-1); min-width: 0; }
  .act { gap: var(--size-2); justify-items: start; }
  .k, .m { color: var(--fg-muted); }
  .cause { color: var(--fg-danger); font-weight: 500; overflow-wrap: anywhere; }
  .hint { max-width: var(--layout-prose); overflow-wrap: anywhere; }
  .state { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-3); }
  .state span { overflow-wrap: anywhere; min-width: 0; }
  .q { text-decoration: underline 1px; text-underline-offset: 3px; }
</style>
