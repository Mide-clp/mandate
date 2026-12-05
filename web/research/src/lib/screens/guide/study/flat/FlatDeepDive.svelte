<!--
  Flat editorial, scene b: the deep dive. Round a long table under the evidence board, the coin glowing on its stand
  in the middle: the market reader (glasses) checks a chart through a magnifier, the social listener scans the
  chatter overhead with binoculars, the project reader types at a laptop, the on-chain tracer stacks linked blocks,
  and at the end of the table the devil's advocate, horns and all, raises a finger to object.
  live: the motion sample. Character motion with follow-through: blinks, a nod, the lens sweeps and settles past
  its mark, chatter springs up in turn, the devil wags his finger; reduced motion keeps every pose still.
-->
<script lang="ts">
  import Illo from '../Illo.svelte';
  import FlatPerson from './FlatPerson.svelte';
  import FlatCoin from './FlatCoin.svelte';
  let { live = false }: { live?: boolean } = $props();
  const cube = (x: number, y: number, s: number, t: string) => ({ x, y, s, t });
  const blocks = [cube(352, 196, 18, 'sg'), cube(372, 196, 18, 'sg'), cube(362, 176, 18, 'sa')];
</script>

<Illo kind="flat" {live}>
  {#snippet children(uid)}
    <defs>
      <radialGradient id="{uid}-glow"><stop offset="0" class="sa1" stop-opacity="1" /><stop offset="1" class="sa1" stop-opacity="0" /></radialGradient>
    </defs>
    <g filter="url(#{uid}-grain)">
      <path class="gnd" d="M40 150 C34 70 120 22 238 24 C352 26 446 66 446 150 C446 236 372 292 240 292 C112 292 46 232 40 150Z" />
      <!-- the evidence board -->
      <rect class="pl1" x="168" y="36" width="146" height="104" rx="10" />
      <rect class="pl2" x="168" y="128" width="146" height="12" rx="6" opacity="0.5" />
      <rect class="ppr" x="180" y="48" width="34" height="28" rx="3" transform="rotate(-4 197 62)" />
      <rect class="sa1" x="232" y="46" width="30" height="30" rx="3" transform="rotate(3 247 61)" />
      <rect class="sg1" x="272" y="52" width="30" height="26" rx="3" transform="rotate(-2 287 65)" />
      <rect class="ppr" x="188" y="90" width="36" height="28" rx="3" transform="rotate(2 206 104)" />
      <rect class="sl1" x="262" y="92" width="38" height="26" rx="3" transform="rotate(-3 281 105)" />
      <path class="rd2 ln" stroke-width="1.4" d="M197 52 L247 50 L287 56 M206 94 L247 50 M281 96 L287 56" />
      {#each [[197, 52], [247, 50], [287, 56], [206, 94], [281, 96]] as [cx, cy] (`${cx}`)}<circle class="rd2" {cx} {cy} r="3" />{/each}
      <path class="sl2 ln" stroke-width="2" d="M186 62 l6 -4 l5 3 l8 -7 M238 64 h18 M238 70 h12 M278 66 h18 M194 108 h22 M268 104 h24 M268 110 h14" />

      <!-- chatter, overhead left -->
      <g class="pop p1" transform="translate(78 64)">
        <path class="sl1" d="M-20 -14 h40 a8 8 0 0 1 8 8 v12 a8 8 0 0 1 -8 8 h-26 l-9 8 v-8 h-5 a8 8 0 0 1 -8 -8 v-12 a8 8 0 0 1 8 -8z" />
        <path class="sl3 ln" stroke-width="2.6" d="M-12 -4 h22 M-12 4 h13" />
      </g>
      <g class="pop p2" transform="translate(130 38)">
        <path class="sg1" d="M-16 -12 h32 a7 7 0 0 1 7 7 v10 a7 7 0 0 1 -7 7 h-6 v8 l-9 -8 h-17 a7 7 0 0 1 -7 -7 v-10 a7 7 0 0 1 7 -7z" />
        <path class="sg3" d="M0 5.4 c-6 -4 -8.4 -6.4 -8.4 -9 c0 -2.4 2 -3.8 4 -3.8 c1.8 0 3.2 1 4.4 2.4 c1.2 -1.4 2.6 -2.4 4.4 -2.4 c2 0 4 1.4 4 3.8 c0 2.6 -2.4 5 -8.4 9z" />
      </g>
      <g class="pop p3" transform="translate(138 92)">
        <path class="ppr" d="M-14 -10 h28 a6 6 0 0 1 6 6 v8 a6 6 0 0 1 -6 6 h-16 l-7 6 v-6 h-5 a6 6 0 0 1 -6 -6 v-8 a6 6 0 0 1 6 -6z" />
        <path class="sa3 ln" stroke-width="2.4" d="M-7 3 l5 -6 l4 4 l6 -6" />
      </g>

      <!-- the coin on its stand, glowing -->
      <circle cx="240" cy="176" r="56" fill="url(#{uid}-glow)" />
      <path class="sl2" d="M222 214 l4 -14 h28 l4 14z" />
      <path class="sl3" d="M240 200 h14 l4 14 h-18z" />
      <g class="spin"><FlatCoin x={240} y={172} r={28} /></g>

      <!-- researchers behind the table -->
      <g class="r1"><FlatPerson x={74} y={300} scale={1.1} shirt="sa" pants="sl" skin="sk1" hair="sa3" hairStyle="long" mood="focus" glasses
        armF={[22, -94, 34, -98]} armN={[-6, -88, 18, -110]}>
        {#snippet hold()}
          <g class="lens">
            <path class="ink ln" stroke-width="4" d="M18 -110 L26 -118" />
            <circle class="sl1" cx="33" cy="-125" r="10" opacity="0.7" />
            <circle class="sl3 ln" cx="33" cy="-125" r="10" stroke-width="3.4" />
            <path class="lit ln" stroke-width="2" d="M27.4 -127 a6 6 0 0 1 4 -4.4" />
          </g>
        {/snippet}
      </FlatPerson></g>
      <g transform="translate(100 182) rotate(-6)">
        <rect class="ppr" width="34" height="26" rx="2" />
        <path class="sl1" d="M4 20 l7 -6 l6 3 l8 -9 l5 3 V22 H4z" />
        <path class="sl3 ln" stroke-width="1.8" d="M4 20 l7 -6 l6 3 l8 -9 l5 3" />
      </g>
      <g class="r2"><FlatPerson x={156} y={300} dir={-1} scale={1.1} shirt="pl" pants="sl" skin="sk3" hair="ink" hairStyle="curly" mood="wonder"
        armN={[4, -92, 12, -132]} armF={[22, -100, 22, -134]}>
        {#snippet hold()}
          <g transform="rotate(-24 14 -138)">
            <rect class="ink" x="6" y="-146" width="12" height="9" rx="3" />
            <rect class="ink" x="6" y="-136" width="12" height="9" rx="3" />
            <rect class="sl3" x="16" y="-147" width="6" height="11" rx="2" />
            <rect class="sl3" x="16" y="-136" width="6" height="11" rx="2" />
            <circle class="sl1" cx="21" cy="-141.5" r="2" /><circle class="sl1" cx="21" cy="-130.5" r="2" />
          </g>
        {/snippet}
      </FlatPerson></g>
      <g class="r3"><FlatPerson x={318} y={300} dir={-1} scale={1.1} shirt="sl" pants="pl" skin="sk2" hair="pl3" hairStyle="bun" mood="calm"
        armN={[6, -86, 18, -78]} armF={[18, -90, 28, -80]} /></g>
      <g class="r4"><FlatPerson x={396} y={300} dir={-1} scale={1.1} shirt="sg" pants="sl" skin="sk1" hair="ink" hairStyle="swoop" mood="smile"
        armN={[18, -100, 28, -114]} armF={[24, -92, 32, -86]} /></g>

      <!-- table -->
      <!-- the devil's advocate -->
      <g class="devil"><FlatPerson x={444} y={296} dir={-1} scale={1} shirt="rd" pants="pl" skin="sk2" hair="ink" hairStyle="crop" mood="smirk" horns
        armN={[8, -90, -2, -84]} armF={[30, -110, 34, -138]} /></g>
      <rect class="sk2 finger" x="408.2" y="149" width="3.6" height="9" rx="1.8" />
      <g class="pop p4" transform="translate(410 102)" filter="url(#{uid}-lift)">
        <path class="rd1" d="M-18 -14 h36 a8 8 0 0 1 8 8 v12 a8 8 0 0 1 -8 8 h-10 l3 10 l-14 -10 h-15 a8 8 0 0 1 -8 -8 v-12 a8 8 0 0 1 8 -8z" />
        <path class="rd3 ln" stroke-width="3" d="M-8 -4 c0 -4.4 8 -4.4 8 0 c0 3.4 -4 3.4 -4 7 M-4 10 v0.1 M8 -6 v8 M8 10 v0.1" />
      </g>
      <rect class="sa2" x="18" y="222" width="444" height="110" />
      <rect class="sa3" x="18" y="222" width="444" height="110" opacity="0.35" />
      <rect class="shd" opacity="0.14" x="18" y="222" width="444" height="7" />
      <path class="sa3 ln" opacity="0.5" d="M18 300 H462" stroke-width="2" />
      <rect class="sa2" x="8" y="208" width="464" height="16" rx="5" />
      <rect class="sa1" x="12" y="208" width="456" height="4" rx="2" opacity="0.85" />
      <!-- notes taped to the front of the counter -->
      <g transform="translate(78 250) rotate(-4)"><rect class="ppr" width="44" height="34" rx="2" /><path class="sl2 ln" stroke-width="2" d="M6 24 l8 -8 l7 4 l9 -10 l8 5" /><rect class="sa1" x="16" y="-4" width="12" height="7" opacity="0.9" /></g>
      <g transform="translate(372 246) rotate(3)"><rect class="ppr" width="40" height="36" rx="2" /><path class="sg2 ln" stroke-width="2.4" d="M8 12 h24 M8 19 h18 M8 26 h22" /><rect class="sa1" x="14" y="-4" width="12" height="7" opacity="0.9" /></g>
      <!-- on the table: laptop, papers, blocks -->
      <path class="sl2" d="M276 212 l4 -32 h44 l-2 32z" />
      <path class="sl3" d="M302 180 h22 l-2 32 h-24z" opacity="0.6" />
      <circle class="sa2" cx="300" cy="196" r="5" />
      <rect class="sl3" x="268" y="210" width="62" height="4" rx="2" />
      <rect class="ppr" x="56" y="204" width="30" height="9" rx="1.4" transform="rotate(-3 71 208)" />
      {#each blocks as b (`${b.x}${b.y}`)}
        <g class={b.t === 'sa' ? 'lift' : undefined}>
          <rect class="{b.t}2" x={b.x - b.s / 2} y={b.y - b.s} width={b.s} height={b.s} rx="2" />
          <path class="{b.t}1" d="M{b.x - b.s / 2} {b.y - b.s} l5 -5 h{b.s} l-5 5z" />
          <path class="{b.t}3" d="M{b.x + b.s / 2} {b.y - b.s} l5 -5 v{b.s} l-5 5z" />
        </g>
      {/each}
      <path class="sg3 ln" stroke-width="2" d="M358 188 h8 M367 168 v-1" />
      <rect class="sg3 ln" x="358" y="185" width="8" height="5" rx="2.5" stroke-width="1.6" />

    </g>
  {/snippet}
</Illo>

<style>
  @media (prefers-reduced-motion: no-preference) {
    :global([data-live] .eyes) { animation: study-flat-blink 4200ms linear infinite; }
    :global([data-live] .r2 .eyes) { animation-delay: -1300ms; }
    :global([data-live] .r3 .eyes) { animation-delay: -2600ms; }
    :global([data-live] .devil .eyes) { animation-delay: -700ms; }
    :global([data-live] .r3 .head) { animation: study-flat-nod 2400ms cubic-bezier(0.45, 0, 0.55, 1) infinite; }
    :global([data-live] .r4 .head) { animation: study-flat-nod 3000ms -800ms cubic-bezier(0.45, 0, 0.55, 1) infinite; }
    :global([data-live] .lens) { animation: study-flat-sweep 3600ms cubic-bezier(0.34, 1.56, 0.64, 1) infinite; transform-box: view-box; transform-origin: 18px -110px; }
    :global([data-live] .pop) { animation: study-flat-pop 4800ms cubic-bezier(0.34, 1.56, 0.64, 1) infinite both; transform-box: fill-box; transform-origin: 30% 100%; }
    :global([data-live] .pop.p2) { animation-delay: 1200ms; }
    :global([data-live] .pop.p3) { animation-delay: 2400ms; }
    :global([data-live] .pop.p4) { animation: study-flat-pop 4800ms 3200ms cubic-bezier(0.34, 1.56, 0.64, 1) infinite both; transform-origin: 70% 100%; }
    :global([data-live] .finger) { animation: study-flat-wag 900ms cubic-bezier(0.45, 0, 0.55, 1) infinite alternate; transform-box: fill-box; transform-origin: 50% 100%; }
    :global([data-live] .lift) { animation: study-flat-lift 3000ms cubic-bezier(0.34, 1.56, 0.64, 1) infinite; }
    :global([data-live] .spin) { animation: study-flat-bob 3000ms cubic-bezier(0.45, 0, 0.55, 1) infinite alternate; }
  }
  @keyframes -global-study-flat-blink { 0%, 92%, 100% { scale: 1 1; } 95% { scale: 1 0.1; } }
  @keyframes -global-study-flat-nod { 0%, 100% { rotate: 0deg; } 30% { rotate: 5deg; } 45% { rotate: -1.5deg; } 60% { rotate: 0deg; } }
  @keyframes -global-study-flat-sweep { 0%, 100% { rotate: 0deg; translate: 0 0; } 35% { rotate: 10deg; translate: 4px 4px; } 65% { rotate: -4deg; translate: -2px 0; } }
  @keyframes -global-study-flat-pop { 0% { opacity: 0; scale: 0.3; } 10%, 72% { opacity: 1; scale: 1; } 82%, 100% { opacity: 0; scale: 0.92; } }
  @keyframes -global-study-flat-wag { from { rotate: -14deg; } to { rotate: 14deg; } }
  @keyframes -global-study-flat-lift { 0%, 100% { translate: 0 0; } 40%, 60% { translate: 0 -10px; } }
  @keyframes -global-study-flat-bob { from { translate: 0 0; } to { translate: 0 -5px; } }
</style>
