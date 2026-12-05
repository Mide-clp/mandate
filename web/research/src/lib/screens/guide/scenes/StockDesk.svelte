<!--
  Scene: a stock researched, a Storybook close-up. The same four researchers sit at one long table, each with a stock's
  paper of their own: the business and its filings (a report with a factory on it), the fundamentals (a bar chart and
  a calculator), the news (a newspaper), ownership (a pie of who holds it, and a key). On the left the filings cabinet
  opens and a folder flies to the table; each researcher takes up their paper in turn. On the right stands the research
  note: a balance that tips, then settles level, the value verdict, with no buy or sell arrow anywhere.
  Drawn in a 480 x 320 space, decorative. Moving parts (data-k): st-drawer, st-folder, st-p1..st-p4 (each paper),
  st-beam (the balance), st1-head..st4-head.
  Still (reduced motion): every paper out, the balance level.
-->
<script module lang="ts">
  import { Timeline } from '../film/motion';
  const L = 9;
  const tl = new Timeline(L);
  tl.keys('st-drawer', [[0, { x: 0 }], [0.4, { x: 0 }, 'io'], [1.0, { x: 22 }], [2.2, { x: 22 }, 'io'], [2.8, { x: 0 }]]);
  tl.keys('st-folder', [[0, { x: 0, y: 0, o: 0, r: 0 }], [0.9, { x: 0, y: 0, o: 0 }, 'out'], [1.1, { o: 1 }], [1.1, { x: 0, y: 0, r: 0 }, 'out'], [1.6, { x: 60, y: -40, r: -12 }, 'in'], [2.1, { x: 118, y: -6, r: 0 }, 'back'],
    [8.3, { x: 118, y: -6, o: 1 }, 'io'], [8.7, { o: 0 }], [L, { x: 0, y: 0, o: 0 }]]);
  for (let i = 1; i <= 4; i++) {
    const t = 2.3 + (i - 1) * 0.45;
    tl.keys(`st-p${i}`, [[0, { y: 10, o: 0 }], [t, { y: 10, o: 0 }, 'back'], [t + 0.35, { y: 0, o: 1 }], [8.3, { y: 0, o: 1 }, 'io'], [8.7, { y: 10, o: 0 }]]);
    tl.keys(`st${i}-head`, [[0, { r: 0 }], [t, { r: 0 }, 'io'], [t + 0.25, { r: 7 }, 'io'], [t + 0.6, { r: 0 }]]);
  }
  tl.keys('st-beam', [[0, { r: 0 }], [4.4, { r: 0 }, 'io'], [4.9, { r: -14 }, 'io'], [5.5, { r: 10 }, 'io'], [6.0, { r: -5 }, 'io'], [6.4, { r: 2 }, 'io'], [6.7, { r: 0 }]]);
  export const MOTION = { length: L, tracks: tl.tracks(), still: 7.4 };
</script>

<script lang="ts">
  import Frame from '../kit/Frame.svelte';
  import Person from '../kit/Person.svelte';
  import { cast, type Role } from '../kit/cast';
  const team: { role: Role; x: number }[] = [{ role: 'project', x: 156 }, { role: 'market', x: 222 }, { role: 'social', x: 288 }, { role: 'wallet', x: 354 }];
</script>

<Frame view={[0, 0, 480, 320]} grain={false} name="scene-stocks">
    <path class="gnd" d="M18 160 C14 70 108 20 238 20 C366 20 462 70 462 160 C462 250 382 306 240 306 C100 306 22 250 18 160Z" />
    <!-- a framed price chart on the wall, for the market they read -->
    <rect class="sa3" x="196" y="40" width="120" height="66" rx="6" />
    <rect class="ppr" x="202" y="46" width="108" height="54" rx="3" />
    <path class="sg1" d="M208 92 l18 -12 l16 6 l20 -22 l16 8 l24 -20 V96 H208z" />
    <path class="sg3 ln" stroke-width="2.4" d="M208 92 l18 -12 l16 6 l20 -22 l16 8 l24 -20" />
    <!-- the filings cabinet and its drawer -->
    <rect class="shd" opacity="0.14" x="36" y="112" width="78" height="120" rx="5" />
    <rect class="sl2" x="30" y="106" width="78" height="128" rx="5" />
    <rect class="sl3" x="100" y="106" width="8" height="128" rx="3" />
    {#each [118, 162] as y (y)}<rect class="sl1" x="38" y={y} width="62" height="36" rx="3" /><rect class="sl3" x="60" y={y + 15} width="18" height="5" rx="2.5" />{/each}
    <g data-k="st-drawer" style="transform-box: view-box; transform-origin: 0px 0px">
      <rect class="sl3" x="36" y="204" width="66" height="8" rx="2" />
      {#each [0, 1, 2, 3] as i (i)}<rect class={i % 2 ? 'sa1' : 'pl1'} x={42 + i * 14} y={196} width="12" height="10" rx="1.4" />{/each}
      <rect class="sl1" x="38" y="206" width="62" height="24" rx="3" /><rect class="sl3" x="60" y="214" width="18" height="5" rx="2.5" />
    </g>
    <!-- the four researchers behind the table -->
    {#each team as p, i (p.role)}
      <Person k="st{i + 1}" {...cast[p.role]} x={p.x} y={300} scale={0.92} dir={i < 2 ? 1 : -1} armN={[-12, -84, -4, -70]} armF={[12, -84, 6, -70]} />
    {/each}
    <!-- the table -->
    <rect class="sa2" x="126" y="232" width="272" height="14" rx="5" />
    <rect class="sa1" x="130" y="232" width="264" height="4" rx="2" opacity="0.85" />
    <rect class="sa3" x="136" y="246" width="252" height="20" />
    <rect class="shd" opacity="0.16" x="136" y="246" width="252" height="5" />
    <path class="sa3" d="M146 266 h12 l-3 38 h-6z M366 266 h12 l-3 38 h-6z" />
    <ellipse class="shd" opacity="0.12" cx="262" cy="304" rx="136" ry="6" />
    <!-- the folder from the cabinet -->
    <g data-k="st-folder" style="transform-box: view-box; transform-origin: 70px 214px; opacity: 0">
      <path class="sa2" d="M54 220 h14 l4 -4 h22 v18 h-40z" /><rect class="sa1" x="54" y="222" width="40" height="12" rx="1.4" />
    </g>
    <!-- each researcher's paper -->
    <g data-k="st-p1" style="transform-box: view-box; transform-origin: 0px 0px; opacity: 0">
      <rect class="ppr" x="140" y="208" width="30" height="24" rx="2" /><path class="sl3" d="M146 226 v-8 l5 3 v-3 l5 3 v-3 l5 3 v5z" /><rect class="sl2" x="157" y="212" width="3" height="6" />
    </g>
    <g data-k="st-p2" style="transform-box: view-box; transform-origin: 0px 0px; opacity: 0">
      <rect class="ppr" x="204" y="208" width="26" height="24" rx="2" />
      <rect class="sg2" x="208" y="222" width="4" height="6" /><rect class="sg2" x="214" y="218" width="4" height="10" /><rect class="sg3" x="220" y="213" width="4" height="15" />
      <rect class="sl3" x="232" y="214" width="12" height="18" rx="2" /><rect class="sl1" x="234" y="216" width="8" height="4" rx="1" />
    </g>
    <g data-k="st-p3" style="transform-box: view-box; transform-origin: 0px 0px; opacity: 0">
      <rect class="ppr" x="272" y="208" width="34" height="24" rx="2" /><rect class="sl3" x="275" y="211" width="28" height="4" rx="1" /><path class="sl2 ln" stroke-width="1.4" d="M276 219 h12 M276 223 h12 M276 227 h12 M292 219 h10 M292 223 h10 M292 227 h8" />
    </g>
    <g data-k="st-p4" style="transform-box: view-box; transform-origin: 0px 0px; opacity: 0">
      <circle class="sl1" cx="344" cy="220" r="12" /><path class="pl2" d="M344 220 V208 A12 12 0 0 1 355 224z" /><path class="sa2" d="M344 220 L355 224 A12 12 0 0 1 340 231.4z" />
      <circle class="sa3 ln" cx="368" cy="224" r="4" stroke-width="2" /><path class="sa3 ln" stroke-width="2" d="M372 224 h10 M378 224 v4 M381 224 v3" />
    </g>
    <!-- the research note on its stand: a balance, no arrows -->
    <path class="sl3 ln" stroke-width="3" d="M432 300 L440 232 M466 300 L440 232" />
    <rect class="shd" opacity="0.16" x="412" y="150" width="58" height="80" rx="3" />
    <rect class="ppr" x="408" y="146" width="58" height="80" rx="3" />
    <rect class="sl1" x="408" y="146" width="58" height="12" rx="3" />
    <path class="sl2 ln" stroke-width="1.6" d="M414 214 h46 M414 220 h34" />
    <path class="sa3" d="M434 204 h12 l-2 -4 h-8z" /><rect class="sa3" x="439" y="172" width="2.4" height="28" />
    <g data-k="st-beam" style="transform-box: view-box; transform-origin: 440px 174px">
      <rect class="sa3" x="420" y="172" width="40" height="3" rx="1.5" />
      <path class="sa3 ln" stroke-width="1" d="M423 174 l-4 12 M423 174 l4 12 M457 174 l-4 12 M457 174 l4 12" />
      <path class="sa2" d="M417 186 h12 a6 4 0 0 1 -12 0z" /><path class="sa2" d="M451 186 h12 a6 4 0 0 1 -12 0z" />
    </g>
</Frame>
