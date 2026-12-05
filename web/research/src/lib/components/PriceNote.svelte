<!--
  PriceNote: why a price is missing or out of date, in plain words, so a card never shows a blank or a spinner for it.
  With no price: "Price unavailable: <why>." With an old stored price: "Price from <time> is out of date: <why>." The
  reason comes from the core (prices.QuoteWhy and the scheduler's last pass) and is printed as given. Text only, so it
  can sit inside a card's button; the time carries data-mask (it changes with the clock).
  Props: why (the reason; nothing renders without one), price (null when there is none), asOf (the stored mark's time).
  Hooks: [data-component="PriceNote"], [data-price-why].
-->
<script lang="ts">
  let { why, price = null, asOf = null }: { why: string | null | undefined; price?: number | null; asOf?: string | null } = $props();

  const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  const when = $derived.by(() => {
    if (!asOf) return '';
    const d = new Date(asOf);
    if (Number.isNaN(d.getTime())) return '';
    const hm = `${String(d.getUTCHours()).padStart(2, '0')}:${String(d.getUTCMinutes()).padStart(2, '0')} UTC`;
    return `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}, ${hm}`;
  });
  const reason = $derived((why ?? '').trim().replace(/\.$/, ''));
</script>

{#if reason}
  <span class="note" data-component="PriceNote" data-price-why={price === null ? 'missing' : 'stale'}>
    {#if price === null}<span class="lead">Price unavailable:</span> {reason}.
    {:else if when}<span class="lead">Price from <span data-mask>{when}</span> is out of date:</span> {reason}.
    {:else}<span class="lead">Price is out of date:</span> {reason}.{/if}
  </span>
{/if}

<style>
  .note { display: block; min-width: 0; color: var(--fg-muted); overflow-wrap: anywhere; text-wrap: pretty; }
  .lead { color: var(--fg); font-weight: 500; }
</style>
