/**
 * The research Subject page's specimen on the shared engine (engine.ts; platform/ui, decision D23, kept for that page): one medallion per researched asset, every claim of
 * its latest report in orbit, bead size the source's weight and colour the stance (success for, danger against).
 * The medal sits centred in the uncovered part of the stage (the phone's sheet covers `inset` px at the bottom) and
 * turns from a steeper resting angle than Home's case. three@0.170.0 is imported here only, and this module is
 * imported dynamically by the Subject page alone, so no other screen loads it. Data first: the page renders every
 * figure before this runs; the specimen only decorates it.
 */
import { createEngine, type Engine, type EngineNode, type EngineSubject } from './engine';
import { loadFaceFonts, thumbnail as faceThumbnail, webglProbe, type Inscription } from './face';

export type SpecimenClaim = { stance: 'for' | 'against'; weight: number; text: string; source: string };
export type SpecimenInput = { name: string; sym: string; score: string; stage: string; hue: number; claims: SpecimenClaim[]; inscription?: Inscription };
export type SpecimenHandle = {
  setClaims: (c: SpecimenClaim[]) => void;
  swap: (next: SpecimenInput & { id?: string }, dir: number) => void;
  measure: () => void;
  setHot: (k: number) => void;
  zoomBy: (f: number) => void;
  turn: (radians: number) => void;
  reset: () => void;
  setReduced: (on: boolean) => void;
  destroy: () => void;
};

const face = (s: SpecimenInput, id: string): EngineSubject => ({ id, name: s.name, symbol: s.sym, score: s.score, stage: s.stage, hue: s.hue, inscription: s.inscription });
const nodes = (c: SpecimenClaim[]): EngineNode[] => c.map((x, k) => ({ id: k, weight: Math.max(0, Math.min(1, x.weight)), stance: x.stance }));

/** The flat medallion for the no-WebGL fallback and the stage tabs. */
export const thumbnail = (s: SpecimenInput, size = 256) => faceThumbnail({ name: s.name, symbol: s.sym, score: s.score, stage: s.stage, inscription: s.inscription }, s.hue, size);

/**
 * Throws on no WebGL, and on a software rasteriser (SwiftShader, llvmpipe), which cannot strike and light the medal
 * without starving the page; the caller shows the flat face. localStorage longtail_specimen=force overrides it.
 */
export async function createSpecimen(stage: HTMLElement, canvas: HTMLCanvasElement, input: SpecimenInput & { id: string },
  opts: { inset?: () => number; reduce: () => boolean; onHot: (k: number, at: { x: number; y: number } | null) => void; onPoke: () => void; ongrab?: (on: boolean) => void }): Promise<SpecimenHandle> {
  const gl = webglProbe();
  let force = false;
  try { force = localStorage.getItem('longtail_specimen') === 'force'; } catch { /* private window */ }
  if (!gl.ok || (gl.soft && !force)) throw new Error('software renderer');
  const [THREE, env] = await Promise.all([
    import('three'), import('three/examples/jsm/environments/RoomEnvironment.js'),
    // The struck letters want the console's fonts; never wait more than 1.2 s for them.
    Promise.race([loadFaceFonts(), new Promise((r) => setTimeout(r, 1200))]),
  ]);
  const inset = () => opts.inset?.() ?? 0;
  const engine: Engine = createEngine(THREE, env.RoomEnvironment, canvas, stage, null, {
    onhover: (id, at) => opts.onHot(id ?? -1, at),
    onswitch: () => {},
    ongrab: (on) => { if (on) stage.dataset.grabbing = 'true'; else delete stage.dataset.grabbing; opts.ongrab?.(on); if (on) opts.onHot(-1, null); },
    onpoke: opts.onPoke,
  }, {
    reduced: opts.reduce(), soft: gl.soft,
    look: {
      home: [0.18, 0.62], tint: [0.16, 0.62], faceSize: 1024,
      stances: { for: '--fg-success', against: '--fg-danger', neutral: '--fg-muted' }, line: '--fg-muted',
      // Unit radius to px at the centre of the uncovered stage; a little smaller on a narrow phone.
      place: (W, H) => ({ x: W / 2, y: (H - inset()) / 2, px: Math.min(W * 0.5, (H - inset()) * 0.5) * (W < 500 ? 0.9 : 1) }),
    },
  });
  let id = input.id;
  let current: SpecimenInput = input;
  engine.setSubject(face(input, id), nodes(input.claims), 0);
  let seq = 0;
  return {
    measure: engine.measure,
    setClaims(c) { current = { ...current, claims: c }; engine.setSubject(face(current, id), nodes(c), 0); },
    swap(next, dir) { id = next.id ?? `swap-${++seq}`; current = next; engine.setReduced(opts.reduce()); engine.setSubject(face(next, id), nodes(next.claims), dir); },
    setHot: (k) => engine.setHot(k >= 0 ? k : null),
    zoomBy: engine.zoomBy,
    turn: engine.turn,
    reset: engine.reset,
    setReduced: engine.setReduced,
    destroy: engine.destroy,
  };
}
