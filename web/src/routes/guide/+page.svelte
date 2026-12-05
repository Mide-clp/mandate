<!-- S14 How it works, the slim Guide (
     prototype guide.html and guide.js; frames F37, F38, F87 to F89). One drawing with four
     tabs: The build (an empty sheet, then 10 parts one at a time), One Squads (8 stops, capsules on the paths, the
     note's second condition red from stop 5), How to use it (each label is its action and links to the real place)
     and The whole thing (assembled or taken apart, with the parts list). Then one line and one attribution line
     ending "All terms", which opens the glossary in the side panel (the bottom sheet on a phone); a #w-{term} link,
     ?terms=1 or the T key open it at that term. Desk and phone (numbered parts), day and night, reduced motion
     (the system setting or ?state=still). Live numbers from GET /api/guide, /api/mode and /api/record. -->
<script lang="ts">
  import { onMount, tick, untrack } from 'svelte';
  import { page } from '$app/state';
  import { afterNavigate } from '$app/navigation';
  import { app } from '$lib/state/app.svelte';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Stage from '$lib/ui/Stage.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import type { Tool } from '$lib/ui/Rail.svelte';
  import { helpSetup } from '$lib/helpFor';
  import { GLOSSARY_REPLACED } from '$lib/helpVoice';
  import { slugOf } from '@platform/ui/context/glossary.svelte';
  import { getGuide, type GuideFacts } from '$lib/activity';
  import { getRecord } from '$lib/record';
  import { engine, KIND, VIEWS, along, type St, type Tab, type ViewId, type Layers } from './drawing';
  import { words } from './words';
  import './guide.css';

  /* ---------- live facts ---------- */
  let g = $state<GuideFacts | null>(null);
  // How Mandate reads a coin, in five steps; the check hour is the build's own
  const READS = $derived([
    ['It gathers the facts', 'Price and trading, holders, the money in its pools, safety, social activity and the news. Each fact keeps its source and its time. What it cannot check, it lists.'],
    ['It writes a note', 'From those facts only: a call for the next 7 days against SOL or Bitcoin, the case for, and what would prove it wrong. Every claim cites a numbered fact.'],
    ['A second pass argues against it', 'It writes the case against and can lower how sure the note is.'],
    ['It checks every day', `Each condition is checked once a day${g ? ` from ${String(g.daily_check_hour).padStart(2, '0')}:00 UTC` : ''}. A condition breaks only after enough checks in a row outside its limit; each condition says how many.`],
    ['It shows the result', "The note's fingerprint goes to Solana when it is written. Seven days later the call is checked, right or wrong, on the Record."]
  ]);
  let recordLine = $state<string | null>(null);
  getGuide().then((x) => (g = x), () => (g = null));
  getRecord().then((x) => (recordLine = x.sentence), () => (recordLine = null));

  const own = $derived(!!app.me?.team);
  const W = $derived(
    words({
      g,
      teamId: app.me?.team?.id ?? null,
      own,
      teamName: app.me?.team?.name ?? null,
      record: recordLine
    })
  );
  const E = $derived(engine(W));
  const PARTS = $derived(W.parts);
  const BUILD = $derived(W.build);
  const STOPS = $derived(W.stops);

  /* ---------- state from the address ---------- */
  const q = page.url.searchParams;
  const TABS: Tab[] = ['build', 'life', 'use', 'whole'];
  const IDS = ['solana', 'squads', 'signers', 'cg', 'read', 'note', 'record', 'check', 'fix'];
  const layers0: Layers = { part: true, pipe: true, cap: true, lab: true };
  for (const l of (q.get('hide') ?? '').split(',')) if (l in layers0) layers0[l as keyof Layers] = false;
  const sel0 = q.get('detail') || q.get('sel');
  let st = $state<St>({
    tab: TABS.includes(q.get('tab') as Tab) ? (q.get('tab') as Tab) : 'build',
    step: q.get('step') != null ? Math.max(0, Math.min(10, +(q.get('step') ?? 0) || 0)) : 0,
    station: Math.max(1, Math.min(untrack(() => STOPS.length), +(q.get('station') || 1) || 1)),
    view: (q.get('view') as ViewId) in VIEWS ? (q.get('view') as ViewId) : 'iso',
    zoom: 1,
    cx: null,
    cy: null,
    exploded: q.get('explode') === '1',
    sel: sel0 && IDS.includes(sel0) ? sel0 : null,
    layers: layers0,
    anim: null
  });
  let playing = $state(false);
  let lmenu = $state(false);
  let terms = $state(false);
  let hit = $state<string | null>(null);
  // not drawn from: the build's newest part (cleared after its entrance), the stop just left, and the pan
  let anim: number | null = null;
  let prev: number | null = null;
  let pan: { x: number | null; y: number | null } = { x: null, y: null };

  let phone = $state(false);
  let reduced = $state(false);
  let fonts = $state(0); // labels are measured in the page's font, so the drawing is redrawn once it has loaded

  /* ---------- the words around the drawing ---------- */
  const CAP: Record<Tab, string> = {
    build: 'How Mandate works, built up one part at a time.',
    life: 'One Squads, from the address you paste to the fix your signers sign.',
    use: 'Where you meet each part, and the one thing you do there.',
    whole: 'Mandate reads, writes and checks. Only your signers can sign.'
  };
  const strip = $derived({ build: 'Built up part by part', life: 'One Squads, from paste to signature', use: 'Where you meet each part', whole: st.exploded ? 'Taken apart by kind' : 'The whole thing' }[st.tab]);
  const selPart = $derived(st.sel ? E.PBY[st.sel] : null);
  const note = $derived.by((): { b: string; t: string } | null => {
    if (st.tab === 'build') return { b: BUILD[st.step].name, t: BUILD[st.step].line };
    if (st.tab === 'life') return { b: `${st.station}. ${STOPS[st.station - 1].name}`, t: STOPS[st.station - 1].line };
    if (st.tab === 'use') return selPart ? { b: selPart.name, t: `On ${selPart.place}: ${selPart.act.toLowerCase()}.` } : { b: 'Each label is a thing you can do', t: 'Select one to see where.' };
    return st.exploded ? { b: 'Taken apart', t: "Mandate's parts lift off its ground. Yours and outside stay put." } : null;
  });
  const sheetLabel = $derived(
    { build: `Mandate being built, step ${st.step} of ${BUILD.length - 1}: ${BUILD[st.step].name}`, life: `One Squads, stop ${st.station} of ${STOPS.length}: ${STOPS[st.station - 1].name}`, use: 'Each part with the one thing you do there', whole: st.exploded ? 'Mandate taken apart' : 'Mandate, the whole thing' }[st.tab]
  );
  const svg = $derived.by(() => {
    void fonts;
    const s = { ...st, cx: null, cy: null, anim: untrack(() => anim) };
    return E.sheet(s, { phone, reduced, note: !!note, label: sheetLabel });
  });

  /* ---------- the stepper ---------- */
  const tlMax = $derived({ build: BUILD.length - 1, life: STOPS.length, use: PARTS.length, whole: 1 }[st.tab]);
  const tlMin = $derived(st.tab === 'life' || st.tab === 'use' ? 1 : 0);
  const tlVal = $derived({ build: st.step, life: st.station, use: selPart ? selPart.no : 1, whole: st.exploded ? 1 : 0 }[st.tab]);
  const tlName = (v: number) => ({ build: () => BUILD[v].name, life: () => STOPS[v - 1].name, use: () => PARTS[v - 1].name, whole: () => (v ? 'Taken apart' : 'Together') })[st.tab]();
  const tlCount = (v: number) => ({ build: v ? `Step ${v} of ${BUILD.length - 1}` : 'Empty sheet', life: `Stop ${v} of ${STOPS.length}`, use: `Part ${v} of ${PARTS.length}`, whole: v ? 'Apart' : 'Together' })[st.tab];
  let scW = $state(300);
  const scX = (i: number) => 8 + ((i - tlMin) / Math.max(1, tlMax - tlMin)) * (Math.max(120, scW) - 16);
  const scTicks = $derived(Array.from({ length: tlMax - tlMin + 1 }, (_, i) => tlMin + i));

  let animTimer: ReturnType<typeof setTimeout> | undefined;
  function setVal(v: number) {
    v = Math.max(tlMin, Math.min(tlMax, v));
    if (st.tab === 'build') {
      anim = v === st.step + 1 ? v : null;
      clearTimeout(animTimer);
      if (anim != null) { const a = anim; animTimer = setTimeout(() => { if (anim === a) anim = null; }, 1000); }
      st.step = v;
    } else if (st.tab === 'life') { prev = st.station; st.station = v; }
    else if (st.tab === 'use') st.sel = PARTS[v - 1].id;
    else st.exploded = !!v;
  }
  let playTimer: ReturnType<typeof setInterval> | undefined;
  function stopPlay() { if (playing) { playing = false; clearInterval(playTimer); } }
  function togglePlay() {
    if (playing) return stopPlay();
    if (tlVal >= tlMax) { setVal(tlMin); anim = null; prev = null; }
    playing = true;
    playTimer = setInterval(() => { if (tlVal >= tlMax) return stopPlay(); setVal(tlVal + 1); }, reduced ? 1800 : 1600);
  }
  function stepBy(d: number) { stopPlay(); setVal(tlVal + d); }
  function zoom(z: 'in' | 'out' | 'fit') {
    if (z === 'fit') st.zoom = 1;
    else st.zoom = Math.max(1, Math.min(4, z === 'in' ? st.zoom * 1.5 : st.zoom / 1.5));
    if (st.zoom < 1.05) { st.zoom = 1; pan = { x: null, y: null }; }
    applyVb();
  }
  function setTab(id: string) {
    stopPlay();
    st.zoom = 1; pan = { x: null, y: null }; anim = null; prev = null;
    st.sel = null;
    st.tab = id as Tab;
  }
  function pick(id: string) {
    terms = false;
    st.sel = st.sel === id && st.tab !== 'use' ? null : id;
  }

  /* ---------- the drawing's viewport: pan when zoomed, the stop's capsule moving on ---------- */
  let vp: HTMLDivElement | undefined = $state();
  const svgEl = () => vp?.querySelector<SVGSVGElement>('svg.sheet-svg') ?? null;
  const curVb = () => E.vb({ ...st, cx: pan.x, cy: pan.y });
  function applyVb() { svgEl()?.setAttribute('viewBox', curVb().join(' ')); }
  $effect(() => {
    void svg;
    tick().then(() => {
      applyVb();
      moveCapsule();
    });
  });
  function moveCapsule() {
    const el = vp?.querySelector<SVGGElement>('#lcap .capsule');
    const was = prev;
    prev = null;
    if (!el || st.tab !== 'life' || was == null || st.station !== was + 1 || reduced) return;
    const pts = E.route(st, st.station);
    if (!pts) return;
    const end = pts[pts.length - 1], dur = Math.min(1400, Math.max(600, E.plen(pts) * 4)), t0 = performance.now();
    const step = (now: number) => {
      const t = Math.min(1, (now - t0) / dur), e = 1 - Math.pow(1 - t, 3), p = along(pts, e);
      el.setAttribute('transform', `translate(${p[0].toFixed(1)} ${p[1].toFixed(1)})`);
      if (t < 1 && el.isConnected) requestAnimationFrame(step);
      else el.setAttribute('transform', `translate(${end[0].toFixed(1)} ${end[1].toFixed(1)})`);
    };
    el.setAttribute('transform', `translate(${pts[0][0].toFixed(1)} ${pts[0][1].toFixed(1)})`);
    requestAnimationFrame(step);
  }
  let drag: { x: number; y: number; vb: number[] } | null = null;
  let moved = false;
  function down(e: PointerEvent) { drag = { x: e.clientX, y: e.clientY, vb: curVb() }; moved = false; }
  function move(e: PointerEvent) {
    if (!drag || st.zoom <= 1 || !vp) return;
    const r = vp.getBoundingClientRect(), k = drag.vb[2] / r.width, dx = (e.clientX - drag.x) * k, dy = (e.clientY - drag.y) * k;
    if (Math.abs(dx) + Math.abs(dy) > 2) { moved = true; vp.classList.add('drag'); }
    pan = { x: drag.vb[0] + drag.vb[2] / 2 - dx, y: drag.vb[1] + drag.vb[3] / 2 - dy };
    applyVb();
  }
  function up() { drag = null; vp?.classList.remove('drag'); setTimeout(() => (moved = false), 0); }
  function vpKey(e: KeyboardEvent) {
    const t = (e.target as Element).closest('[data-p]');
    if (t && (e.key === 'Enter' || e.key === ' ')) { pick(t.getAttribute('data-p')!); e.preventDefault(); e.stopPropagation(); return; }
    const d = ({ ArrowLeft: [-24, 0], ArrowRight: [24, 0], ArrowUp: [0, -24], ArrowDown: [0, 24] } as Record<string, number[]>)[e.key];
    if (!d || st.zoom <= 1) return;
    const vb = curVb();
    pan = { x: vb[0] + vb[2] / 2 + d[0], y: vb[1] + vb[3] / 2 + d[1] };
    applyVb();
    e.preventDefault();
    e.stopPropagation();
  }
  function vpClick(e: MouseEvent) {
    if (moved) return;
    const t = (e.target as Element).closest('[data-p]');
    if (t) pick(t.getAttribute('data-p')!);
  }
  let sc: HTMLDivElement | undefined = $state();
  let scDrag = false;
  function scFrom(e: PointerEvent) {
    if (!sc) return;
    const r = sc.getBoundingClientRect(), v = Math.round(tlMin + ((e.clientX - r.left - 8) / (r.width - 16)) * (tlMax - tlMin));
    if (v !== tlVal) { setVal(v); anim = null; }
  }
  function scKey(e: KeyboardEvent) {
    const m = ({ ArrowLeft: -1, ArrowDown: -1, ArrowRight: 1, ArrowUp: 1 } as Record<string, number>)[e.key];
    if (m) { stepBy(m); e.preventDefault(); e.stopPropagation(); }
  }

  /* ---------- All terms ---------- */
  const glossary = helpSetup().glossary;
  // a help mark still names some terms by their designer's names ("Signing setup"): those land on the renamed entry
  const oldSlugs = new Map<string, string[]>();
  for (const [old, r] of Object.entries(GLOSSARY_REPLACED)) {
    if (r && slugOf(r.term) !== slugOf(old)) oldSlugs.set(r.term, [...(oldSlugs.get(r.term) ?? []), slugOf(old)]);
  }
  let opener: HTMLElement | null = null;
  async function openTerms(id?: string) {
    if (!terms) opener = document.activeElement instanceof HTMLElement && document.activeElement !== document.body ? document.activeElement : null;
    const y = scrollY;
    st.sel = null;
    terms = true;
    await tick();
    await tick();
    const a = id ? document.getElementById(id) : null;
    const dt = (a?.closest('dt') ?? a) as HTMLElement | null;
    hit = dt?.id ?? null;
    const target = dt ?? document.querySelector<HTMLElement>('#panel .words');
    target?.focus({ preventScroll: true });
    // scroll the panel, not the page, so the term sits a third of the way down
    const body = dt?.closest<HTMLElement>('.panel-body');
    if (dt && body) body.scrollTop = Math.max(0, dt.getBoundingClientRect().top - body.getBoundingClientRect().top + body.scrollTop - body.clientHeight / 3);
    // the page stays where it was: a #w- link would otherwise scroll it to the term
    scrollTo({ top: y });
    requestAnimationFrame(() => scrollTo({ top: y }));
  }
  function closeTerms() {
    terms = false;
    hit = null;
    const o = opener;
    opener = null;
    tick().then(() => (o?.isConnected ? o : document.querySelector<HTMLElement>('[data-terms]'))?.focus());
  }
  const fromHash = (h: string) => { if (/^#w-/.test(h)) openTerms(decodeURIComponent(h.slice(1))); };

  /* ---------- keys and tools ---------- */
  const tools = $derived<Tool[]>([
    { id: 'layers', label: 'Layers', key: 'L', icon: 'layers', pressed: lmenu, onclick: () => { lmenu = !lmenu; tick().then(() => document.querySelector<HTMLElement>('.gws .lmenu .ly')?.focus()); } },
    { id: 'x', label: st.exploded && st.tab === 'whole' ? 'Put it back together' : 'Take it apart', key: 'X', icon: 'roll', pressed: st.tab === 'whole' && st.exploded, onclick: () => { if (st.tab !== 'whole') { setTab('whole'); st.exploded = true; return; } st.exploded = !st.exploded; } }
  ]);
  function onkey(e: KeyboardEvent): boolean {
    const k = e.key, t = e.target as Element;
    if (k === 'Escape') {
      if (lmenu) lmenu = false;
      else if (terms) closeTerms();
      else if (st.sel) st.sel = null;
      else return false;
      return true;
    }
    if (t.closest('#panel') && k !== 't' && k !== 'T') return false;
    if (k === ' ') { if (t.closest('button, a, [role="button"], [role="slider"]')) return false; togglePlay(); return true; }
    if (k === '[' || k === ']') { stepBy(k === ']' ? 1 : -1); return true; }
    if (k === '+' || k === '=') { zoom('in'); return true; }
    if (k === '-' || k === '_') { zoom('out'); return true; }
    if (k === '0') { zoom('fit'); return true; }
    if (k === 'v' || k === 'V') { const vs = Object.keys(VIEWS) as ViewId[]; st.view = vs[(vs.indexOf(st.view) + 1) % vs.length]; return true; }
    if (k === 't' || k === 'T') { if (terms) closeTerms(); else openTerms(); return true; }
    if (k === 'j' || k === 'k') {
      const i = st.sel ? IDS.indexOf(st.sel) : -1;
      st.sel = IDS[i < 0 ? (k === 'j' ? 0 : IDS.length - 1) : Math.max(0, Math.min(IDS.length - 1, i + (k === 'j' ? 1 : -1)))];
      terms = false;
      return true;
    }
    return false;
  }

  /* ---------- the panel: a part's card, the stop or step, the use list, the parts list, or All terms ---------- */
  const panelPart = $derived(
    selPart ?? (st.tab === 'life' ? E.PBY[STOPS[st.station - 1].p] : st.tab === 'build' && E.PBY[BUILD[st.step].parts[0]] ? E.PBY[BUILD[st.step].parts[0]] : null)
  );
  const panelTitle = $derived(
    terms ? 'All terms' : selPart ? KIND[selPart.kind] : st.tab === 'life' ? `Stop ${st.station} of ${STOPS.length}` : panelPart ? `Step ${st.step} of ${BUILD.length - 1}` : st.tab === 'use' ? 'How to use it' : st.tab === 'whole' ? 'Parts list' : 'How it works'
  );
  const panelKey = $derived(terms ? 'terms' : st.sel ? 'p-' + st.sel : null);
  const inside = $derived(PARTS.filter((p) => p.layer !== 'out').length);

  const mqPhone = typeof matchMedia !== 'undefined' ? matchMedia('(max-width: 1023px)') : null;
  const mqMotion = typeof matchMedia !== 'undefined' ? matchMedia('(prefers-reduced-motion: reduce)') : null;
  onMount(() => {
    const root = document.documentElement;
    const still = q.get('state') === 'still' && !root.classList.contains('rm');
    if (still) root.classList.add('rm');
    const sync = () => {
      phone = !!mqPhone?.matches;
      reduced = root.classList.contains('rm') || !!mqMotion?.matches;
    };
    sync();
    mqPhone?.addEventListener('change', sync);
    mqMotion?.addEventListener('change', sync);
    const onHash = () => fromHash(location.hash);
    addEventListener('hashchange', onHash);
    const outside = (e: PointerEvent) => { if (lmenu && !(e.target as Element).closest('.lmenu')) lmenu = false; };
    document.addEventListener('pointerdown', outside);
    if (/^#w-/.test(location.hash)) fromHash(location.hash);
    else if (q.get('terms') === '1') openTerms();
    if (q.get('play') === '1') { setVal(tlMin); anim = null; prev = null; togglePlay(); }
    if (document.fonts) document.fonts.ready.then(() => fonts++);
    return () => {
      if (still) root.classList.remove('rm');
      mqPhone?.removeEventListener('change', sync);
      mqMotion?.removeEventListener('change', sync);
      removeEventListener('hashchange', onHash);
      document.removeEventListener('pointerdown', outside);
      stopPlay();
      clearTimeout(animTimer);
    };
  });
  // a help mark's term link followed from this page
  afterNavigate((n) => { if (n.type !== 'enter' && n.to?.url.pathname === '/guide') fromHash(n.to.url.hash); });
</script>

<PublicFrame title="How it works · Mandate">
  <Screen title="How it works" verdict={CAP[st.tab]} {panelTitle} {panelKey} onclose={terms ? closeTerms : st.sel ? () => (st.sel = null) : undefined}>
    <section class="sheet gd-coin" aria-label="How Mandate reads a coin">
      <div class="bar"><span>How Mandate reads a coin</span><a class="link" href="/">Look up a coin</a></div>
      <ol>
        {#each READS as [a, b], i (a)}<li><b class="k">{i + 1}</b><span><b>{a}.</b> {b}</span></li>{/each}
      </ol>
    </section>
    <h2 class="gd-h2">For a team's Squads, drawn part by part</h2>
    <Stage tabs={[{ id: 'build', label: '1. The build' }, { id: 'life', label: '2. One Squads' }, { id: 'use', label: '3. How to use it' }, { id: 'whole', label: '4. The whole thing' }]} tab={st.tab} ontab={setTab} {tools} {onkey} foot="" label="How it works">
      <div class="gws">
        {#if lmenu}
          <div class="lmenu" role="group" aria-label="Layers">
            <div class="lh">Layers</div>
            {#each [['part', 'Parts'], ['pipe', 'Paths'], ['cap', 'The journey'], ['lab', 'Labels']] as [id, nm] (id)}
              {@const on = st.layers[id as keyof Layers]}
              <button class="ly" role="checkbox" aria-checked={on} onclick={(e) => { e.stopPropagation(); st.layers[id as keyof Layers] = !on; }}><span class="bx">{#if on}<Icon name="check" />{/if}</span><span>{nm}</span></button>
            {/each}
          </div>
        {/if}
        <div class="ws-strip">
          <span class="st">{strip}</span>
          <div class="grp">
            <div class="seg" role="group" aria-label="View">
              {#each Object.entries(VIEWS) as [id, v] (id)}<button aria-pressed={st.view === id} onclick={() => (st.view = id as ViewId)}>{v.name}</button>{/each}
            </div>
            <button class="zb" aria-label="Zoom out" disabled={st.zoom <= 1} onclick={() => zoom('out')}><Icon name="minus" /></button>
            <span class="zp">{Math.round(st.zoom * 100)}%</span>
            <button class="zb" aria-label="Zoom in" disabled={st.zoom >= 4} onclick={() => zoom('in')}><Icon name="plus" /></button>
            <button class="zb" aria-label="Fit" onclick={() => zoom('fit')}><Icon name="fit" /></button>
          </div>
        </div>
        <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions, a11y_click_events_have_key_events -->
        <div class="vp" bind:this={vp} tabindex="0" role="group" aria-label="The drawing. Drag or use the arrow keys to move it when zoomed." onpointerdown={down} onpointermove={move} onpointerup={up} onpointerleave={up} onkeydown={vpKey} onclick={vpClick}>
          {@html svg}
          {#if st.tab === 'build' && st.step === 0 && !playing}<button class="btn lg buildgo" onclick={(e) => { e.stopPropagation(); togglePlay(); }}><Icon name="play" />Build Mandate, part by part</button>{/if}
        </div>
        {#if note}<p class="note" aria-live="polite"><b>{note.b}</b> {note.t}</p>{/if}
        <div class="tl">
          <div class="tl-tr" role="group" aria-label="Steps">
            <button class="tlb" aria-label="Back one" onclick={() => stepBy(-1)}><Icon name="left" /></button>
            <button class="tlb play" aria-pressed={playing} aria-label={playing ? 'Pause' : 'Play'} onclick={togglePlay}><Icon name={playing ? 'pause' : 'play'} /></button>
            <button class="tlb" aria-label="On one" onclick={() => stepBy(1)}><Icon name="right" /></button>
          </div>
          <div class="tl-lab"><span class="cnt">{tlCount(tlVal)}</span><b>{tlName(tlVal)}</b></div>
          <div class="tl-sc" bind:this={sc} bind:clientWidth={scW} role="slider" tabindex="0" aria-label="Steps" aria-valuemin={tlMin} aria-valuemax={tlMax} aria-valuenow={tlVal} aria-valuetext={tlCount(tlVal) + ', ' + tlName(tlVal)}
            onpointerdown={(e) => { stopPlay(); sc?.setPointerCapture(e.pointerId); scDrag = true; scFrom(e); }} onpointermove={(e) => scDrag && scFrom(e)} onpointerup={() => (scDrag = false)} onkeydown={scKey}>
            <svg viewBox="0 0 {Math.max(120, scW)} 44" width={Math.max(120, scW)} height="44" aria-hidden="true">
              <rect x="8" y="14" width={Math.max(120, scW) - 16} height="4" rx="2" class="f-deep" />
              <rect x="8" y="14" width={Math.max(0, scX(tlVal) - 8)} height="4" rx="2" class="f-acc" />
              {#each scTicks as i (i)}
                <circle cx={scX(i)} cy="16" r="3" class={i <= tlVal ? 'f-acc' : 'f-deep'} />
                {#if tlMax - tlMin <= 12 && tlMax - tlMin > 1}<text x={scX(i)} y="38" text-anchor="middle">{i}</text>{/if}
              {/each}
              <circle cx={scX(tlVal)} cy="16" r="8" class="f-acc" /><circle cx={scX(tlVal)} cy="16" r="3" class="f-sheet" />
            </svg>
          </div>
        </div>
        {#if phone}
          {@const shown = st.tab === 'build' ? PARTS.filter((p) => E.buildOf(p.id) <= st.step) : PARTS}
          {#if shown.length}
            <ol class="plist">
              {#each shown as p (p.id)}<li><button aria-pressed={st.sel === p.id} onclick={() => pick(p.id)}><i>{p.no}</i>{st.tab === 'use' ? p.act : p.name}</button></li>{/each}
            </ol>
          {/if}
        {/if}
      </div>
    </Stage>

    <div class="gd-end">
      <p class="never"><Icon name="shield" /><span><b>Mandate never signs, approves or moves money.</b> Only your signers can, in Squads.</span></p>
      <p class="src">Balances and signers from Solana · Prices, pools and holders from CoinGecko · Data by <a href="https://www.coingecko.com/en/api" rel="noopener noreferrer" target="_blank">CoinGecko API</a> · Times are UTC · <button class="link" data-terms aria-expanded={terms} onclick={() => (terms ? closeTerms() : openTerms())}>All terms</button></p>
    </div>

    {#snippet panel()}
      <div class="gpanel">
        {#if terms}
          <dl class="words" tabindex="-1">
            {#each glossary as t (t.term)}
              <dt id="w-{slugOf(t.term)}" tabindex="-1" class:w-hit={hit === 'w-' + slugOf(t.term)}>{#each oldSlugs.get(t.term) ?? [] as o (o)}<span id="w-{o}"></span>{/each}{t.term}</dt>
              <dd class:w-hit={hit === 'w-' + slugOf(t.term)}>{t.def}</dd>
            {/each}
          </dl>
        {:else if panelPart}
          {@const p = panelPart}
          <div class="pt-h"><span class="pt-no k-{p.kind}" aria-hidden="true">{p.no}</span><div><h2 class="pt-name">{p.name}</h2><div class="faint sm">{KIND[p.kind]}</div></div></div>
          <p class="say">{p.means}</p>
          {#if p.live}<div class="live"><div class="lab">Now</div><p>{p.live}</p></div>{/if}
          <div class="where"><div class="faint sm">Where you meet it</div><a class="btn sm" href={p.href}>{p.act}<Icon name="right" /></a><span class="faint sm">on {p.place}</span></div>
        {:else if st.tab === 'use'}
          <p class="say">Each part, where you meet it, and the one thing you do there.</p>
          <ol class="uses">
            {#each PARTS as p (p.id)}
              <li><button class="ub" onclick={() => pick(p.id)}><i class="k-{p.kind}">{p.no}</i><span><b>{p.name}</b><span class="faint">{p.place}</span></span></button><a class="btn sm alt" href={p.href}>{p.act}</a></li>
            {/each}
          </ol>
        {:else if st.tab === 'whole'}
          <p class="say">{PARTS.length} parts. Mandate is the {inside} inside its line; the rest are yours or public.</p>
          <table class="tbl bom">
            <thead><tr><th>Part</th><th>Kind</th></tr></thead>
            <tbody>
              {#each PARTS as p (p.id)}<tr tabindex="0" onclick={() => pick(p.id)} onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && (pick(p.id), e.preventDefault())}><td><b>{p.name}</b></td><td class="muted">{KIND[p.kind]}</td></tr>{/each}
            </tbody>
          </table>
        {:else}
          <p class="say">Step on to build Mandate, one part at a time. Then follow one Squads through it.</p>
        {/if}
      </div>
    {/snippet}
  </Screen>
</PublicFrame>
