<!--
  Journey: "How it works" on the Guide, the life of one coin from listing to your decision, told as a scroll story.
  Desk: the steps run down the left; on the right the Guide's workshop (the same isometric world the film moves
  through, kit/World.svelte) stays in place while its camera glides from station to station as you read (scroll
  linked, so it moves exactly as far as you read). The coin travels with it, and when a step becomes the one you are
  reading, its station plays its part once (the arch scans and lights its lamps, the dial's needle swings and
  settles), taken from the film's own timeline. A label over the picture names the step, what it costs and whether
  Stop everything pauses it.
  Hand: no sticky picture; each step opens with a still of its station, framed the same way.
  Reduced motion: the camera rests on the step you are reading and moves in one jump, no station plays, and every
  step is shown from the start; the words carry the whole meaning.
  Props: stages (Stage[] from journey.ts).
  Hooks: [data-component="Journey"], [data-step={id}][data-active], [data-board], [data-coin], [data-step-art={id}],
  [data-flag].
-->
<script lang="ts">
  import { useLive, fill } from './live.svelte';
  const live = useLive();
  const fig = $derived(live.current.fig);
  import { MediaQuery } from 'svelte/reactivity';
  import Glyph from '#lib/components/Glyph.svelte';
  import World from './kit/World.svelte';
  import Coin from './kit/Coin.svelte';
  import Frame from './kit/Frame.svelte';
  import './kit/palette.css';
  import { motion } from '#lib/motion.svelte';
  import { reveal } from '#lib/motion/reveal';
  import { CAMS, COIN_R, stop as stopAt, type StationId } from './kit/world';
  import { TRACKS } from './film/timeline';
  import { keyframes } from './film/motion';
  import { LENGTH } from './film/script';
  import type { Stage } from './journey';

  let { stages }: { stages: Stage[] } = $props();

  const desk = new MediaQuery('(width >= 1024px)');
  const VB = 1000; // the board's square view
  const VIS = 0.82; // the share of a film camera's width the square board shows

  let f = $state(0); // reading position: 0 at the first step, n - 1 at the last, fractional in between
  const active = $derived(Math.round(f));
  // Between two steps the camera eases (it rests on a station while you read it, and travels between).
  const shownF = $derived.by(() => {
    if (motion.reduced) return active;
    const i = Math.floor(f), k = f - i, e = k < 0.2 ? 0 : k > 0.8 ? 1 : ((k - 0.2) / 0.6) ** 2 * (3 - 2 * ((k - 0.2) / 0.6));
    return i + e;
  });
  const at = (i: number) => stages[Math.max(0, Math.min(stages.length - 1, i))].at;
  const view = $derived.by(() => {
    const i = Math.floor(shownF), k = shownF - i, a = CAMS[at(i).cam], b = CAMS[at(i + 1).cam];
    const w = Math.exp(Math.log(a.w) + (Math.log(b.w) - Math.log(a.w)) * k) * VIS;
    const ca = stopAt(at(i).stop), cb = stopAt(at(i + 1).stop);
    return { x: a.x + (b.x - a.x) * k, y: a.y + (b.y - a.y) * k, z: VB / w, coin: [ca[0] + (cb[0] - ca[0]) * k, ca[1] + (cb[1] - ca[1]) * k] };
  });

  let list = $state<HTMLOListElement>();
  $effect(() => {
    if (!list) return;
    let raf = 0;
    const measure = () => {
      raf = 0;
      const steps = [...list!.querySelectorAll<HTMLElement>('[data-step]')];
      if (!steps.length) return;
      const mid = innerHeight * 0.5;
      const c = steps.map((s) => { const r = s.getBoundingClientRect(); return r.top + Math.min(r.height, innerHeight * 0.6) * 0.5; });
      let v = 0;
      if (mid <= c[0]) v = 0;
      else if (mid >= c[c.length - 1]) v = c.length - 1;
      else for (let i = 0; i < c.length - 1; i++) if (mid >= c[i] && mid < c[i + 1]) { v = i + (mid - c[i]) / (c[i + 1] - c[i]); break; }
      f = v;
    };
    const on = () => { if (!raf) raf = requestAnimationFrame(measure); };
    measure();
    addEventListener('scroll', on, { passive: true });
    addEventListener('resize', on);
    return () => { removeEventListener('scroll', on); removeEventListener('resize', on); if (raf) cancelAnimationFrame(raf); };
  });

  // The step being read: its station plays its stretch of the film once, then holds; leaving the step lets it rest.
  let board = $state<SVGSVGElement>();
  const skip = /^(cam-|hero|n\d|bad|vig|vdim|night|v\d|b-)/;
  $effect(() => {
    if (!board || !desk.current || motion.reduced) return;
    const st = stages[active]?.at;
    if (!st) return;
    const group = [...board.querySelectorAll(`[data-cull="${st.station}"]`)];
    const anims: Animation[] = [];
    // Each track plays only the step's stretch of the film: the effect starts at act[0] and its active span ends at
    // act[1] (endDelay), where it holds, so the animation finishes there like any entrance.
    const [from, to] = st.act;
    for (const tr of TRACKS) {
      if (skip.test(tr.k)) continue;
      const el = board.querySelector(`[data-k="${tr.k}"]`);
      if (!el || !group.some((g) => g.contains(el))) continue;
      anims.push(el.animate(keyframes(tr, LENGTH), { duration: LENGTH * 1000, delay: -from * 1000, endDelay: -(LENGTH - to) * 1000, fill: 'both' }));
    }
    return () => { for (const a of anims) a.cancel(); };
  });
  const flag = $derived(stages[active]);
  const stillOf = (s: Stage): [number, number, number, number] => { const c = CAMS[s.at.cam], w = c.w * 0.62, h = w * 0.72; return [c.x - w / 2, c.y - h / 2 + 10, w, h]; };
</script>

<div class="journey" data-component="Journey">
  <ol class="steps" bind:this={list}>
    {#each stages as s, i (s.id)}
      <li class="step" data-step={s.id} data-active={active === i ? 'true' : undefined} aria-current={active === i ? 'step' : undefined} {@attach reveal(0)}>
        {#if !desk.current}
          <div class="chip-art" data-step-art={s.id}>
            <Frame view={stillOf(s)} fit="xMidYMid slice"><World only={[s.at.station as StationId]} /></Frame>
          </div>
        {/if}
        <p class="kicker t-label"><span class="t-data">{String(i + 1).padStart(2, '0')}</span> {s.kicker}</p>
        <h3 class="name">{s.name}</h3>
        <p class="line">{fill(s.line, fig)}</p>
        <p class="detail t-secondary">{fill(s.detail, fig)}</p>
        <ul class="tags">
          <li class="tag" data-tone={s.cost.tone}><Glyph name="coins" />{fill(s.cost.label, fig)}</li>
          {#if s.kill}<li class="tag" data-tone="kill" data-fence-tag><Glyph name="octagon-alert" />Stop everything pauses this</li>{/if}
          {#if s.you}<li class="tag" data-tone="you"><Glyph name="hand" />Your decision</li>{/if}
          {#if s.where}<li class="tag" data-tone="where"><a href={s.where.href}><Glyph name="arrow-up-right" />Seen on {s.where.label}</a></li>{/if}
        </ul>
        {#if s.words.length}
          <p class="words t-caption">Words here:
            {#each s.words as w (w.slug)}<a class="link" href={`#term-${w.slug}`}>{w.label}</a>{/each}
          </p>
        {/if}
      </li>
    {/each}
  </ol>

  {#if desk.current}
    <div class="scene" aria-hidden="true">
      <div class="window">
        <svg bind:this={board} class="board" data-board data-illo aria-hidden="true" viewBox="0 0 {VB} {VB}" preserveAspectRatio="xMidYMid slice" focusable="false">
          <g transform="translate({VB / 2} {VB / 2})">
            <g style:scale={view.z.toFixed(4)}>
              <g style:translate={`${(-view.x).toFixed(1)}px ${(-view.y).toFixed(1)}px`}>
                <World>
                  {#snippet coin()}
                    <g data-coin style:translate={`${view.coin[0].toFixed(1)}px ${view.coin[1].toFixed(1)}px`}><Coin r={COIN_R} sparkle /></g>
                  {/snippet}
                </World>
              </g>
            </g>
          </g>
        </svg>
        <p class="flag" data-flag>
          <span class="t-data">{String(active + 1).padStart(2, '0')}</span>
          <b class="t-label">{flag.short}</b>
          <i class="t-micro" data-tone={flag.cost.tone}>{fill(flag.cost.short, fig)}</i>
          {#if flag.kill}<span class="kill t-micro"><Glyph name="octagon-alert" />Stop everything pauses this</span>{/if}
        </p>
      </div>
      <p class="legend t-caption"><span class="key paid"></span>costs AI credit <span class="key kill"></span>paused by Stop everything <span class="key you"></span>your decision</p>
    </div>
  {/if}
</div>

<style>
  .journey { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-8); }
  @media (width >= 1024px) { .journey { grid-template-columns: minmax(0, 5fr) minmax(0, 7fr); align-items: start; } }

  /* The steps. */
  .steps { display: grid; margin: 0; padding: 0; list-style: none; counter-reset: step; }
  .step { position: relative; display: grid; align-content: center; gap: var(--size-2); padding: var(--size-8) 0 var(--size-8) var(--size-5); border-left: 1px solid var(--border-subtle); }
  @media (width >= 1024px) { .step { min-height: 62vh; } .step:first-child { padding-top: 0; min-height: 44vh; align-content: start; } }
  .step::before { content: ""; position: absolute; left: -1px; top: var(--size-8); bottom: var(--size-8); width: 3px; background: var(--fg); scale: 1 0; transform-origin: top; }
  .step[data-active]::before { scale: 1 1; }
  .kicker { margin: 0; display: flex; gap: var(--size-2); align-items: baseline; color: var(--fg-muted); }
  .name { margin: 0; font-size: var(--text-display-hand); line-height: var(--text-display-hand-lh); letter-spacing: var(--tracking-display); font-weight: 500; text-wrap: balance; }
  .line { margin: 0; max-width: 40ch; font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); text-wrap: pretty; }
  .detail { margin: 0; max-width: 56ch; color: var(--fg-muted); text-wrap: pretty; }
  .tags { display: flex; flex-wrap: wrap; gap: var(--size-2); margin: var(--size-2) 0 0; padding: 0; list-style: none; }
  .tag { display: inline-flex; align-items: center; gap: 6px; height: 28px; padding: 0 var(--size-3); border: 1px solid var(--border); border-radius: var(--radius-pill); font-size: var(--text-secondary); line-height: var(--text-secondary-lh); }
  .tag[data-tone="free"] { color: var(--fg-muted); }
  .tag[data-tone="paid"] { border-color: var(--fg); background: var(--fg); color: var(--bg-app); }
  .tag[data-tone="kill"] { border-color: var(--border-danger); color: var(--fg-danger); border-style: dashed; }
  .tag[data-tone="you"] { border-color: var(--fg); }
  .tag[data-tone="where"] { padding: 0; border: 0; }
  .tag a { display: inline-flex; align-items: center; gap: 4px; height: 28px; padding: 0 var(--size-3); border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); color: var(--fg); text-decoration: none; cursor: pointer; }
  @media (hover: hover) { .tag a:hover { border-color: var(--fg); } }
  .words { display: flex; flex-wrap: wrap; gap: 2px var(--size-3); margin: var(--size-1) 0 0; color: var(--fg-muted); }
  .words .link { color: var(--fg); text-decoration: underline; text-decoration-color: var(--border); text-underline-offset: 3px; cursor: pointer; }

  /* The phone's step picture: its station, still, on a paper card with the Newsprint hard shadow. */
  .chip-art { aspect-ratio: 4 / 3; width: min(100%, 360px); margin: 0 0 var(--size-3); overflow: hidden; border: 1px solid var(--fg); border-radius: var(--radius-md); background: var(--bg-app); box-shadow: 6px 6px 0 var(--card-shadow); }

  /* The board: the workshop, sticky beside the steps. */
  .scene { position: sticky; top: calc(var(--layout-topbar) + var(--size-6)); display: grid; gap: var(--size-3); }
  .window { position: relative; aspect-ratio: 1 / 1; max-height: min(74vh, 640px); width: 100%; overflow: hidden; border: 1px solid var(--fg); border-radius: var(--radius-md); background: var(--bg-app); box-shadow: 8px 8px 0 var(--card-shadow); }
  .board { display: block; width: 100%; height: 100%; }
  .flag { position: absolute; left: var(--size-4); top: var(--size-4); display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-1) var(--size-2); max-width: calc(100% - var(--size-8)); margin: 0; padding: 6px var(--size-3); border: 1px solid var(--fg); border-radius: var(--radius-pill); background: var(--bg-app); }
  .flag b { font-weight: 500; }
  .flag i { font-style: normal; color: var(--fg-muted); }
  .flag i[data-tone="paid"] { color: var(--fg); }
  .flag .kill { display: inline-flex; align-items: center; gap: 4px; color: var(--fg-danger); }
  .legend { display: flex; flex-wrap: wrap; justify-content: center; align-items: center; gap: var(--size-1) var(--size-2); margin: 0; color: var(--fg-muted); }
  .key { display: inline-block; width: 12px; height: 12px; margin-left: var(--size-2); border-radius: 3px; }
  .key.paid { background: var(--fg); }
  .key.kill { border: 2px dashed var(--fg-danger); }
  .key.you { border: 3px double var(--fg); }

  @media (prefers-reduced-motion: no-preference) {
    .step::before { transition: scale 300ms var(--ease-studio); }
    .step:global([data-reveal="wait"]) { opacity: 0; }
    .step:global([data-reveal="in"]) { animation: guide-rise 600ms var(--ease-studio) both; }
    .step:global([data-reveal="in"]) .chip-art { animation: guide-lift 700ms 120ms var(--ease-spring) both; }
  }
  @keyframes -global-guide-lift { from { opacity: 0; translate: 0 16px; scale: 0.96; } }
  @media (width < 1024px) {
    .step { padding: var(--size-6) 0 var(--size-6) var(--size-4); }
    .name { font-size: var(--text-h1); line-height: var(--text-h1-lh); letter-spacing: var(--tracking-h1); }
    .line { font-size: var(--text-body); line-height: var(--text-body-lh); letter-spacing: 0; }
  }
</style>
