<!-- A stand-in for a screen body that a later build fills in. The verdict above it is live; this says so plainly. -->
<script lang="ts">
  let { what }: { what: string } = $props();
</script>

<section class="sheet building" aria-label="Coming next">
  <div class="pad">
    <p class="lab">Coming next</p>
    <p class="say">{what}</p>
    <p class="faint small">The line above is read from this team's data now.</p>
  </div>
</section>
<div class="under"><span></span><span class="foot">Times are UTC</span></div>

<style>
  .building .pad { display: grid; gap: 6px; padding: 20px 24px; }
  .small { font-size: 13px; }
</style>
