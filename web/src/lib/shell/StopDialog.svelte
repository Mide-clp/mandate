<!-- Stop everything: two steps, no motion. The safe choice is first and focused. -->
<script lang="ts">
  import type { TeamState } from '$lib/state/team.svelte';
  import Dialog from '$lib/ui/Dialog.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import { ApiError } from '$lib/api';
  let { team, onclose }: { team: TeamState; onclose: () => void } = $props();
  let busy = $state(false);
  let err = $state('');
  async function stop() {
    busy = true;
    try {
      await team.setStopped(true);
      onclose();
    } catch (e) {
      err = e instanceof ApiError ? e.sentence : 'It did not stop. Try again.';
      busy = false;
    }
  }
</script>

<Dialog kicker="Stop everything" title="Stop the agent for {team.name}?" {onclose}>
  <p class="say">Checks, closer looks, looking into problems and proposing fixes all stop now. Work under way is cut off. Fixes already proposed stay in Squads, where signers can still approve or reject them.</p>
  <p class="muted">Any member can resume. Everyone on the team gets a message naming who stopped it.</p>
  {#if err}<p role="alert" style="color:var(--stamp)">{err}</p>{/if}
  {#snippet actions()}
    <button class="btn alt" onclick={onclose}>Keep it running</button>
    <button class="btn danger" disabled={busy} onclick={stop}><Icon name="stop" />Stop everything</button>
  {/snippet}
</Dialog>
