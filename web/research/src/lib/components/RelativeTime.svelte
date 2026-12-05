<!--
  RelativeTime: relative for the last 24 hours ("9 s ago", "3 min ago", "1 h 04 min ago"), absolute after
  ("9 Oct 14:02 UTC"); the exact instant with its UTC offset in a plain tooltip on hover and focus.
  Ticks by text swap with no fade. Carries data-mask because its text changes with the clock.
  Props: at (ISO 8601), prefix (text before the value, e.g. "checked"), compact (past 24 hours print the day only,
  "Thu 8 Oct", for tight row columns; the tooltip keeps the exact instant).
-->
<script lang="ts">
  import Tip from './tips/Tip.svelte';
  import { freshness, ageText, hhmm } from '#lib/shell/freshness.svelte';
  let { at, prefix, compact = false }: { at: string; prefix?: string; compact?: boolean } = $props();
  const t = $derived(Date.parse(at));
  const valid = $derived(!Number.isNaN(t));
  const age = $derived(valid ? freshness.now - t : 0);
  const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  const days = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
  const monthsLong = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
  const text = $derived.by(() => {
    if (!valid) return 'not known';
    if (age < 0) return `in ${ageText(-age).replace(' ago', '')}`;
    if (age < 86_400_000) return ageText(age);
    const d = new Date(t);
    if (compact) return `${days[d.getUTCDay()].slice(0, 3)} ${d.getUTCDate()} ${months[d.getUTCMonth()]}`;
    return `${d.getUTCDate()} ${months[d.getUTCMonth()]} ${hhmm(d)} UTC`;
  });
  const full = $derived.by(() => {
    if (!valid) return 'No timestamp';
    const d = new Date(t); const pad = (n: number) => String(n).padStart(2, '0');
    return `${days[d.getUTCDay()]} ${d.getUTCDate()} ${monthsLong[d.getUTCMonth()]} ${d.getUTCFullYear()}, ${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}:${pad(d.getUTCSeconds())} (UTC+0)`;
  });
</script>

<Tip text={full}>
  {#snippet trigger(props)}
    <!-- The exact time lives in the tooltip, so the figure takes focus to open it from the keyboard (WCAG 1.4.13, 2.1.1);
         it reads as text, not as a control, so it stays a time element rather than a button. -->
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <time {...props} datetime={valid ? new Date(t).toISOString() : undefined} class="t-data rel" data-component="RelativeTime" data-mask tabindex="0">{#if prefix}<span class="prefix">{prefix} </span>{/if}{text}</time>
  {/snippet}
</Tip>

<style>
  .rel { display: inline; white-space: nowrap; text-decoration: none; }
  .prefix { font-family: var(--font-sans); }
</style>
