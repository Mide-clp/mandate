<!--
  Belt: a conveyor in the isometric kit. It is an axis-aligned run between two world points, and it can climb.
  It has a slate frame with rollers on its visible side, a dark rubber top with slats, and a light rail on each edge.
  The slats are in a group (data-k = `${id}-run`), clipped to the top, with extra slats upstream.
  Thus the film can slide them along the belt while it carries an item. At rest, the belt does not move.
  Props: belt (from world.ts).
-->
<script lang="ts">
  import { P, pts } from './iso';
  import { beltDir, SLAT, type Belt } from './world';
  let { belt, walk = false }: { belt: Belt; walk?: boolean } = $props();
  const uid = $props.id();
  const T = 8;
  const g = $derived.by(() => {
    const { a, b, w } = belt, h = w / 2, d = beltDir(belt);
    const alongX = Math.abs(d.ux) > 0.5;
    // Perpendicular offset in the world: +y for a belt along x, +x for a belt along y.
    const o = (p: number[], s: number, z = 0) => (alongX ? P(p[0], p[1] + s, p[2] + z) : P(p[0] + s, p[1], p[2] + z));
    const top = pts(o(a, -h), o(b, -h), o(b, h), o(a, h));
    const side = pts(o(a, h), o(b, h), o(b, h, -T), o(a, h, -T));
    // The visible end: the far end of a belt that runs down-right (+x), the near end of a belt that runs up-right (-y).
    const endP = alongX ? (d.ux > 0 ? b : a) : (d.uy < 0 ? a : b);
    const end = pts(o(endP, -h), o(endP, h), o(endP, h, -T), o(endP, -h, -T));
    const slats: string[] = [];
    for (let u = -2 * d.len - 40; u <= d.len; u += SLAT) {
      const p = [a[0] + d.ux * u, a[1] + d.uy * u, a[2] + d.uz * u];
      const q = (s: number) => o(p, s, 0.2);
      slats.push(pts(q(-h + 3), q(h - 3)));
    }
    const rollers: [number, number][] = [];
    for (let u = 6; u < d.len - 4; u += 16) rollers.push(o([a[0] + d.ux * u, a[1] + d.uy * u, a[2] + d.uz * u], h, -T / 2));
    return { top, side, end, slats, rollers, railN: pts(o(a, h - 1.5, 1.5), o(b, h - 1.5, 1.5)), railF: pts(o(a, -h + 1.5, 1.5), o(b, -h + 1.5, 1.5)), alongX };
  });
</script>

<g data-belt={belt.id}>
  <clipPath id="{uid}-top"><polygon points={g.top} /></clipPath>
  {#if walk}
    <polygon class={g.alongX ? 'sa2' : 'sa3'} points={g.side} />
    <polygon class="sa3" points={g.end} />
    <polygon class="sa1" points={g.top} />
    <g clip-path="url(#{uid}-top)">{#each g.slats as s, i (i)}<polyline class="sa2 ln" stroke-width="1.4" points={s} />{/each}</g>
    <polyline class="sl2 ln" stroke-width="2" points={g.railF} transform="translate(0 -14)" />
    <polyline class="sl1 ln" stroke-width="2" points={g.railN} transform="translate(0 -14)" />
  {:else}
    <polygon class={g.alongX ? 'sl2' : 'sl3'} points={g.side} />
    <polygon class="sl3" points={g.end} />
    {#each g.rollers as [rx, ry], i (i)}<circle class="sl3" cx={rx} cy={ry} r="2.6" /><circle class="sl1" cx={rx} cy={ry} r="1" />{/each}
    <polygon class="ink" points={g.top} />
    <g clip-path="url(#{uid}-top)">
      <g data-k="{belt.id}-run">
        {#each g.slats as s, i (i)}<polyline class="sl3 ln" stroke-width="1.6" points={s} />{/each}
      </g>
    </g>
    <polyline class="sl2 ln" stroke-width="2.4" points={g.railF} />
    <polyline class="sl1 ln" stroke-width="2.4" points={g.railN} />
  {/if}
</g>
