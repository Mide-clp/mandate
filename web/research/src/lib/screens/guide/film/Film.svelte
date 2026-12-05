<!--
  Film: "How it works" as a short animated film (operator direction, 11 Oct 2026: the Workbench isometric style, with
  Storybook close-ups for the human moments). One inline SVG stage (Stage.svelte) on which a camera pans and zooms
  across the workshop (kit/World.svelte), following one coin through seven chapters, about 80 seconds, and cuts in to a
  framed front-on close-up for the objection, the final review and your decision. Every moving part is a Web
  Animation built from one timeline (timeline.ts), all paused, seeked and played together, so scrubbing, chapter jumps
  and replays always show the same frame, and nothing is drawn while the film is paused. Stations the camera cannot
  see are not painted. Nothing is fetched: the whole film is the page's own SVG.
  Captions are always on, under the picture, in the console's type; the full transcript sits below. Player: play and
  pause, a scrubber with the chapter marks (Left and Right move 5 seconds, Home and End jump, Page Up and Page Down
  move by chapter), chapter pills that jump, replay at the end; Space plays or pauses while the player has focus. It
  plays on its own, silent, only once it is half in view, and pauses when it leaves the view or the tab is hidden.
  Under reduced motion (the system's or the console's own Motion setting) the film is replaced by a storyboard of the
  seven chapters (Board.svelte), drawn from the same stage at the same moments, with the same captions.
  Hooks: [data-component="Film"][data-mode="film"|"board"][data-state="playing"|"paused"|"ended"], [data-film-time],
  [data-transcript], [data-storyboard], [data-chapter={id}]; the screen element carries __film { frames, missing }
  and __seek(t) for tests and frame captures.
-->
<script lang="ts">
  import { useLive, fill } from '../live.svelte';
  const live = useLive();
  const fig = $derived(live.current.fig);
  import Glyph from '#lib/components/Glyph.svelte';
  import { motion } from '#lib/motion.svelte';
  import { chapters, LENGTH, chapterAt, beatAt, clock, type Chapter } from './script';
  import { TRACKS, VIEW } from './timeline';
  import { keyframes, sample, type Track } from './motion';
  import { ST, centre, type StationId } from '../kit/world';
  import Stage from './Stage.svelte';
  import Board from './Board.svelte';

  let box = $state<HTMLDivElement>();
  let root = $state<SVGSVGElement>();
  const mode = $derived(motion.reduced ? 'board' : 'film');

  let t = $state(0);
  let playing = $state(false);
  let inView = $state(false); // half in view: it may start on its own
  let shown = $state(false); // any of it in view: frames are worth drawing
  let userPaused = false;
  let ready = $state(false);
  const ended = $derived(t >= LENGTH);
  const chapter = $derived(chapterAt(t));
  const beat = $derived(beatAt(t));
  const status = $derived(ended ? 'ended' : playing ? 'playing' : 'paused');

  let anims: Animation[] = [];
  const stats = { frames: 0, missing: [] as string[] };
  const camC = TRACKS.find((x) => x.k === 'cam-c') as Track, camZ = TRACKS.find((x) => x.k === 'cam-z') as Track;
  let groups: Record<string, Element[]> = {};
  let culled: Record<string, boolean> = {};

  // Build every animation once the stage is drawn; tear them down when the film goes.
  $effect(() => {
    if (mode !== 'film' || !root) return;
    const svg = root;
    stats.missing = [];
    anims = TRACKS.flatMap((tr) => {
      const el = svg.querySelector(`[data-k="${tr.k}"]`);
      if (!el) { stats.missing.push(tr.k); return []; }
      const a = el.animate(keyframes(tr, LENGTH), { duration: LENGTH * 1000, fill: 'both' });
      a.pause();
      a.currentTime = t * 1000;
      return [a];
    });
    groups = {};
    for (const s of Object.keys(ST)) groups[s] = [...svg.querySelectorAll(`[data-cull="${s}"]`)];
    culled = {};
    cull(t);
    ready = true;
    if (box) Object.assign(box, { __film: stats, __seek: (to: number) => { userPaused = true; playing = false; seek(to); } });
    return () => { for (const a of anims) a.cancel(); anims = []; ready = false; playing = false; };
  });

  /** Hide the stations the camera cannot see at time s, so a frame paints only what is on screen. */
  function cull(s: number) {
    const c = sample(camC, s), z = sample(camZ, s).s ?? 1;
    const cx = -(c.x ?? 0), cy = -(c.y ?? 0), hw = VIEW.w / 2 / z + 320, hh = VIEW.h / 2 / z + 320;
    for (const id of Object.keys(groups) as StationId[]) {
      const [x, y] = centre(id);
      const off = Math.abs(x - cx) > hw || Math.abs(y - cy) > hh;
      if (culled[id] === off) continue;
      culled[id] = off;
      for (const el of groups[id]) (el as SVGElement).style.display = off ? 'none' : '';
    }
  }

  // Visible: half in view and the tab showing. Plays on its own when it becomes visible, unless you paused it.
  $effect(() => {
    if (mode !== 'film' || !box) return;
    const io = new IntersectionObserver(([e]) => { inView = e.intersectionRatio >= 0.5; shown = e.isIntersecting; }, { threshold: [0, 0.5, 1] });
    io.observe(box);
    const vis = () => { if (document.hidden) playing = false; else if (inView && !userPaused && !ended) playing = true; };
    document.addEventListener('visibilitychange', vis);
    return () => { io.disconnect(); document.removeEventListener('visibilitychange', vis); };
  });
  $effect(() => {
    if (!ready) return;
    if (!shown) playing = false;
    else if (inView && !userPaused && !ended && !document.hidden) playing = true;
  });

  // The clock: the animations run themselves; this only reads the time for the caption and the scrubber.
  $effect(() => {
    if (!playing || !ready) return;
    for (const a of anims) a.play();
    let raf = 0;
    const step = () => {
      const ms = Number(anims[0]?.currentTime ?? 0);
      t = Math.min(LENGTH, ms / 1000);
      stats.frames++;
      cull(t);
      if (t >= LENGTH) { playing = false; return; }
      raf = requestAnimationFrame(step);
    };
    raf = requestAnimationFrame(step);
    return () => {
      cancelAnimationFrame(raf);
      for (const a of anims) a.pause();
      const ms = Number(anims[0]?.currentTime ?? t * 1000);
      for (const a of anims) a.currentTime = ms;
      t = Math.min(LENGTH, ms / 1000);
    };
  });

  function seek(to: number) {
    t = Math.max(0, Math.min(LENGTH, to));
    for (const a of anims) a.currentTime = t * 1000;
    cull(t);
  }
  function toggle() {
    if (ended) { seek(0); userPaused = false; playing = shown; return; }
    playing = !playing && shown; userPaused = !playing;
  }
  function jump(c: Chapter) {
    const was = playing;
    playing = false;
    seek(c.start + 0.01);
    if ((was || !userPaused) && shown) playing = true;
  }
  function keys(e: KeyboardEvent) {
    const tgt = e.target as HTMLElement;
    if (e.key === ' ' && !tgt.closest('button, a, [role="slider"]')) { e.preventDefault(); toggle(); }
  }
  function scrubKey(e: KeyboardEvent) {
    const k: Record<string, number> = { ArrowLeft: t - 5, ArrowRight: t + 5, Home: 0, End: LENGTH, PageUp: chapter.start - 0.01, PageDown: chapter.end + 0.01 };
    if (e.key === ' ') { e.preventDefault(); toggle(); return; }
    if (!(e.key in k)) return;
    e.preventDefault();
    const was = playing; playing = false; seek(k[e.key]); if (was) playing = true;
  }
  let rail = $state<HTMLDivElement>();
  let dragging = false;
  function scrubAt(e: PointerEvent) { if (!rail) return; const r = rail.getBoundingClientRect(); seek(((e.clientX - r.left) / r.width) * LENGTH); }
</script>

<div class="film" id="the-film" data-component="Film" data-mode={mode} data-state={status}>
  {#if mode === 'film'}
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <div class="player" role="region" aria-label="Film: how Mandate works" onkeydown={keys}>
      <div class="screen" bind:this={box}>
        <div class="pic"><Stage onready={(s) => (root = s)} /></div>
        <button type="button" class="big" aria-label={ended ? 'Play again' : playing ? 'Pause the film' : 'Play the film'} onclick={toggle} data-film-toggle>
          <Glyph name={ended ? 'rotate-cw' : playing ? 'pause' : 'play'} size={20} />
        </button>
        <div class="cap">
          <p class="kick t-label"><span class="t-data">{String(chapter.n).padStart(2, '0')}</span> {chapter.title}</p>
          <p class="line" aria-live="off">{fill(beat.text, fig)}</p>
        </div>
      </div>
      <div class="bar">
        <button type="button" class="ctl" aria-label={ended ? 'Play again' : playing ? 'Pause' : 'Play'} onclick={toggle} data-film-play>
          <Glyph name={ended ? 'rotate-cw' : playing ? 'pause' : 'play'} />
        </button>
        <span class="time t-data" data-film-time data-mask>{clock(t)} / {clock(LENGTH)}</span>
        <div class="rail" bind:this={rail} role="slider" tabindex="0" aria-label="Film position" aria-valuemin={0} aria-valuemax={LENGTH} aria-valuenow={Math.round(t)}
          aria-valuetext={`${clock(t)} of ${clock(LENGTH)}, chapter ${chapter.n}: ${chapter.title}`} onkeydown={scrubKey}
          onpointerdown={(e) => { dragging = true; rail?.setPointerCapture(e.pointerId); scrubAt(e); }} onpointermove={(e) => { if (dragging) scrubAt(e); }} onpointerup={() => (dragging = false)}>
          <span class="track"><span class="done" style:scale={`${t / LENGTH} 1`}></span></span>
          {#each chapters as c (c.id)}<span class="mark" class:past={t >= c.start} style:left={`${(c.start / LENGTH) * 100}%`}></span>{/each}
          <span class="head" style:left={`${(t / LENGTH) * 100}%`}></span>
        </div>
      </div>
      <ol class="chapters">
        {#each chapters as c (c.id)}
          <li><button type="button" class="chap" aria-current={chapter.id === c.id ? 'step' : undefined} data-chapter={c.id} onclick={() => jump(c)}>
            <span class="t-data">{String(c.n).padStart(2, '0')}</span>{c.title}<span class="t-data at">{clock(c.start)}</span>
          </button></li>
        {/each}
      </ol>
    </div>
  {:else}
    <Board />
  {/if}

  <details class="transcript" data-transcript>
    <summary class="t-label">Read the film as text</summary>
    <ol>
      {#each chapters as c (c.id)}
        <li>
          <h3 class="t-body th"><span class="t-data">{clock(c.start)}</span> {c.n}. {c.title}</h3>
          {#each c.beats as b (b.at)}<p class="t-secondary">{fill(b.text, fig)}</p>{/each}
          <a class="link t-caption" href={`#term-${c.term}`}>What the words mean</a>
        </li>
      {/each}
    </ol>
  </details>
</div>

<style>
  .film { display: grid; gap: var(--size-4); }
  .player { display: grid; gap: var(--size-3); outline: none; }
  .screen { position: relative; display: grid; grid-template-rows: minmax(0, 1fr) auto; overflow: hidden; border: 1px solid var(--fg); border-radius: var(--radius-md); background: var(--bg-app); box-shadow: 8px 8px 0 var(--card-shadow); }
  .pic { position: relative; aspect-ratio: 16 / 9; max-height: 70vh; width: 100%; min-height: 260px; }
  .big { position: absolute; right: var(--size-4); top: var(--size-4); display: grid; place-items: center; width: 44px; height: 44px; border: 1px solid var(--fg); border-radius: var(--radius-pill); background: var(--bg-app); color: var(--fg); cursor: pointer; }
  .cap { display: grid; gap: 2px; min-height: 92px; align-content: start; padding: var(--size-3) var(--size-5) var(--size-4); background: var(--bg-app); border-top: 1px solid var(--fg); }
  .kick { margin: 0; display: flex; gap: var(--size-2); color: var(--fg-muted); }
  .line { margin: 0; max-width: 62ch; font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); text-wrap: balance; }
  .big:focus-visible, .ctl:focus-visible, .chap:focus-visible, .rail:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .bar { display: grid; grid-template-columns: auto auto minmax(0, 1fr); align-items: center; gap: var(--size-3); }
  .ctl { display: grid; place-items: center; width: 38px; height: 38px; border: 0; border-radius: var(--radius-pill); background: var(--fg); color: var(--bg-app); cursor: pointer; }
  .time { color: var(--fg-muted); }
  .rail { position: relative; height: 28px; cursor: pointer; touch-action: none; }
  .track { position: absolute; left: 0; right: 0; top: 13px; height: 2px; background: var(--border); }
  .done { position: absolute; inset: 0; background: var(--fg); transform-origin: left; }
  .mark { position: absolute; top: 8px; width: 2px; height: 12px; margin-left: -1px; background: var(--border); }
  .mark.past { background: var(--fg); }
  .head { position: absolute; top: 7px; width: 14px; height: 14px; margin-left: -7px; border: 2px solid var(--fg); border-radius: var(--radius-pill); background: var(--bg-app); }
  .chapters { display: flex; flex-wrap: wrap; gap: var(--size-2); margin: 0; padding: 0; list-style: none; }
  .chap { position: relative; display: inline-flex; align-items: center; gap: var(--size-2); height: 32px; padding: 0 var(--size-3); border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); background: var(--bg-app); color: var(--fg); font: inherit; font-size: var(--text-secondary); cursor: pointer; }
  .chap .at { color: var(--fg-muted); }
  .chap[aria-current="step"] { background: var(--fg); color: var(--bg-app); border-color: var(--fg); }
  .chap[aria-current="step"] .at { color: var(--bg-app); }
  @media (hover: hover) { .chap:hover { border-color: var(--fg); } .big:hover { scale: 1.06; } }
  .transcript { border-top: 1px solid var(--border-subtle); padding-top: var(--size-3); }
  .transcript summary { cursor: pointer; color: var(--fg-muted); }
  .transcript ol { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 300px), 1fr)); gap: var(--size-4) var(--size-6); margin: var(--size-4) 0 0; padding: 0; list-style: none; }
  .transcript li { display: grid; gap: var(--size-1); align-content: start; }
  .th { margin: 0; font-weight: 500; }
  .transcript p { margin: 0; }
  .transcript .link { color: var(--fg); justify-self: start; cursor: pointer; }
  @media (prefers-reduced-motion: no-preference) {
    .big { transition: scale 160ms var(--ease-enter); }
  }
  @media (width < 1024px) {
    .pic { aspect-ratio: 1 / 1; min-height: 0; }
    .line { font-size: var(--text-body); line-height: var(--text-body-lh); letter-spacing: 0; }
    .cap { min-height: 104px; padding: var(--size-3) var(--size-4); }
    .chap .at { display: none; }
  }
</style>
