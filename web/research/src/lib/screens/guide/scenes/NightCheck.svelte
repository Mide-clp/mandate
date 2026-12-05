<!--
  Scene: a thesis checked every night, a Storybook close-up. Through the window the day goes to night and the moon
  crosses; on the board, the thesis's conditions are checked against fresh facts, one night per column. Two hold
  every night (ticks); the third fails, night after night, and only after its third separate failure does it get the
  red Broken ribbon. One failure alone breaks nothing.
  Drawn in a 480 x 320 space, decorative. Moving parts (data-k): nc-night, nc-moon, nc-stars, nc-lamp, nc-m{row}{night}
  (each mark), nc-broken.
  Still (reduced motion): night, all three nights marked, the third condition broken.
-->
<script module lang="ts">
  import { Timeline } from '../film/motion';
  const L = 10;
  const tl = new Timeline(L);
  tl.keys('nc-night', [[0, { o: 0 }], [0.3, { o: 0 }, 'io'], [1.4, { o: 1 }], [8.6, { o: 1 }, 'io'], [9.6, { o: 0 }]]);
  tl.keys('nc-stars', [[0, { o: 0 }], [1.0, { o: 0 }, 'io'], [1.8, { o: 1 }], [8.6, { o: 1 }, 'io'], [9.2, { o: 0 }]]);
  tl.keys('nc-lamp', [[0, { o: 0 }], [1.2, { o: 0 }, 'out'], [1.5, { o: 1 }], [8.6, { o: 1 }, 'io'], [9.0, { o: 0 }]]);
  tl.keys('nc-moon', [[0, { x: -40, y: 60 }], [1.0, { x: -40, y: 60 }, 'out'], [3.0, { x: 0, y: 0 }, 'lin'], [5.0, { x: 40, y: -6 }, 'lin'], [7.0, { x: 80, y: 6 }, 'in'], [8.6, { x: 110, y: 50 }], [L, { x: -40, y: 60 }]]);
  for (let n = 1; n <= 3; n++) {
    const t = 1.6 + (n - 1) * 1.7;
    for (let r = 1; r <= 3; r++) {
      const tr = t + (r - 1) * 0.2;
      tl.keys(`nc-m${r}${n}`, [[0, { s: 0 }], [tr, { s: 0 }, 'back'], [tr + 0.3, { s: 1 }], [8.8, { s: 1 }, 'io'], [9.2, { s: 0 }]]);
    }
  }
  tl.keys('nc-broken', [[0, { sx: 0, o: 0 }], [6.0, { sx: 0, o: 0 }, 'out'], [6.1, { o: 1 }], [6.0, { sx: 0 }, 'back'], [6.6, { sx: 1 }], [8.8, { sx: 1, o: 1 }, 'io'], [9.2, { o: 0 }]]);
  export const MOTION = { length: L, tracks: tl.tracks(), still: 7.6 };
</script>

<script lang="ts">
  import Frame from '../kit/Frame.svelte';
  import { sparkle } from '../kit/shapes';
  const cols = [0, 1, 2];
  const rows = [0, 1, 2];
</script>

<Frame view={[0, 0, 480, 320]} grain={false} name="scene-nightly">
  {#snippet children(uid)}
    <defs>
      <linearGradient id="{uid}-day" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="sl1" /><stop offset="1" class="sa1" /></linearGradient>
      <linearGradient id="{uid}-night" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="ink" /><stop offset="1" class="sl3" /></linearGradient>
      <radialGradient id="{uid}-lamp"><stop offset="0" class="sa1" stop-opacity="0.95" /><stop offset="1" class="sa1" stop-opacity="0" /></radialGradient>
      <clipPath id="{uid}-win"><rect x="44" y="44" width="148" height="128" rx="4" /></clipPath>
    </defs>
    <path class="gnd" d="M18 160 C14 70 108 20 238 20 C366 20 462 70 462 160 C462 250 382 306 240 306 C100 306 22 250 18 160Z" />
    <!-- the window: day, then night, the moon across it -->
    <rect class="ppr" x="36" y="36" width="164" height="144" rx="8" />
    <g clip-path="url(#{uid}-win)">
      <rect x="44" y="44" width="148" height="128" fill="url(#{uid}-day)" />
      <rect data-k="nc-night" x="44" y="44" width="148" height="128" fill="url(#{uid}-night)" opacity="0" />
      <g data-k="nc-stars" opacity="0">
        {#each [[64, 64, 4], [150, 58, 3], [176, 92, 3.6], [90, 104, 2.6], [124, 80, 2.4]] as [x, y, r] (x)}<path class="lit" transform="translate({x} {y})" d={sparkle(r)} />{/each}
      </g>
      <g data-k="nc-moon" style="transform-box: view-box; transform-origin: 0px 0px">
        <circle class="sa1" cx="96" cy="96" r="14" /><circle class="sa2" cx="100" cy="92" r="3" opacity="0.6" /><circle class="sa2" cx="91" cy="101" r="2" opacity="0.6" />
      </g>
      <path class="sl3" opacity="0.5" d="M44 172 V150 l18 -8 l14 6 l20 -12 l18 10 l22 -14 l20 12 l18 -6 l18 8 V172z" />
    </g>
    <rect class="ppr" x="114" y="44" width="4" height="128" />
    <rect class="sa2" x="30" y="176" width="176" height="9" rx="4" />
    <!-- the thesis board: three conditions, three nights -->
    <rect class="shd" opacity="0.14" x="242" y="48" width="200" height="176" rx="8" />
    <rect class="sa3" x="236" y="42" width="200" height="176" rx="8" />
    <rect class="ppr" x="244" y="50" width="184" height="160" rx="5" />
    <rect class="sl1" x="244" y="50" width="184" height="22" rx="5" />
    <path class="sl3 ln" stroke-width="2.4" d="M256 61 h70" />
    {#each cols as c (c)}<path class="sl2" transform="translate({344 + c * 28} 61)" d="M-5 0 a5 5 0 1 0 5 -5 a3.6 3.6 0 1 1 -5 5z" />{/each}
    {#each rows as r (r)}
      {@const y = 100 + r * 40}
      <path class="sl2 ln" stroke-width="2" d="M256 {y - 4} h64 M256 {y + 4} h44" />
      {#each cols as c (c)}
        {@const x = 344 + c * 28}
        <circle class="sl1" cx={x} cy={y} r="9" />
        <g data-k="nc-m{r + 1}{c + 1}" style="transform-box: fill-box; transform-origin: center; scale: 0">
          {#if r < 2}<circle class="sg2" cx={x} cy={y} r="9" /><path class="ppr ln" stroke-width="2.2" d="M{x - 4} {y} l3 3 l5 -6" />
          {:else}<circle class="rd2" cx={x} cy={y} r="9" /><path class="ppr ln" stroke-width="2.2" d="M{x - 3.6} {y - 3.6} l7.2 7.2 M{x + 3.6} {y - 3.6} l-7.2 7.2" />{/if}
        </g>
      {/each}
    {/each}
    <!-- broken: only after the third failure -->
    <g data-k="nc-broken" style="transform-box: fill-box; transform-origin: left center; opacity: 0">
      <path class="rd2" d="M248 172 h176 l-6 8 l6 8 h-176z" opacity="0.22" />
      <path class="rd2" d="M424 166 h14 v28 l-7 -6 l-7 6z" />
    </g>
    <!-- the desk and the lamp that comes on at night -->
    <rect class="sa2" x="20" y="238" width="440" height="14" rx="5" />
    <rect class="sa1" x="24" y="238" width="432" height="4" rx="2" opacity="0.85" />
    <rect class="sa3" x="30" y="252" width="420" height="20" />
    <rect class="shd" opacity="0.16" x="30" y="252" width="420" height="5" />
    <path class="sa3" d="M40 272 h12 l-3 34 h-6z M428 272 h12 l-3 34 h-6z" />
    <ellipse class="shd" opacity="0.12" cx="240" cy="306" rx="220" ry="6" />
    <circle data-k="nc-lamp" cx="96" cy="234" r="60" fill="url(#{uid}-lamp)" opacity="0" />
    <path class="ink ln" stroke-width="4.4" d="M70 238 L76 200 L102 180" />
    <g transform="translate(108 186) rotate(30)">
      <path class="pl2" d="M-17 6 A17 16 0 0 1 17 6 Z" /><path class="pl1" opacity="0.6" d="M-11 -2 A12 10 0 0 1 2 -9" />
      <ellipse class="sa1" cx="0" cy="6" rx="16" ry="4" />
    </g>
    <ellipse class="sa3" cx="70" cy="238" rx="16" ry="4" />
    <!-- a mug -->
    <path class="ppr" d="M180 238 v-20 h18 v20 a3 3 0 0 1 -3 3 h-12 a3 3 0 0 1 -3 -3z" /><path class="ppr ln" stroke-width="3" d="M198 222 c7 0 7 9 0 9" />
  {/snippet}
</Frame>
