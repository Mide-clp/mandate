<!--
  HeroScene: the front picture of the Guide. It shows the workshop in three stages, on three platforms joined by belts:
    Found: the mast of the data sources and the listing machine, on a drum.
    Researched: the coin on its turntable, with two researchers and the devil's advocate, on a raised octagon.
    Your call: your desk with its three answers.
  One coin makes the trip in a calm loop. It moves along the belt and stops at the turntable while the devil's
  advocate lifts his pen. Then it lands on your desk with a small squash, fades and starts again.
  The people blink from time to time.
  The loop runs only while play is set (the hero is in view and motion is allowed).
  Otherwise nothing moves, and the coin stays on the turntable.
  It is decorative. The words next to it say the same.
  Props: play.
-->
<script lang="ts">
  import Frame from './Frame.svelte';
  import Prism from './Prism.svelte';
  import Box from './Box.svelte';
  import Belt from './Belt.svelte';
  import Coin from './Coin.svelte';
  import Person from './Person.svelte';
  import { cast } from './cast';
  import { P, at, rect, ngon, octo } from './iso';
  import Mast from './things/Mast.svelte';
  import Hopper from './things/Hopper.svelte';
  import Turntable from './things/Turntable.svelte';
  import OfficeDesk from './things/OfficeDesk.svelte';
  import Plant from './things/Plant.svelte';
  import type { Belt as BeltT } from './world';
  let { play = false }: { play?: boolean } = $props();

  const B = { x: 0, y: -260, z: 30 }, C = { x: 270, y: -260 };
  const belts: BeltT[] = [
    { id: 'hero-b1', a: [0, -74, 10], b: [0, -160, 40], w: 26 },
    { id: 'hero-b2', a: [90, -260, 40], b: [190, -260, 10], w: 26 },
  ];
  const R = 13;
  const pt = (x: number, y: number, z: number) => { const [a, b] = P(x, y, z + R); return `${a.toFixed(1)}px ${b.toFixed(1)}px`; };
  const path = [
    { offset: 0, translate: pt(8, -30, 10), opacity: 0, scale: '0.7' },
    { offset: 0.05, translate: pt(8, -40, 10), opacity: 1, scale: '1' },
    { offset: 0.1, translate: pt(0, -74, 10), opacity: 1, scale: '1', easing: 'cubic-bezier(0.65, 0, 0.35, 1)' },
    { offset: 0.26, translate: pt(0, -160, 40), opacity: 1, scale: '1' },
    { offset: 0.32, translate: pt(0, -260, 42), opacity: 1, scale: '1' },
    { offset: 0.5, translate: pt(0, -260, 42), opacity: 1, scale: '1', easing: 'cubic-bezier(0.65, 0, 0.35, 1)' },
    { offset: 0.56, translate: pt(90, -260, 40), opacity: 1, scale: '1' },
    { offset: 0.68, translate: pt(190, -260, 10), opacity: 1, scale: '1', easing: 'cubic-bezier(0.22, 1, 0.36, 1)' },
    { offset: 0.74, translate: pt(258, -262, 30), opacity: 1, scale: '1.12 0.86' },
    { offset: 0.77, translate: pt(258, -262, 30), opacity: 1, scale: '1' },
    { offset: 0.93, translate: pt(258, -262, 30), opacity: 1, scale: '1' },
    { offset: 1, translate: pt(258, -262, 30), opacity: 0, scale: '0.8' },
  ];
  let svgHost = $state<HTMLDivElement>();
  $effect(() => {
    if (!play || !svgHost) return;
    const q = (k: string) => svgHost!.querySelector(`[data-k="${k}"]`);
    const anims: Animation[] = [];
    const loop = { duration: 14000, iterations: Infinity };
    const coin = q('hero-coin');
    if (coin) anims.push(coin.animate(path, loop));
    const arm = q('hdev-armN');
    if (arm) anims.push(arm.animate([{ rotate: '0deg' }, { offset: 0.36, rotate: '0deg', easing: 'cubic-bezier(0.65, 0, 0.35, 1)' }, { offset: 0.4, rotate: '12deg', easing: 'cubic-bezier(0.65, 0, 0.35, 1)' }, { offset: 0.44, rotate: '-14deg', easing: 'cubic-bezier(0.34, 1.56, 0.64, 1)' }, { offset: 0.5, rotate: '0deg' }, { rotate: '0deg' }], loop));
    for (const [k, at0] of [['hdev', 0.46], ['hmkt', 0.15], ['hyou', 0.8], ['hwal', 0.6]] as const) {
      const eyes = q(`${k}-eyes`);
      if (eyes) anims.push(eyes.animate([{ scale: '1 1' }, { offset: at0, scale: '1 1' }, { offset: at0 + 0.006, scale: '1 0.1' }, { offset: at0 + 0.013, scale: '1 1' }, { scale: '1 1' }], loop));
    }
    for (const id of ['hero-b1', 'hero-b2']) {
      const run = q(`${id}-run`), bl = belts.find((b) => b.id === id)!;
      if (!run) continue;
      const [dx, dy] = P(bl.b[0] - bl.a[0], bl.b[1] - bl.a[1], bl.b[2] - bl.a[2]);
      const len = Math.hypot(bl.b[0] - bl.a[0], bl.b[1] - bl.a[1]), k = (Math.round(len / 12) * 12) / len;
      const [o0, o1] = id === 'hero-b1' ? [0.1, 0.26] : [0.56, 0.68];
      anims.push(run.animate([{ translate: '0px 0px' }, { offset: o0, translate: '0px 0px', easing: 'cubic-bezier(0.65, 0, 0.35, 1)' }, { offset: o1, translate: `${(dx * k).toFixed(1)}px ${(dy * k).toFixed(1)}px` }, { translate: `${(dx * k).toFixed(1)}px ${(dy * k).toFixed(1)}px` }], loop));
    }
    return () => { for (const a of anims) a.cancel(); };
  });
</script>

<div class="host" bind:this={svgHost}>
  <Frame view={[-190, -300, 920, 440]} name="hero" grain>
    {#snippet children(uid)}
      <defs>
        <radialGradient id="{uid}-ground"><stop offset="0" class="shd" stop-opacity="0.15" /><stop offset="1" class="shd" stop-opacity="0" /></radialGradient>
      </defs>
      {#each [[0, 0, 0], [B.x, B.y, B.z], [C.x, C.y, 0]] as [x, y, z], i (i)}
        {@const c = P(x, y, z)}<ellipse fill="url(#{uid}-ground)" cx={c[0] + 20} cy={c[1] + 64 + z} rx="170" ry="54" />
      {/each}

      <!-- Researched: the raised octagon, at the back. -->
      {#each [[-80, -330], [70, -330], [-80, -200], [70, -200]] as [lx, ly] (`${lx}${ly}`)}
        <Box x={lx} y={ly} z={-20} w={7} d={7} h={B.z + 8} ramp="sl" rim={false} />
      {/each}
      <g transform="translate({at(B.x, B.y, B.z)})">
        <Prism shape={octo(-92, -92, 184, 184, 48)} z={-12} h={12} ramp="pl" top="flr" band={7} bandClass="pl1" />
        <Person k="hmkt" {...cast.market} x={P(-52, -40)[0]} y={P(-52, -40)[1]} scale={0.56} dir={1}
          armN={[6, -94, 22, -106]} armF={[16, -88, 18, -80]}>
          {#snippet hold()}
            <path class="ink ln" stroke-width="4" d="M22 -106 L30 -114" />
            <circle class="sl1" cx="37" cy="-121" r="10" opacity="0.6" />
            <circle class="sl3 ln" cx="37" cy="-121" r="10" stroke-width="3.6" />
          {/snippet}
        </Person>
        <Person k="hwal" {...cast.wallet} x={P(46, -52)[0]} y={P(46, -52)[1]} scale={0.56} dir={-1} />
        <g transform="translate({at(0, 0, 0)})"><Turntable /></g>
        <Box x={36} y={34} w={24} d={24} h={12} ramp="rd" />
        <Person k="hdev" {...cast.devil} x={P(48, 46, 12)[0]} y={P(48, 46, 12)[1]} scale={0.56} dir={-1}
          armN={[4, -94, 8, -124]} armF={[16, -90, 20, -84]}>
          {#snippet hold()}<g transform="rotate(-20 9 -128)"><rect class="rd3" x="6.4" y="-142" width="5" height="18" rx="1.6" /><path class="rd1" d="M6.4 -142 l2.5 -5 l2.5 5z" /></g>{/snippet}
        </Person>
      </g>

      <!-- Found: the drum with the mast and the listing machine. -->
      <Prism shape={ngon(0, 0, 78, 40)} z={-14} h={14} ramp="sl" top="flr" band={7} bandClass="sl1" />
      <g transform="translate({at(-32, -30, 0)}) scale(0.8)"><Mast /></g>
      <g transform="translate({at(14, 8, 0)}) scale(0.8)"><Hopper /></g>
      <g transform="translate({at(44, 44, 0)}) scale(0.8)"><Plant /></g>

      {#each belts as b (b.id)}<Belt belt={b} />{/each}

      <!-- Your call: a square floor with your desk. -->
      <g transform="translate({at(C.x, C.y, 0)})">
        <Prism shape={rect(-84, -84, 168, 168)} z={-14} h={14} ramp="sa" top="flr" band={7} bandClass="sa1" />
        <Box x={-34} y={-62} z={12} w={34} d={7} h={40} ramp="pl" />
        <Person k="hyou" {...cast.you} x={P(-18, -34)[0]} y={P(-18, -34)[1] + 22} scale={0.56} dir={-1}
          armN={[6, -86, 26, -80]} armF={[16, -88, 34, -84]} />
        <g transform="translate({at(0, 16, 0)})"><OfficeDesk /></g>
        <g transform="translate({at(56, -56, 0)}) scale(0.8)"><Plant /></g>
      </g>

      <!-- The coin that makes the trip (at rest: on the turntable). -->
      <g data-k="hero-coin" style="translate: {pt(0, -260, 42)}"><Coin r={R} sparkle /></g>
    {/snippet}
  </Frame>
</div>

<style>
  .host { width: 100%; aspect-ratio: 920 / 440; }
</style>
