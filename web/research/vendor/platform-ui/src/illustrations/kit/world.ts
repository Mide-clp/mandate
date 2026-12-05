/**
 * The Guide's workshop: seven stages of one coin's journey, laid out as a zig-zag of platforms joined by belts, a
 * tube and a walkway, so the film can pan from one to the next and the scroll story can frame each. Every position is
 * in world units (iso.ts): x down-right, y down-left, z up. One file holds the geometry the drawings, the film's
 * timeline and the scroll story's cameras all read, so a station, its belt and the coin's path never disagree.
 * Each stage stands at its own level (the checkpoint, the rating stand and the watch deck are raised) and its own
 * shape (a drum, a square, an octagon, a room, an L and a fenced deck).
 */
import { P, type Pt } from './iso';

export type W3 = [number, number, number];

/** Platform top centre of each station, in world units. */
export const ST = {
  dock: [0, 0, 0],
  check: [330, 0, 24],
  hub: [380, -420, 0],
  rating: [720, -420, 40],
  office: [760, -800, 0],
  watch: [1120, -800, 20],
  deck: [1120, -1180, 0],
} satisfies Record<string, W3>;
export type StationId = keyof typeof ST;

/** Screen centre of a station's platform top. */
export const centre = (s: StationId): Pt => P(...ST[s]);
/** World point in a station's local space to a screen point. */
export const local = (s: StationId, x: number, y: number, z = 0): Pt => { const [a, b, c] = ST[s]; return P(a + x, b + y, c + z); };

/** Belts: straight, axis aligned runs in world units, [from, to] with the belt's top height at each end. */
export type Belt = { id: string; a: W3; b: W3; w: number };
export const BELTS: Belt[] = [
  { id: 'b-dock', a: [22, 0, 10], b: [104, 0, 10], w: 30 },
  { id: 'b-ramp1', a: [104, 0, 10], b: [210, 0, 34], w: 30 },
  { id: 'b-check', a: [210, 0, 34], b: [395, 0, 34], w: 30 },
  { id: 'b-up', a: [380, -15, 34], b: [380, -262, 10], w: 30 },
  { id: 'b-in', a: [380, -262, 10], b: [380, -392, 10], w: 30 },
  { id: 'b-hub', a: [410, -420, 10], b: [602, -420, 10], w: 30 },
  { id: 'b-ramp2', a: [602, -420, 10], b: [655, -420, 50], w: 30 },
  { id: 'b-rate', a: [655, -420, 50], b: [770, -420, 50], w: 30 },
  { id: 'b-out', a: [775, -800, 30], b: [1044, -800, 30], w: 26 },
];

/** The walkway from the watch deck down to the control deck: planks, not a belt. */
export const WALK: Belt = { id: 'walk', a: [1100, -920, 20], b: [1100, -1090, 0], w: 34 };

/** The hero coin's radius in the world, and where it stands at each stop (centre of the coin, world units). */
export const COIN_R = 15;
const on = (x: number, y: number, z: number): W3 => [x, y, z + COIN_R];
export const STOPS = {
  chute: [-6, -6, 50] as W3,
  slide: [24, -3, 30] as W3,
  landed: on(40, 0, 10),
  dockEnd: on(104, 0, 10),
  rampTop: on(210, 0, 34),
  arch: on(290, 0, 34),
  trap: on(335, 0, 34),
  lens: on(380, 0, 34),
  checkOut: on(380, -85, 34),
  signoff: on(380, -186, 17),
  hubIn: on(380, -262, 10),
  table: on(380, -420, 12),
  hubOut: on(602, -420, 10),
  rateIn: on(655, -420, 50),
  lectern: on(706, -420, 50),
  tubeIn: on(762, -420, 50),
  desk: on(760, -800, 30),
  outEnd: on(1044, -800, 30),
  pinned: [1063, -899, 95] as W3,
};
export type Stop = keyof typeof STOPS;
export const stop = (s: Stop): Pt => P(...STOPS[s]);

/** A camera frame: the screen point at the centre of the view and the world width shown (on a 16:9 view). */
export type Cam = { x: number; y: number; w: number };
const cam = (s: StationId, dx = 0, dy = 0, w = 560): Cam => { const [x, y] = centre(s); return { x: x + dx, y: y + dy, w }; };
export const CAMS = {
  dock: cam('dock', 0, -60, 720),
  hopper: cam('dock', -24, -50, 440),
  landing: cam('dock', 40, -20, 380),
  check: cam('check', 10, -50, 660),
  arch: cam('check', -40, -60, 460),
  lens: cam('check', 70, -60, 460),
  signoff: { x: P(392, -205, 16)[0], y: P(392, -205, 16)[1] - 20, w: 460 },
  hub: cam('hub', 0, -50, 760),
  board: cam('hub', 20, -120, 420),
  rating: cam('rating', -10, -80, 520),
  office: cam('office', 0, -70, 680),
  desk: cam('office', 10, -60, 440),
  watch: cam('watch', -10, -70, 700),
  book: cam('watch', 70, -10, 380),
  deck: cam('deck', 0, -60, 700),
  stop: cam('deck', 60, -20, 440),
  jar: cam('deck', -40, -80, 400),
  panel: cam('deck', 100, -50, 420),
  all: { x: 1130, y: -10, w: 2700 } as Cam,
} satisfies Record<string, Cam>;
export type CamId = keyof typeof CAMS;

/** The pneumatic tube from the rating stand to the desk: its path in the world, through which the case travels. */
export const TUBE: W3[] = [[762, -420, 50], [762, -420, 128], [762, -452, 150], [762, -740, 150], [760, -780, 128], [760, -800, 70]];

/** The evidence board on the hub (hub-local world units): its corner, and where each claim card is pinned (face units). */
export const HUB_BOARD = { x: -118, y: -126, top: 92, slots: [[8, 12], [36, 8], [62, 14], [20, 38]] as [number, number][] };

/** The whole workshop's bounds on screen, for the stage's viewBox. */
export const WORLD_BOX: [number, number, number, number] = [-330, -330, 2980, 760];

/** Unit vector of a belt in the world, its length, and the screen offset of moving u world units along it. */
export const beltDir = (b: Belt) => {
  const dx = b.b[0] - b.a[0], dy = b.b[1] - b.a[1], dz = b.b[2] - b.a[2];
  const len = Math.hypot(dx, dy);
  return { ux: dx / len, uy: dy / len, uz: dz / len, len };
};
export const beltShift = (b: Belt, u: number): Pt => {
  const d = beltDir(b);
  const [x0, y0] = P(0, 0, 0), [x1, y1] = P(d.ux * u, d.uy * u, d.uz * u);
  return [x1 - x0, y1 - y0];
};
export const beltById = (id: string) => BELTS.find((b) => b.id === id)!;
/** Slat spacing on a belt, in world units: a belt that moves a whole number of slats looks the same as at rest. */
export const SLAT = 12;
