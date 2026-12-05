<!--
  ChatsRetentionNote: the line beside "Message text kept" (meme.chat_retention_days) that says what 0 means. At 0 the
  desk keeps no message text and sends none to a model: it stores times, mints and readings only. Shown while the saved
  value is 0, and while a typed draft of 0 waits to be saved. Props: saved (the stored value), draft (the field's text
  while it is being edited, if any).
-->
<script lang="ts">
  let { saved, draft }: { saved: unknown; draft?: string } = $props();
  const typed = $derived(draft !== undefined && draft.trim() !== '' ? Number(draft.trim()) : undefined);
  const zero = $derived(typed !== undefined ? typed === 0 : saved === 0);
  const pending = $derived(typed !== undefined && typed === 0 && saved !== 0);
</script>

{#if zero}
  <p class="t-secondary note" data-retention-zero role="note">
    {pending ? 'Once saved: no' : 'No'} message text is kept or sent to a model. The desk stores times, mints and readings only, so the AI may read text switches have no effect.
  </p>
{/if}

<style>
  .note { margin: 0; width: 100%; padding: var(--size-2) var(--size-3); border-left: 2px solid var(--fg); background: var(--bg-subtle); color: var(--fg); text-wrap: pretty; }
</style>
