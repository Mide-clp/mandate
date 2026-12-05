<!--
  Scene: a restart, a Storybook close-up in the research room. The project researcher works at the laptop; the steps
  board on the wall shows the session: three steps ticked, the fourth half done. The power switch flips and the room
  goes dark: a restart. A plum bookmark clips onto the fourth step as the lights go, so it keeps its place. The lights
  come back, the researcher picks up again, the fourth bar carries on from where it stopped (not from the start), ticks,
  and the fifth begins. The coins already spent stay in their dish the whole time.
  Drawn in a 480 x 320 space, decorative. Moving parts (data-k): rs-dim, rs-sw, rs-mark, rs-bar4, rs-tick4, rs-bar5,
  rs-zz, rsp-head.
  Still (reduced motion): after the restart, the bookmark on step four, its bar carrying on.
-->
<script module lang="ts">
  import { Timeline } from '../film/motion';
  const L = 9;
  const tl = new Timeline(L);
  tl.keys('rs-bar4', [[0, { sx: 0.2 }], [0.3, { sx: 0.2 }, 'io'], [1.6, { sx: 0.55 }, 'lin'], [4.2, { sx: 0.55 }, 'io'], [5.6, { sx: 1 }], [8.4, { sx: 1 }, 'io'], [8.9, { sx: 0.2 }]]);
  tl.keys('rs-sw', [[0, { r: 0 }], [1.7, { r: 0 }, 'back'], [1.9, { r: 30 }], [3.3, { r: 30 }, 'back'], [3.5, { r: 0 }]]);
  tl.keys('rs-dim', [[0, { o: 0 }], [1.85, { o: 0 }, 'out'], [2.1, { o: 0.55 }], [3.4, { o: 0.55 }, 'io'], [3.8, { o: 0 }]]);
  tl.keys('rs-mark', [[0, { y: -26, o: 0 }], [1.7, { y: -26, o: 0 }, 'back'], [2.0, { y: 0, o: 1 }], [8.4, { y: 0, o: 1 }, 'io'], [8.8, { y: -26, o: 0 }]]);
  tl.keys('rs-zz', [[0, { o: 0, y: 4 }], [2.2, { o: 0, y: 4 }, 'out'], [2.6, { o: 1, y: 0 }], [3.3, { o: 1, y: -4 }, 'io'], [3.6, { o: 0, y: -6 }]]);
  tl.keys('rs-tick4', [[0, { s: 0, o: 0 }], [5.6, { s: 0, o: 0 }, 'back'], [5.9, { s: 1, o: 1 }], [8.4, { s: 1, o: 1 }, 'io'], [8.8, { s: 0, o: 0 }]]);
  tl.keys('rs-bar5', [[0, { sx: 0 }], [6.0, { sx: 0 }, 'io'], [8.2, { sx: 0.4 }, 'lin'], [8.4, { sx: 0.4 }, 'io'], [8.8, { sx: 0 }]]);
  tl.keys('rsp-head', [[0, { r: 0 }], [1.9, { r: 0 }, 'io'], [2.3, { r: 8 }, 'io'], [3.5, { r: 8 }, 'io'], [3.9, { r: 0 }]]);
  export const MOTION = { length: L, tracks: tl.tracks(), still: 4.8 };
</script>

<script lang="ts">
  import Frame from '../kit/Frame.svelte';
  import Person from '../kit/Person.svelte';
  import Coin from '../kit/Coin.svelte';
  import { cast } from '../kit/cast';
  const rows = [0, 1, 2, 3, 4];
</script>

<Frame view={[0, 0, 480, 320]} grain={false} name="scene-restart">
  {#snippet children(uid)}
    <defs>
      <linearGradient id="{uid}-screen" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="sl1" /><stop offset="1" class="lit" /></linearGradient>
    </defs>
    <path class="gnd" d="M20 160 C16 70 110 20 240 20 C368 20 462 70 462 160 C462 250 382 306 240 306 C100 306 24 250 20 160Z" />
    <!-- the steps board -->
    <rect class="shd" opacity="0.14" x="66" y="42" width="200" height="150" rx="8" />
    <rect class="sa3" x="60" y="36" width="200" height="150" rx="8" />
    <rect class="ppr" x="68" y="44" width="184" height="134" rx="5" />
    {#each rows as r (r)}
      {@const y = 60 + r * 24}
      <circle class={r < 3 ? 'sg2' : 'sl1'} cx="84" cy={y} r="7" />
      {#if r < 3}<path class="ppr ln" stroke-width="2" d="M80.6 {y} l2.4 2.4 l4.2 -4.6" />{/if}
      {#if r === 3}
        <g data-k="rs-tick4" style="transform-box: fill-box; transform-origin: center" opacity="0"><circle class="sg2" cx="84" cy={y} r="7" /><path class="ppr ln" stroke-width="2" d="M80.6 {y} l2.4 2.4 l4.2 -4.6" /></g>
      {/if}
      <rect class="sl1" x="98" y={y - 4} width="132" height="8" rx="4" />
      {#if r < 3}<rect class="sg1" x="98" y={y - 4} width="132" height="8" rx="4" />{/if}
      {#if r === 3}<rect data-k="rs-bar4" class="sa2" x="98" y={y - 4} width="132" height="8" rx="4" style="transform-box: fill-box; transform-origin: left center; scale: 0.55 1" />{/if}
      {#if r === 4}<rect data-k="rs-bar5" class="sa2" x="98" y={y - 4} width="132" height="8" rx="4" style="transform-box: fill-box; transform-origin: left center; scale: 0 1" />{/if}
    {/each}
    <!-- the bookmark that keeps step four's place -->
    <g data-k="rs-mark" style="transform-box: view-box; transform-origin: 0px 0px">
      <path class="pl2" d="M236 112 h14 v26 l-7 -6 l-7 6z" />
      <path class="pl3" d="M236 112 h14 v4 h-14z" />
    </g>
    <!-- the power switch -->
    <rect class="ppr" x="298" y="64" width="34" height="50" rx="5" />
    <rect class="sl1" x="304" y="70" width="22" height="38" rx="3" />
    <g data-k="rs-sw" style="transform-box: view-box; transform-origin: 315px 89px">
      <rect class="sl3" x="311" y="74" width="8" height="18" rx="3" />
      <rect class="lit" x="312.4" y="75.4" width="3" height="8" rx="1.4" opacity="0.6" />
    </g>
    <!-- the plant and the clock on the wall -->
    <circle class="sa3" cx="410" cy="70" r="20" /><circle class="ppr" cx="410" cy="70" r="16.4" />
    <path class="ink ln" stroke-width="2.2" d="M410 70 V58 M410 70 l7 4" />
    <!-- the researcher at the laptop -->
    <rect class="pl3" x="300" y="150" width="70" height="96" rx="16" />
    <Person k="rsp" {...cast.project} mood="focus" x={336} y={360} scale={1.25} dir={-1} armN={[16, -96, 34, -102]} armF={[22, -98, 40, -104]} />
    <g data-k="rs-zz" opacity="0" style="transform-box: view-box; transform-origin: 0px 0px">
      <path class="sl3 ln" stroke-width="2.4" d="M360 150 h10 l-10 10 h10 M376 136 h7 l-7 7 h7" />
    </g>
    <!-- the desk, the laptop and the dish of coins already spent -->
    <rect class="sa2" x="150" y="236" width="300" height="16" rx="5" />
    <rect class="sa1" x="154" y="236" width="292" height="4" rx="2" opacity="0.85" />
    <rect class="sa3" x="160" y="252" width="280" height="20" />
    <rect class="sa3" opacity="0.92" x="176" y="272" width="248" height="22" />
    <rect class="shd" opacity="0.16" x="160" y="252" width="280" height="5" />
    <path class="sa3" d="M170 272 h12 l-3 34 h-6z M418 272 h12 l-3 34 h-6z" />
    <ellipse class="shd" opacity="0.12" cx="300" cy="306" rx="150" ry="6" />
    <path class="sl3" d="M226 236 l10 -46 h70 l-6 46z" />
    <path d="M232 230 l9 -36 h58 l-5 36z" fill="url(#{uid}-screen)" />
    <path class="sl2 ln" stroke-width="2" d="M246 206 h30 M244 216 h22" />
    <rect class="sl2" x="216" y="234" width="96" height="5" rx="2.5" />
    <ellipse class="sl2" cx="190" cy="236" rx="24" ry="6" />
    <ellipse class="sl1" cx="190" cy="234" rx="20" ry="4.6" />
    {#each [[182, 230], [196, 229], [189, 224]] as [x, y] (x * 1000 + y)}<g transform="translate({x} {y})"><Coin r={6} view="lie" /></g>{/each}
    <!-- the room in the dark: one wash over everything, lights out -->
    <rect data-k="rs-dim" class="ink" x="0" y="0" width="480" height="320" opacity="0" />
  {/snippet}
</Frame>
