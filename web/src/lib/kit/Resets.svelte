<!-- When a daily limit starts again, in the visitor's own time, with UTC on hover: "01:00 (in about 11 hours)".
     at: the reset as sent (resets_at), else the next 00:00 UTC. -->
<script lang="ts">
  let { at = null }: { at?: string | null } = $props();
  const when = $derived.by(() => {
    if (at && !Number.isNaN(Date.parse(at))) return new Date(at);
    const d = new Date();
    return new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate() + 1));
  });
  const local = $derived(when.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }));
  const utc = $derived(`${String(when.getUTCHours()).padStart(2, '0')}:${String(when.getUTCMinutes()).padStart(2, '0')} UTC`);
  const inAbout = $derived.by(() => {
    const m = Math.max(1, Math.round((when.getTime() - Date.now()) / 60000));
    if (m < 60) return `in about ${m} ${m === 1 ? 'minute' : 'minutes'}`;
    const h = Math.round(m / 60);
    return `in about ${h} ${h === 1 ? 'hour' : 'hours'}`;
  });
</script>

<time datetime={when.toISOString()} title={utc}>{local}</time> ({inAbout})
