<script lang="ts">
  /*
    Portfolio jobs (stage pages, 12 Oct 2026; wireframe docs/design/wireframes/stages.md). Beside the flow: fact packs,
    thesis checks, thesis building and book reviews for what you hold and watch. The rail, the lede, the switch and its
    counts; then what runs, what is queued, what failed and what finished this week. GET /api/stages/portfolio.
    Above the groups, the daily portfolio review's switch and what a day of it costs (ReviewSettingsCard, 14 Oct 2026):
    its notes and idea lines are this stage's jobs (position_note, idea_lines), paid from this stage's budget.
  */
  import StagePage from '#lib/screens/stages/StagePage.svelte';
  import ReviewSettingsCard from '#lib/screens/portfolio/ReviewSettingsCard.svelte';
  import { useReviewSettings } from '#lib/screens/portfolio/query';

  const review = useReviewSettings();
</script>

<StagePage stage="portfolio" title="Portfolio jobs">
  {#snippet top()}<ReviewSettingsCard settings={review.data} compact />{/snippet}
</StagePage>
