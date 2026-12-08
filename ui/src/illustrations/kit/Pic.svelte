<!--
  Pic: one of the pictures of the Guide outside the film (pics.ts names them).
  It is a page picture for the tour, a topic icon, or a term picture for the glossary.
  Most are a small isometric diorama on its own tile, with its cast shadow.
  The tile is a platform in the workshop materials, with light from the top left.
  It uses the same things and the same people as the film.
  Or it is a portrait: one of the cast, front-on, head and shoulders, in a round badge.
  It is decorative, because the words next to it say the same. Thus it is hidden from assistive tech.
  Nothing moves.
  Props: name, grain (the fine speckle; use it at card size, and turn it off for small icons).
  Hooks: [data-pic={name}].
-->
<script lang="ts">
  import type { Component } from 'svelte';
  import Frame from './Frame.svelte';
  import Prism from './Prism.svelte';
  import Box from './Box.svelte';
  import Coin from './Coin.svelte';
  import Person from './Person.svelte';
  import Belt from './Belt.svelte';
  import { cast, type Role } from './cast';
  import { P, at, rect, ngon } from './iso';
  import { VIEW, type PicName } from './pics';
  import Mast from './things/Mast.svelte';
  import Hopper from './things/Hopper.svelte';
  import Bin from './things/Bin.svelte';
  import Arch from './things/Arch.svelte';
  import Kiosk from './things/Kiosk.svelte';
  import Lens from './things/Lens.svelte';
  import EvidenceBoard from './things/EvidenceBoard.svelte';
  import Easel from './things/Easel.svelte';
  import LaptopDesk from './things/LaptopDesk.svelte';
  import Turntable from './things/Turntable.svelte';
  import Dial from './things/Dial.svelte';
  import Chance from './things/Chance.svelte';
  import OfficeDesk from './things/OfficeDesk.svelte';
  import WatchBoard from './things/WatchBoard.svelte';
  import Binoculars from './things/Binoculars.svelte';
  import Cabinet from './things/Cabinet.svelte';
  import PrintTable from './things/PrintTable.svelte';
  import Jar from './things/Jar.svelte';
  import Clipboard from './things/Clipboard.svelte';
  import SwitchPanel from './things/SwitchPanel.svelte';
  import StopButton from './things/StopButton.svelte';
  import Monitor from './things/Monitor.svelte';
  import ServerRack from './things/ServerRack.svelte';
  import Receipt from './things/Receipt.svelte';
  import StepsBoard from './things/StepsBoard.svelte';
  import Report from './things/Report.svelte';
  import Claim from './things/Claim.svelte';
  import Certificate from './things/Certificate.svelte';
  import Answer from './things/Answer.svelte';
  import SignoffGate from './things/SignoffGate.svelte';
  let { name, grain = false }: { name: PicName; grain?: boolean } = $props();
  const view = $derived(VIEW[name]);
  const portraits: Partial<Record<PicName, Role>> = { 'p-project': 'project', 'p-wallet': 'wallet', 'p-social': 'social', 'p-market': 'market', 'p-devil': 'devil', 'p-reviewer': 'reviewer' };
  const soBelt = { id: 'pic-so', a: [-70, 22, 8], b: [70, 22, 8], w: 22 } as { id: string; a: [number, number, number]; b: [number, number, number]; w: number };
  const belt = { id: 'pic-belt', a: [-70, 46, 8], b: [60, 46, 8], w: 22 } as { id: string; a: [number, number, number]; b: [number, number, number]; w: number };
</script>

{#snippet tile(x: number, y: number, w: number, d: number, ramp: string)}
  <Prism shape={rect(x, y, w, d)} z={-10} h={10} ramp={ramp} top="flr" band={5} bandClass="{ramp}1" />
{/snippet}
{#snippet disc(r: number, ramp: string)}
  <Prism shape={ngon(0, 0, r, 36)} z={-8} h={8} ramp={ramp} top="flr" band={4} bandClass="{ramp}1" />
{/snippet}
{#snippet place(x: number, y: number, z: number, C: Component)}
  <g transform="translate({at(x, y, z)})"><C /></g>
{/snippet}
{#snippet coinAt(x: number, y: number, z: number, r: number, tone: 'gold' | 'pale' | 'bad' = 'gold', glint = false)}
  {@const c = P(x, y, z + r)}
  <ellipse class="shd" opacity="0.16" cx={c[0] + r * 0.5} cy={P(x, y, z)[1] + 1} rx={r * 0.9} ry={r * 0.32} />
  <Coin x={c[0]} y={c[1]} {r} {tone} sparkle={glint} />
{/snippet}
{#snippet portrait(role: Role, uid: string)}
  {@const l = cast[role]}
  <clipPath id="{uid}-clip"><circle cx="0" cy={view[1] + 34} r="32" /></clipPath>
  <circle class={role === 'devil' ? 'rd1' : 'gnd'} cx="0" cy={view[1] + 34} r="32" />
  <g clip-path="url(#{uid}-clip)"><Person {...l} x={-4} y={0} dir={1} armN={[-14, -86, -12, -64]} armF={[14, -86, 13, -64]} /></g>
  <circle class="sl2 ln" cx="0" cy={view[1] + 34} r="32" stroke-width="1.6" opacity="0.6" />
{/snippet}

<Frame view={view} {grain} {name}>
  {#snippet children(uid)}
    {#if portraits[name]}
      {@render portrait(portraits[name]!, uid)}
    {:else if name === 'home' || name === 'desk'}
      {@render tile(-74, -96, 148, 140, 'sl')}
      <Box x={-36} y={-80} z={12} w={34} d={7} h={40} ramp="pl" />
      <Person {...cast.you} x={P(-20, -50)[0]} y={P(-20, -50)[1] + 22} scale={0.6} dir={-1} armN={[6, -86, 26, -80]} armF={[16, -88, 34, -84]} />
      {@render place(0, 0, 0, OfficeDesk)}
      {@render coinAt(25, 0, 34, 9)}
    {:else if name === 'live'}
      {@render tile(-90, -60, 170, 130, 'sl')}
      <Belt belt={belt} />
      {@render coinAt(-40, 46, 8, 9, 'pale')}
      {@render coinAt(10, 46, 8, 9)}
      {@render place(30, -20, 0, Monitor)}
    {:else if name === 'research'}
      {@render tile(-80, -70, 160, 130, 'pl')}
      {@render place(-34, -10, 0, Cabinet)}
      {@render coinAt(-34, -10, 64, 10)}
      <g transform="translate({at(40, -20, 0)}) scale(0.82)"><Dial /></g>
    {:else if name === 'watchlist' || name === 'board'}
      {@render tile(-68, -58, 136, 112, 'sg')}
      {@render place(0, -40, 0, WatchBoard)}
      {#if name === 'watchlist'}{@render place(20, 30, 0, Binoculars)}{/if}
    {:else if name === 'portfolio' || name === 'print'}
      {#if name === 'portfolio'}{@render tile(-80, -64, 160, 128, 'sg')}{:else}{@render tile(-42, -38, 84, 76, 'sg')}{/if}
      {#if name === 'portfolio'}{@render place(-46, -30, 0, Cabinet)}{/if}
      {@render place(name === 'portfolio' ? 20 : 0, 10, 0, PrintTable)}
    {:else if name === 'money'}
      {@render tile(-80, -64, 160, 128, 'sl')}
      {@render place(-24, 0, 0, Jar)}
      {@render place(46, -30, 0, Clipboard)}
    {:else if name === 'tune'}
      {@render tile(-84, -70, 168, 140, 'sl')}
      {@render place(-10, -40, 0, SwitchPanel)}
      {@render place(30, 30, 0, StopButton)}
    {:else if name === 'subject'}
      {@render tile(-80, -64, 160, 128, 'pl')}
      {@render place(-14, -10, 0, Turntable)}
      {@render coinAt(-14, -10, 12, 16, 'gold', true)}
      {@render place(42, 34, 0, Report)}
    {:else if name === 'bundle'}
      <Prism shape={ngon(0, 0, 96, 8, Math.PI / 8)} z={-12} h={12} ramp="pl" top="flr" band={6} bandClass="pl1" />
      {@render place(-34, -60, 0, Easel)}
      <Person {...cast.market} x={P(-30, -20)[0]} y={P(-30, -20)[1]} scale={0.5} dir={1} />
      <Person {...cast.wallet} x={P(40, -58)[0]} y={P(40, -58)[1]} scale={0.5} dir={-1} />
      {@render place(0, 0, 0, Turntable)}
      {@render coinAt(0, 0, 12, 13)}
      <Box x={40} y={36} w={22} d={22} h={12} ramp="rd" />
      <Person {...cast.devil} x={P(51, 47, 12)[0]} y={P(51, 47, 12)[1]} scale={0.5} dir={-1} armN={[4, -94, 8, -124]} />
      <Person {...cast.project} x={P(-40, 54)[0]} y={P(-40, 54)[1]} scale={0.5} dir={1} />
    {:else if name === 'run'}
      {@render tile(-84, -70, 168, 140, 'sa')}
      {@render place(-10, -40, 0, StepsBoard)}
      {@render place(20, 20, 0, LaptopDesk)}
      <Person {...cast.project} x={P(44, 46)[0]} y={P(44, 46)[1]} scale={0.55} dir={-1} armN={[2, -90, 14, -88]} armF={[10, -92, 22, -92]} />
    {:else if name === 'candidates' || name === 'mast'}
      {#if name === 'candidates'}
        <Prism shape={ngon(0, 0, 92, 36)} z={-12} h={12} ramp="sl" top="flr" band={6} bandClass="sl1" />
        {@render place(-30, -45, 0, Mast)}
        {@render place(0, 10, 0, Hopper)}
        {@render place(-3, 67, 0, Bin)}
      {:else}
        {@render disc(40, 'sl')}
        {@render place(0, 0, 0, Mast)}
      {/if}
    {:else if name === 'evidence'}
      {@render tile(-90, -70, 180, 130, 'pl')}
      {@render place(10, -40, 0, EvidenceBoard)}
      <g transform="translate({at(-26, 30, 0)}) scale(0.72)"><Claim verdict="held" /></g>
      <g transform="translate({at(40, 34, 0)}) scale(0.72)"><Claim verdict="struck" /></g>
    {:else if name === 'tape' || name === 'receipt'}
      {@render tile(-30, -30, 100, 128, 'sa')}
      {@render place(0, 0, 0, Receipt)}
    {:else if name === 'ops'}
      {@render tile(-80, -64, 160, 128, 'sl')}
      {@render place(-20, -10, 0, ServerRack)}
      {@render place(50, -10, 0, Cabinet)}
    {:else if name === 'coin-new' || name === 'coin' || name === 'coin-bad'}
      <Prism shape={ngon(0, 0, 21, 36)} z={-6} h={6} ramp="sl" top="flr" band={3} bandClass="sl1" />
      {@render coinAt(0, 0, 0, 15, name === 'coin-bad' ? 'bad' : 'gold', name === 'coin-new')}
    {:else if name === 'magnifier'}
      {@render disc(24, 'sl')}
      {@render coinAt(-2, 2, 0, 14)}
      <g transform="translate(14 -14) rotate(-30)">
        <rect class="sa3" x="-3.4" y="10" width="6.8" height="22" rx="3" />
        <circle class="sl1" r="13" opacity="0.5" /><circle class="sl3 ln" r="13" stroke-width="4" />
        <path class="lit ln" stroke-width="2" d="M-8 -3 a9 9 0 0 1 5 -6" />
      </g>
    {:else if name === 'arch'}
      {@render tile(-24, -44, 48, 88, 'sg')}
      {@render place(0, 0, 0, Arch)}
    {:else if name === 'answers' || name === 'a-watch' || name === 'a-reject' || name === 'a-later'}
      <g transform={name === 'answers' ? '' : 'scale(1.1)'}><Answer kind={name === 'answers' ? 'all' : name === 'a-watch' ? 'watch' : name === 'a-reject' ? 'reject' : 'later'} /></g>
    {:else if name === 'easel'}
      {@render disc(34, 'sa')}
      {@render place(0, 0, 0, Easel)}
    {:else if name === 'jar'}
      {@render disc(42, 'sl')}
      {@render place(0, 0, 0, Jar)}
    {:else if name === 'certificate'}
      {@render place(0, 0, 0, Certificate)}
    {:else if name === 'monitor'}
      {@render place(0, 0, 0, Monitor)}
    {:else if name === 'kiosk'}
      {@render tile(-40, -40, 80, 80, 'sl')}
      {@render place(10, -10, 0, Kiosk)}
      {@render coinAt(-24, 20, 0, 12)}
      <g transform="translate({at(0, -6, 96)})"><Lens /></g>
    {:else if name === 'researchers'}
      {#each ['market', 'social', 'wallet', 'project'] as r, i (r)}
        <g transform="translate({-63 + i * 42} 0)">
          <clipPath id="{uid}-row-{r}"><circle cx="0" cy="-152" r="20" /></clipPath>
          <circle class="gnd" cx="0" cy="-152" r="20" />
          <g clip-path="url(#{uid}-row-{r})"><Person {...cast[r as Role]} x={-2} y={-59} scale={0.62} /></g>
        </g>
      {/each}
    {:else if name === 'claim-struck' || name === 'claim'}
      <Claim verdict={name === 'claim' ? 'held' : 'struck'} />
    {:else if name === 'report'}
      {@render disc(40, 'pl')}
      {@render place(0, 0, 0, Report)}
    {:else if name === 'dial'}
      {@render place(0, 0, 0, Dial)}
    {:else if name === 'chance'}
      {@render place(0, 0, 0, Chance)}
    {:else if name === 'clipboard'}
      {@render place(0, 0, 0, Clipboard)}
    {:else if name === 'binoculars'}
      {@render disc(30, 'sg')}
      {@render place(0, 0, 0, Binoculars)}
    {:else if name === 'ai-on' || name === 'ai-off'}
      {@render disc(52, 'sl')}
      <SwitchPanel paused={name === 'ai-off'} />
    {:else if name === 'signoff'}
      {@render tile(-84, -40, 168, 104, 'sa')}
      <Belt belt={soBelt} />
      <g transform="translate({at(20, -4, 0)})"><SignoffGate axis="y" /></g>
      {@render coinAt(-10, 22, 8, 11)}
      {@render coinAt(-40, 22, 8, 11, 'pale')}
    {:else if name === 'controls'}
      {@render tile(-84, -70, 168, 140, 'sl')}
      {@render place(-14, -40, 0, SwitchPanel)}
      <g transform="translate({at(40, 26, 0)})">
        <Prism shape={ngon(0, 0, 22, 30)} z={0} h={20} ramp="sl" shadow={14} />
        <ellipse class="sa3" cx="0" cy="-20" rx="17" ry="8.5" />
        <path class="sa2" d="M-15 -22 v-6 a15 7.5 0 0 0 30 0 v6 a15 7.5 0 0 1 -30 0z" />
        <ellipse class="sa1" cx="0" cy="-28" rx="15" ry="7.5" />
        <g transform="matrix(1 0.5 -1 0.5 0 -28)"><rect class="ink" x="-5" y="-4" width="3.4" height="8" rx="1" /><rect class="ink" x="1.6" y="-4" width="3.4" height="8" rx="1" /></g>
      </g>
    {:else if name === 'themes'}
      {@render tile(-84, -60, 168, 120, 'pl')}
      <Box x={-60} y={-40} z={10} w={110} d={7} h={70} ramp="sa" shadow={18}>
        {#snippet onLeft()}
          <rect class="sa1" x="4" y="4" width="102" height="62" rx="3" />
          <path class="rd2 ln" stroke-width="1.8" d="M78 20 L28 30 L52 50 L86 48 Z" />
          {#each [[28, 30], [52, 50], [86, 48]] as [x, y] (x)}<g transform="translate({x} {y})"><Coin r={6} view="face" tone="pale" /></g>{/each}
          <g transform="translate(78 18)"><Coin r={8} view="face" /></g>
          <path class="sg2" d="M92 22 l5 -7 l5 7 h-3 v6 h-4 v-6z" />
        {/snippet}
      </Box>
      {#each [-52, 40] as lx (lx)}<Box x={lx} y={-36} w={5} d={4} h={10} ramp="sl" rim={false} />{/each}
    {:else if name === 'stop'}
      {@render disc(42, 'sl')}
      {@render place(0, 0, 0, StopButton)}
    {/if}
  {/snippet}
</Frame>

