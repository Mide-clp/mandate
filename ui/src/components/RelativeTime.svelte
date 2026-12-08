<!--
  RelativeTime: relative for the last 24 hours ("9 s ago", "3 min ago", "1 h 04 min ago").
  After 24 hours, it is absolute ("9 Oct 14:02 UTC").
  A plain tooltip on hover and focus shows the exact instant with its UTC offset.
  Each tick changes the text with no fade. It has data-mask, because its text changes with the clock.
  Props: at (ISO 8601), prefix (text before the value, for example "checked"), compact (times older than 24 hours
  print the day only, "Thu 8 Oct", for narrow row columns; the tooltip keeps the exact instant).
-->
<script lang="ts">
  import Tip from './tips/Tip.svelte';
  import { clock, ageText, hhmm } from '../context/clock.svelte';
  let { at, prefix, compact = false }: { at: string; prefix?: string; compact?: boolean } = $props();
  const t = $derived(Date.parse(at));
  const valid = $derived(!Number.isNaN(t));
  const age = $derived(valid ? clock.now - t : 0);
  const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  const days = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
  const monthsLong = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
  const text = $derived.by(() => {
    if (!valid) return 'n/a';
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
    <!-- The exact time is in the tooltip. Thus the figure takes focus, so the keyboard can open it (WCAG 1.4.13, 2.1.1).
         It reads as text, not as a control. Thus it stays a time element, not a button. -->
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <time {...props} datetime={valid ? new Date(t).toISOString() : undefined} class="t-data rel" data-component="RelativeTime" data-mask tabindex="0">{#if prefix}<span class="prefix">{prefix} </span>{/if}{text}</time>
  {/snippet}
</Tip>

<style>
  .rel { display: inline; white-space: nowrap; text-decoration: none; }
  .prefix { font-family: var(--font-sans); }
</style>
