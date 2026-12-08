<!-- When a daily limit resets, in the visitor's own time: "01:00". Hover shows UTC.
     at: the reset time from the core (resets_at). Without it, the next 00:00 UTC. -->
<script lang="ts">
  let { at = null }: { at?: string | null } = $props();
  const when = $derived.by(() => {
    if (at && !Number.isNaN(Date.parse(at))) return new Date(at);
    const d = new Date();
    return new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate() + 1));
  });
  const local = $derived(when.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }));
  const utc = $derived(`${String(when.getUTCHours()).padStart(2, '0')}:${String(when.getUTCMinutes()).padStart(2, '0')} UTC`);
</script>

<time datetime={when.toISOString()} title={utc}>{local}</time>
