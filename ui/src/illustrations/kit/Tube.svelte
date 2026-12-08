<!--
  Tube: the pneumatic tube that carries the finished case from the rating stand to your desk.
  It is drawn over the coin, so the case shows through its glass.
  It has a pale translucent body, a dark lower edge, a warm highlight along the top, and metal bands at intervals.
  Props: path (world points, from world.ts).
-->
<script lang="ts">
  import { P, type Pt } from './iso';
  import type { W3 } from './world';
  let { path }: { path: W3[] } = $props();
  const s = $derived(path.map((p) => P(...p)));
  const d = $derived(s.map(([x, y], i) => `${i ? 'L' : 'M'}${x.toFixed(1)} ${y.toFixed(1)}`).join(' '));
  const bands = $derived.by(() => {
    const out: { p: Pt; a: number }[] = [];
    for (let i = 0; i < s.length - 1; i++) {
      const [a, b] = [s[i], s[i + 1]], len = Math.hypot(b[0] - a[0], b[1] - a[1]), ang = (Math.atan2(b[1] - a[1], b[0] - a[0]) * 180) / Math.PI;
      for (let u = 18; u < len - 8; u += 46) out.push({ p: [a[0] + ((b[0] - a[0]) * u) / len, a[1] + ((b[1] - a[1]) * u) / len], a: ang });
    }
    return out;
  });
</script>

<g data-tube>
  <path class="sl3 ln" stroke-width="22" stroke-opacity="0.35" {d} />
  <path class="sl1 ln" stroke-width="18" stroke-opacity="0.42" {d} />
  <path class="lit ln" stroke-width="2.4" opacity="0.85" d={d} transform="translate(-2 -6)" />
  {#each bands as b, i (i)}
    <rect class="sl2" x="-3" y="-12" width="6" height="24" rx="2" transform="translate({b.p[0].toFixed(1)} {b.p[1].toFixed(1)}) rotate({b.a.toFixed(1)})" />
  {/each}
</g>
