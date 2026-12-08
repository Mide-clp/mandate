/**
 * The specimen engine: a medallion for each find, with its evidence in orbit as a constellation.
 * Rig for each find: pivot (slide, scale, idle sway) > spin (the quaternion of the operator) > holder (scale 1 / 1.72)
 * > medal (lathe rim and two face discs) + orbit (dashed ring and one icosahedron for each claim).
 * camera.setViewOffset sets the framing, so the medal is at (fx, fy) of the box with no distortion.
 * Drag turns about world X and Y with inertia (decay exp(-4.5 dt)).
 * Zoom: 0.55 to 3.4, eased at rate 6. Reset slerps home at rate 6.
 * Idle sway eases in over 1.5 s after 1.8 s with no input.
 * A switch of finds takes 780 ms, follows the direction, and has a back-overshoot on the incoming medal.
 * The loop runs only while the box is on screen and the tab is visible.
 * With reduced motion, or on a renderer too slow for a smooth idle (30 frames over 24 ms), it draws only during motion.
 * One engine serves the two views: the case stage of Home (components/Specimen.svelte) and the stage of the Subject
 * page (screens/detail/Specimen.svelte, through stage.ts). The Look option holds what is different between them.
 * The caller gives three (the component imports it dynamically). Thus this file has only types from three.
 */
import type * as T from 'three';
import { paintFace, hueOf, tokenRgb, type FaceSubject } from './face';

type Three = typeof import('three');
export type EngineNode = { id: number; weight: number; stance: 'for' | 'against' | 'neutral' };
/** hue: the tint of the metal, 0 to 360 (default: from the name). */
export type EngineSubject = FaceSubject & { id: string; hue?: number };
/** onhover gets the node below the pointer and the position of the pointer in the box (null when it leaves a node). */
export type EngineHooks = { onhover: (id: number | null, at: { x: number; y: number } | null) => void; onswitch: (on: boolean) => void; ongrab: (on: boolean) => void; onpoke: () => void };
/**
 * What is different between the views.
 * home: the rest turn [x, y] in radians. tint: the [saturation, lightness] of the metal.
 * stances: the colour token for each stance. line: the token of the orbit ring (null: a fixed grey for each edition).
 * faceSize: the face canvas in px.
 * place: the centre of the medal and the px for each unit radius, for a box of W by H (default: the framing from setFraming).
 */
export type Look = {
  home?: [number, number]; tint?: [number, number]; stances?: Record<EngineNode['stance'], string>; line?: string | null; faceSize?: number;
  place?: (W: number, H: number) => { x: number; y: number; px: number };
};
export type Engine = {
  setSubject: (s: EngineSubject, nodes: EngineNode[], dir: number) => void;
  setHot: (id: number | null) => void;
  setFraming: (fx: number, fy: number, scale: number) => void;
  setReduced: (on: boolean) => void;
  reset: () => void;
  zoomBy: (f: number) => void;
  /** Turns the medal about the vertical axis by r radians, eased. */
  turn: (r: number) => void;
  /** Reads the box and the placement again. Call it when the covered inset changes. */
  measure: () => void;
  nodeAt: (id: number) => { x: number; y: number } | null;
  frames: number[];
  destroy: () => void;
};

const FOV = 26, ZMIN = 0.55, ZMAX = 3.4, CACHE = 6;
const outBack = (t: number) => 1 + 2.2 * Math.pow(t - 1, 3) + 1.2 * Math.pow(t - 1, 2);
const cubicIn = (t: number) => t * t * t;
const cubicOut = (t: number) => 1 - Math.pow(1 - t, 3);
const clamp = (v: number, a: number, b: number) => Math.min(b, Math.max(a, v));

type Rig = { id: string; pivot: T.Group; spin: T.Group; holder: T.Group; medal: T.Group; orbit: T.Group | null; nodes: T.Mesh[]; sig: string; lineMat: T.LineDashedMaterial | null; used: number };

export function createEngine(THREE: Three, RoomEnvironment: new () => T.Scene, canvas: HTMLCanvasElement, box: HTMLElement, tip: HTMLElement | null, hooks: EngineHooks, opts: { reduced: boolean; soft?: boolean; look?: Look }): Engine {
  let reduced = opts.reduced;
  const look = opts.look ?? {};
  const stanceTok = look.stances ?? { for: '--fg', against: '--fg-danger', neutral: '--fg-muted' };
  // A software rasteriser gets the light rig: standard materials, no antialias, pixel ratio 1 and 30 frames a second.
  const soft = !!opts.soft;
  const renderer = new THREE.WebGLRenderer({ canvas, alpha: true, antialias: !soft, powerPreference: 'low-power' });
  renderer.setPixelRatio(soft ? 1 : Math.min(window.devicePixelRatio || 1, 2));
  renderer.outputColorSpace = THREE.SRGBColorSpace;
  renderer.toneMapping = THREE.NeutralToneMapping;
  renderer.toneMappingExposure = 1.05;
  const scene = new THREE.Scene();
  // On a GPU, use the room light of the studio. A software rasteriser skips the environment, because PMREM takes
  // seconds there. It lights the metal with a sky and ground fill.
  const pmrem = soft ? null : new THREE.PMREMGenerator(renderer);
  let envRT: T.WebGLRenderTarget | null = null;
  if (pmrem) {
    const room = new RoomEnvironment();
    envRT = pmrem.fromScene(room, 0.04);
    room.traverse((o) => { const m = o as T.Mesh; m.geometry?.dispose(); (Array.isArray(m.material) ? m.material : m.material ? [m.material] : []).forEach((x) => x.dispose()); });
  }
  if (envRT) { scene.environment = envRT.texture; scene.environmentIntensity = 0.95; }
  else scene.add(new THREE.HemisphereLight(0xffffff, 0x8a8478, 1.6));
  const camera = new THREE.PerspectiveCamera(FOV, 1, 0.1, 100);
  const key = new THREE.DirectionalLight(0xfff4e2, 1.6); key.position.set(2.5, 4, 5); scene.add(key);
  const rim = new THREE.DirectionalLight(0xbfd8ff, 0.5); rim.position.set(-4, 2, -3); scene.add(rim);
  const aniso = Math.min(8, renderer.capabilities.getMaxAnisotropy());
  /** Physical metal on a GPU. On a software rasteriser, the same look without clearcoat, because clearcoat needs a second light pass. */
  const metal = (p: T.MeshPhysicalMaterialParameters): T.MeshStandardMaterial => {
    if (!soft) return new THREE.MeshPhysicalMaterial(p);
    const { clearcoat: _c, clearcoatRoughness: _r, ...rest } = p;
    return new THREE.MeshStandardMaterial({ ...rest, metalness: Math.min(0.4, rest.metalness ?? 0) });
  };

  const stripes = (() => {
    const c = document.createElement('canvas'); c.width = 512; c.height = 8;
    const g = c.getContext('2d')!;
    for (let x = 0; x < 512; x += 4) { g.fillStyle = x % 8 ? '#fff' : '#555'; g.fillRect(x, 0, 4, 8); }
    const t = new THREE.CanvasTexture(c); t.wrapS = THREE.RepeatWrapping; return t;
  })();
  const nodeGeo = new THREE.IcosahedronGeometry(1, 2);
  const ringGeo = new THREE.BufferGeometry().setFromPoints(new THREE.EllipseCurve(0, 0, 1.55, 1.55).getPoints(160).map((p) => new THREE.Vector3(p.x, 0, p.y)));
  const [hx, hy] = look.home ?? [0.14, 0.42];
  const HOME = new THREE.Quaternion().setFromEuler(new THREE.Euler(hx, hy, 0, 'YXZ'));
  const Y = new THREE.Vector3(0, 1, 0), X = new THREE.Vector3(1, 0, 0), q = new THREE.Quaternion(), v3 = new THREE.Vector3();

  /* Theme: the stance tokens (ink, danger and muted by default). Thus nodes agree with the evidence dots in the two editions. */
  const stance = { for: new THREE.Color(), against: new THREE.Color(), neutral: new THREE.Color() };
  let dusk = false;
  const readTheme = () => {
    dusk = document.documentElement.dataset.theme === 'night';
    const set = (c: T.Color, tok: string) => { const [r, g, b] = tokenRgb(tok); c.setRGB(r, g, b, THREE.SRGBColorSpace); };
    set(stance.for, stanceTok.for); set(stance.against, stanceTok.against); set(stance.neutral, stanceTok.neutral);
    rigs.forEach((r) => { r.nodes.forEach((n) => { const m = n.material as T.MeshStandardMaterial; m.color.copy(stance[n.userData.stance as EngineNode['stance']]); m.emissive.copy(m.color); }); if (r.lineMat) setLine(r.lineMat.color); });
  };
  const setLine = (c: T.Color) => { if (look.line) { const [r, g, b] = tokenRgb(look.line); c.setRGB(r, g, b, THREE.SRGBColorSpace); } else c.setHex(dusk ? 0x6c7080 : 0x9a9a92); };
  const themeObs = new MutationObserver(() => { readTheme(); wake(); });
  themeObs.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });

  function makeMedal(s: EngineSubject): T.Group {
    const [ts, tl] = look.tint ?? [0.34, 0.6];
    const tint = new THREE.Color().setHSL((s.hue ?? hueOf(s.name)) / 360, ts, tl);
    const g = new THREE.Group();
    const prof = [[0, 0.06], [0.7, 0.055], [0.74, 0.075], [0.8, 0.088], [0.95, 0.088], [0.985, 0.072], [1, 0.05], [1, -0.05], [0.985, -0.072], [0.95, -0.088], [0.8, -0.088], [0.74, -0.075], [0.7, -0.055], [0, -0.06]].map(([x, y]) => new THREE.Vector2(x, y));
    g.add(new THREE.Mesh(new THREE.LatheGeometry(prof, soft ? 64 : 120), metal({ color: tint, metalness: 1, roughness: 0.32, bumpMap: stripes, bumpScale: 0.9, clearcoat: 0.25 })));
    for (const side of ['front', 'back'] as const) {
      const face = paintFace(s, side, look.faceSize);
      const tex = new THREE.CanvasTexture(face); tex.colorSpace = THREE.SRGBColorSpace; tex.anisotropy = aniso;
      const bump = new THREE.CanvasTexture(face); bump.anisotropy = aniso;
      const m = new THREE.Mesh(new THREE.CircleGeometry(0.7, soft ? 48 : 96), metal({ color: tint, map: tex, bumpMap: bump, bumpScale: 3, metalness: 1, roughness: 0.36, clearcoat: 0.35, clearcoatRoughness: 0.4 }));
      m.rotation.x = side === 'front' ? -Math.PI / 2 : Math.PI / 2;
      m.position.y = side === 'front' ? 0.0605 : -0.0605;
      if (side === 'back') m.rotation.z = Math.PI;
      g.add(m);
    }
    g.rotation.x = Math.PI / 2; // Face toward the camera.
    return g;
  }

  function makeOrbit(rig: Rig, nodes: EngineNode[]) {
    if (rig.orbit) { rig.holder.remove(rig.orbit); disposeTree(rig.orbit); }
    const g = new THREE.Group();
    const lineMat = new THREE.LineDashedMaterial({ transparent: true, opacity: 0.45, dashSize: 0.04, gapSize: 0.03 });
    setLine(lineMat.color);
    const line = new THREE.Line(ringGeo, lineMat); line.computeLineDistances(); g.add(line);
    rig.nodes = nodes.map((n, i) => {
      const r = 0.03 + n.weight * 0.048;
      const col = stance[n.stance];
      const mesh = new THREE.Mesh(nodeGeo, metal({ color: col, roughness: 0.48, metalness: 0, clearcoat: 0.45, clearcoatRoughness: 0.3, emissive: col, emissiveIntensity: 0 }));
      const a = (i / nodes.length) * Math.PI * 2 + 0.3;
      mesh.position.set(Math.cos(a) * 1.55, Math.sin(i * 1.7) * 0.08, Math.sin(a) * 1.55);
      mesh.scale.setScalar(r);
      mesh.userData = { id: n.id, base: r, stance: n.stance };
      g.add(mesh);
      return mesh;
    });
    g.rotation.set(0.42, 0, -0.18);
    g.traverse((o) => { o.frustumCulled = false; });
    rig.orbit = g; rig.lineMat = lineMat; rig.sig = nodes.map((n) => `${n.id}:${n.stance}:${n.weight}`).join(',');
    rig.holder.add(g);
  }

  const rigs = new Map<string, Rig>();
  let active: Rig | null = null;
  let tick = 0;
  function rigFor(s: EngineSubject): Rig {
    let r = rigs.get(s.id);
    if (!r) {
      const pivot = new THREE.Group(), spin = new THREE.Group(), holder = new THREE.Group();
      pivot.add(spin); spin.add(holder); holder.scale.setScalar(1 / 1.72);
      spin.quaternion.copy(HOME); pivot.visible = false;
      const medal = makeMedal(s); holder.add(medal);
      pivot.traverse((o) => { o.frustumCulled = false; });
      scene.add(pivot);
      r = { id: s.id, pivot, spin, holder, medal, orbit: null, nodes: [], sig: '', lineMat: null, used: 0 };
      rigs.set(s.id, r);
      // Six built finds at most. Dispose of the least recently shown find that is not on stage.
      if (rigs.size > CACHE) {
        const old = [...rigs.values()].filter((x) => x !== r && x !== active && x !== sw?.from).sort((a, b) => a.used - b.used)[0];
        if (old) { scene.remove(old.pivot); disposeTree(old.pivot); rigs.delete(old.id); }
      }
    }
    r.used = ++tick;
    return r;
  }

  /** Disposes of the geometry, materials and textures of a subtree. The shared node and ring geometry and the rim stripes stay. */
  function disposeTree(root: T.Object3D) {
    root.traverse((o) => {
      const m = o as T.Mesh;
      if (m.geometry && m.geometry !== nodeGeo && m.geometry !== ringGeo) m.geometry.dispose();
      const mats = Array.isArray(m.material) ? m.material : m.material ? [m.material] : [];
      for (const mat of mats) {
        const pm = mat as T.MeshStandardMaterial;
        if (pm.map) pm.map.dispose();
        if (pm.bumpMap && pm.bumpMap !== stripes) pm.bumpMap.dispose();
        mat.dispose();
      }
    });
  }

  /* Framing through setViewOffset, so the medal is at (fx, fy) of the box, with no distortion. */
  const view = { W: 1, H: 1, cx: 0, cy: 0, px: 80, tcx: 0, tcy: 0, tpx: 80, ready: false, fx: 0.77, fy: 0.5, k: 0.52 };
  const measure = () => {
    const r = box.getBoundingClientRect();
    view.W = Math.max(1, r.width); view.H = Math.max(1, r.height);
    renderer.setSize(view.W, view.H, false);
    const at = look.place?.(view.W, view.H);
    if (at) { view.tcx = at.x; view.tcy = at.y; view.tpx = at.px; }
    else { view.tcx = view.W * view.fx; view.tcy = view.H * view.fy; view.tpx = Math.min(view.W * 0.5, view.H) * view.k; }
    if (!view.ready) { view.cx = view.tcx; view.cy = view.tcy; view.px = view.tpx; view.ready = true; }
    wake();
  };
  const ro = new ResizeObserver(measure); ro.observe(box);

  /* Interaction. */
  let zoom = 1, zoomT = 1, turnQ = 0, vel = { x: 0, y: 0 }, lastAct = performance.now(), dragging = false, resetting = false;
  let hot: number | null = null;
  const poke = () => { lastAct = performance.now(); hooks.onpoke(); wake(); };
  const rotate = (r: Rig, dx: number, dy: number) => {
    const k = Math.PI / Math.max(260, view.px * 1.6);
    r.spin.quaternion.premultiply(q.setFromAxisAngle(Y, dx * k));
    r.spin.quaternion.premultiply(q.setFromAxisAngle(X, dy * k));
  };
  const pointers = new Map<number, PointerEvent>(); let pinch0 = 0, zoom0 = 1, last = { x: 0, y: 0, t: 0 };
  const ray = new THREE.Raycaster(), ndc = new THREE.Vector2();
  const hitTest = (e: PointerEvent) => {
    if (!active || dragging || !active.nodes.length) return;
    const r = canvas.getBoundingClientRect();
    ndc.set(((e.clientX - r.left) / r.width) * 2 - 1, -((e.clientY - r.top) / r.height) * 2 + 1);
    ray.setFromCamera(ndc, camera);
    const hit = ray.intersectObjects(active.nodes, false)[0];
    const id = hit ? (hit.object.userData.id as number) : null;
    // A node reports on each move, because the tip of the Subject stage follows the pointer. Leaving a node reports one time.
    if (id !== null || hot !== null) hooks.onhover(id, id === null ? null : { x: e.clientX - r.left, y: e.clientY - r.top });
  };
  const down = (e: PointerEvent) => {
    if (e.button !== 0 && e.pointerType === 'mouse') return;
    if ((e.target as HTMLElement).closest('button')) return;
    box.setPointerCapture(e.pointerId); pointers.set(e.pointerId, e); poke();
    if (pointers.size === 2) { const [a, b] = [...pointers.values()]; pinch0 = Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY); zoom0 = zoomT; }
    dragging = true; resetting = false; last = { x: e.clientX, y: e.clientY, t: performance.now() }; vel = { x: 0, y: 0 }; hooks.ongrab(true);
  };
  const move = (e: PointerEvent) => {
    if (!pointers.has(e.pointerId)) { hitTest(e); return; }
    pointers.set(e.pointerId, e);
    if (pointers.size === 2) { const [a, b] = [...pointers.values()]; const d = Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY); zoomT = clamp((zoom0 * d) / Math.max(1, pinch0), ZMIN, ZMAX); poke(); return; }
    const now = performance.now(), dx = e.clientX - last.x, dy = e.clientY - last.y, dt = Math.max(1, now - last.t);
    if (active) rotate(active, dx, dy);
    vel = { x: (dx / dt) * 16, y: (dy / dt) * 16 }; last = { x: e.clientX, y: e.clientY, t: now }; poke();
  };
  const up = (e: PointerEvent) => { pointers.delete(e.pointerId); if (!pointers.size) { dragging = false; hooks.ongrab(false); if (reduced) vel = { x: 0, y: 0 }; } };
  const leave = () => { if (!dragging && hot !== null) hooks.onhover(null, null); };
  // Wheel zooms only after the stage has focus, or on a trackpad pinch (ctrl wheel). Thus the page scroll is never trapped.
  const wheel = (e: WheelEvent) => {
    if (!e.ctrlKey && document.activeElement !== box) return;
    e.preventDefault(); zoomT = clamp(zoomT * Math.exp(-e.deltaY * (e.ctrlKey ? 0.01 : 0.0016)), ZMIN, ZMAX); poke();
  };
  const reset = () => { resetting = true; zoomT = 1; turnQ = 0; vel = { x: 0, y: 0 }; poke(); };
  const keydown = (e: KeyboardEvent) => {
    if (e.metaKey || e.ctrlKey || e.altKey || !active) return;
    const a = (0.18 * Math.max(260, view.px * 1.6)) / Math.PI;
    if (e.key === 'ArrowLeft') rotate(active, -a, 0); else if (e.key === 'ArrowRight') rotate(active, a, 0);
    else if (e.key === 'ArrowUp') rotate(active, 0, -a); else if (e.key === 'ArrowDown') rotate(active, 0, a);
    else if (e.key === '+' || e.key === '=') zoomT = Math.min(ZMAX, zoomT * 1.2); else if (e.key === '-') zoomT = Math.max(ZMIN, zoomT / 1.2);
    else if (e.key === '0') reset();
    else return;
    // Handled here, so a page-level 0 (reset) or arrow binding does not act two times.
    e.preventDefault(); e.stopPropagation(); poke();
  };
  box.addEventListener('pointerdown', down); box.addEventListener('pointermove', move); box.addEventListener('pointerup', up);
  box.addEventListener('pointercancel', up); box.addEventListener('pointerleave', leave); box.addEventListener('wheel', wheel, { passive: false });
  box.addEventListener('dblclick', reset); box.addEventListener('keydown', keydown);

  /* Switching finds: follows the direction, back-overshoot, 780 ms. */
  let sw: { from: Rig; to: Rig; t0: number; dir: number } | null = null;
  const settle = () => {
    if (!sw) return;
    sw.from.pivot.visible = false; sw.from.pivot.scale.setScalar(1); sw.from.pivot.position.x = 0; sw.from.pivot.rotation.y = 0;
    sw.to.pivot.scale.setScalar(1); sw.to.pivot.position.x = 0; sw.to.pivot.rotation.y = 0;
    sw = null; hooks.onswitch(false);
  };
  function setSubject(s: EngineSubject, nodes: EngineNode[], dir: number) {
    const r = rigFor(s);
    const sig = nodes.map((n) => `${n.id}:${n.stance}:${n.weight}`).join(',');
    if (r.sig !== sig || !r.orbit) makeOrbit(r, nodes);
    if (r === active) { wake(); return; }
    settle();
    const from = active; active = r;
    r.spin.quaternion.copy(HOME); zoomT = 1; turnQ = 0; vel = { x: 0, y: 0 }; resetting = false; hot = null;
    r.pivot.visible = true;
    // dir 0 (or reduced motion) changes at once, without the choreography.
    if (!from || reduced || !dir) { if (from) from.pivot.visible = false; r.pivot.scale.setScalar(1); r.pivot.position.x = 0; wake(); return; }
    sw = { from, to: r, t0: performance.now(), dir: dir < 0 ? -1 : 1 };
    r.pivot.scale.setScalar(0.0001);
    hooks.onswitch(true); poke();
  }

  /* Frame loop. It pauses off screen and in a hidden tab. */
  const frames: number[] = [];
  let raf = 0, prev = 0, onScreen = true, running = false;
  // Performance budget: a renderer too slow for a smooth idle (software GL, a busy GPU) stops the idle sway and the
  // orbit. Then the loop draws only during motion, so input always gets time.
  let lowPower = false; const costs: number[] = [];
  const t0 = performance.now();
  const lightDay = { env: 0.95, key: 1.6, keyC: new THREE.Color(0xfff4e2), rim: 0.5, exp: 1.05 };
  const lightDusk = { env: 0.28, key: 2.6, keyC: new THREE.Color(0xffc98a), rim: 1.9, exp: 1 };
  function frame(now: number) {
    raf = 0;
    if (!running) return;
    if (soft && prev && now - prev < 30) { raf = requestAnimationFrame(frame); return; }
    const dt = Math.min(0.05, (now - (prev || now)) / 1000);
    if (prev) { frames.push(now - prev); if (frames.length > 600) frames.shift(); }
    prev = now;
    const ease = 1 - Math.exp(-dt * 7);
    view.cx += (view.tcx - view.cx) * ease; view.cy += (view.tcy - view.cy) * ease; view.px += (view.tpx - view.px) * ease;
    zoom += (zoomT - zoom) * (1 - Math.exp(-dt * 6));
    const { W, H } = view;
    camera.aspect = W / H;
    camera.position.set(0, 0, H / (2 * Math.tan(THREE.MathUtils.degToRad(FOV / 2)) * view.px * zoom));
    camera.setViewOffset(W, H, W / 2 - view.cx, H / 2 - view.cy, W, H);
    camera.updateProjectionMatrix();

    const still = reduced || lowPower;
    let settling = false;
    const r = active;
    if (r) {
      if (!dragging && (vel.x || vel.y)) { rotate(r, vel.x, vel.y); const d = Math.exp(-dt * 4.5); vel.x *= d; vel.y *= d; if (Math.abs(vel.x) + Math.abs(vel.y) < 0.01) vel = { x: 0, y: 0 }; }
      if (turnQ) { const step = still ? turnQ : turnQ * (1 - Math.exp(-dt * 4.2)); r.spin.quaternion.premultiply(q.setFromAxisAngle(Y, step)); turnQ -= step; if (Math.abs(turnQ) < 0.001) turnQ = 0; }
      if (resetting) { r.spin.quaternion.slerp(HOME, still ? 1 : 1 - Math.exp(-dt * 6)); if (r.spin.quaternion.angleTo(HOME) < 0.002) resetting = false; }
    }
    // Idle life: after 1.8 s with no input, a slow sway and a hover ease in over 1.5 s. The evidence keeps a slow orbit.
    const t = (now - t0) / 1000, idle = still ? 0 : clamp((now - lastAct - 1800) / 1500, 0, 1);
    const ne = 1 - Math.exp(-dt * 12);
    rigs.forEach((x) => {
      if (!x.pivot.visible) return;
      x.pivot.rotation.x = Math.sin(t * 0.9) * 0.03 * idle;
      if (!sw) x.pivot.rotation.y = Math.sin(t * 0.55) * 0.16 * idle;
      x.pivot.position.y = still ? 0 : Math.sin(t * 1.3) * 0.028 * idle;
      if (x.orbit && !still) x.orbit.rotation.y += dt * 0.12;
      for (const n of x.nodes) {
        const on = x === active && n.userData.id === hot;
        const target = (n.userData.base as number) * (on ? 1.45 : 1);
        const m = n.material as T.MeshStandardMaterial;
        if (reduced) { n.scale.setScalar(target); m.emissiveIntensity = on ? 0.5 : 0; continue; }
        n.scale.setScalar(n.scale.x + (target - n.scale.x) * ne);
        m.emissiveIntensity += ((on ? 0.5 : 0) - m.emissiveIntensity) * ne;
        if (Math.abs(n.scale.x - target) > 0.0005) settling = true;
      }
    });
    if (sw) {
      const p = Math.min(1, (now - sw.t0) / 780), slide = (view.W * 0.95) / Math.max(1, view.px * zoom) / 2;
      const o = sw.from.pivot, n = sw.to.pivot;
      const eo = cubicIn(Math.min(1, p / 0.6));
      o.scale.setScalar(Math.max(0.0001, 1 - eo)); o.position.x = -sw.dir * eo * slide; o.rotation.y = -sw.dir * eo * 1.4;
      const ei = cubicOut(p);
      n.scale.setScalar(Math.max(0.0001, outBack(p) * (0.25 + 0.75 * ei))); n.position.x = sw.dir * (1 - ei) * slide; n.rotation.y = sw.dir * (1 - ei) * 1.6;
      if (p >= 1) settle();
    }
    // The lights ease toward day (paper) or dusk (night).
    const L = dusk ? lightDusk : lightDay, le = reduced ? 1 : 1 - Math.exp(-dt * 4);
    if (envRT) scene.environmentIntensity += (L.env - scene.environmentIntensity) * le;
    key.intensity += (L.key - key.intensity) * le; key.color.lerp(L.keyC, le);
    rim.intensity += (L.rim - rim.intensity) * le;
    renderer.toneMappingExposure += (L.exp - renderer.toneMappingExposure) * le;
    if (Math.abs(L.key - key.intensity) > 0.002) settling = true;
    const c0 = performance.now();
    renderer.render(scene, camera);
    const cost = performance.now() - c0;
    if (!lowPower) { costs.push(cost); if (costs.length > 30) costs.shift(); if (costs.length === 30 && costs.reduce((a, b) => a + b, 0) / 30 > 24) lowPower = true; }
    placeTip();
    const moving = !still || dragging || vel.x || vel.y || turnQ || resetting || sw || settling || Math.abs(zoomT - zoom) > 0.001
      || Math.abs(view.tpx - view.px) > 0.1 || Math.abs(view.tcx - view.cx) > 0.1 || Math.abs(view.tcy - view.cy) > 0.1;
    if (moving) raf = requestAnimationFrame(frame);
  }
  function placeTip() {
    if (!tip || hot === null || !active) return;
    const n = active.nodes.find((x) => x.userData.id === hot);
    if (!n) return;
    n.getWorldPosition(v3).project(camera);
    // The tip is immediately below the stage, centred below the node, and inside the width of the stage.
    // Thus it does not cover the name, the score or the node.
    const x = ((v3.x + 1) / 2) * view.W, w = tip.offsetWidth;
    tip.style.translate = `${Math.round(clamp(x - w / 2, 0, Math.max(0, view.W - w)))}px ${Math.round(view.H)}px`;
  }
  function wake() {
    running = onScreen && !document.hidden;
    if (running && !raf) { prev = 0; raf = requestAnimationFrame(frame); }
    if (!running && raf) { cancelAnimationFrame(raf); raf = 0; }
  }
  const io = new IntersectionObserver((es) => { onScreen = es.some((e) => e.isIntersecting); wake(); });
  io.observe(box);
  const vis = () => wake();
  document.addEventListener('visibilitychange', vis);
  readTheme();
  // The first frame lights the medal for the edition where it opens. Later theme changes ease the light across.
  if (dusk) { if (envRT) scene.environmentIntensity = lightDusk.env; key.intensity = lightDusk.key; key.color.copy(lightDusk.keyC); rim.intensity = lightDusk.rim; renderer.toneMappingExposure = lightDusk.exp; }
  measure();

  return {
    setSubject,
    setHot: (id) => { hot = id; wake(); placeTip(); },
    setFraming: (fx, fy, k) => { view.fx = fx; view.fy = fy; view.k = k; measure(); },
    setReduced: (on) => { reduced = on; if (on) settle(); wake(); },
    reset,
    zoomBy: (f) => { zoomT = clamp(zoomT * f, ZMIN, ZMAX); poke(); },
    turn: (r) => { turnQ += r; poke(); },
    measure,
    nodeAt: (id) => {
      const n = active?.nodes.find((x) => x.userData.id === id);
      if (!n) return null;
      n.getWorldPosition(v3).project(camera);
      const r = canvas.getBoundingClientRect();
      return { x: r.left + ((v3.x + 1) / 2) * r.width, y: r.top + ((1 - v3.y) / 2) * r.height };
    },
    frames,
    destroy: () => {
      running = false; if (raf) cancelAnimationFrame(raf); raf = 0;
      ro.disconnect(); io.disconnect(); themeObs.disconnect(); document.removeEventListener('visibilitychange', vis);
      box.removeEventListener('pointerdown', down); box.removeEventListener('pointermove', move); box.removeEventListener('pointerup', up);
      box.removeEventListener('pointercancel', up); box.removeEventListener('pointerleave', leave); box.removeEventListener('wheel', wheel);
      box.removeEventListener('dblclick', reset); box.removeEventListener('keydown', keydown);
      rigs.forEach((r) => { scene.remove(r.pivot); disposeTree(r.pivot); });
      rigs.clear();
      nodeGeo.dispose(); ringGeo.dispose(); stripes.dispose();
      envRT?.dispose(); pmrem?.dispose();
      renderer.renderLists.dispose();
      renderer.dispose(); renderer.forceContextLoss();
    },
  };
}
