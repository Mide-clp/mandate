/**
 * The close-ups' rigs: where each jointed arm's shoulder sits in its 480 x 320 scene, its two lengths, and the hand
 * positions the film moves it between, with the inverse kinematics that turns a hand position into the two joint
 * angles. The scenes draw their resting pose from here and the film's timeline keys its motion from here, so the hand
 * always lands where the drawing put the button, the card or the report.
 */
export type Rig = { sx: number; sy: number; l1: number; l2: number; bend: 1 | -1 };

/** Joint angles (degrees) that put the hand at (x, y): the upper arm's from pointing right, the forearm's relative to it. */
export function ik(r: Rig, x: number, y: number): [number, number] {
  const dx = x - r.sx, dy = y - r.sy;
  const d = Math.min(Math.hypot(dx, dy), r.l1 + r.l2 - 0.5);
  const base = Math.atan2(dy, dx);
  const A = Math.acos(Math.max(-1, Math.min(1, (r.l1 * r.l1 + d * d - r.l2 * r.l2) / (2 * r.l1 * d))));
  const B = Math.acos(Math.max(-1, Math.min(1, (r.l1 * r.l1 + r.l2 * r.l2 - d * d) / (2 * r.l1 * r.l2))));
  const deg = 180 / Math.PI;
  return [+((base + r.bend * A) * deg).toFixed(2), +((-r.bend * (Math.PI - B)) * deg).toFixed(2)];
}

/** The devil's advocate's pen arm (the objection, from the far shoulder), and the strike it draws across the third card. */
export const DEVIL: Rig = { sx: 380, sy: 210, l1: 48, l2: 48, bend: -1 };
export const STRIKE = { from: [346, 124] as [number, number], to: [300, 154] as [number, number], rest: [352, 186] as [number, number], lift: [362, 108] as [number, number] };

/** The final reviewer's stamp arm, and where the hand holds the stamp up and down on the report. */
export const REVIEWER: Rig = { sx: 182, sy: 208, l1: 50, l2: 48, bend: 1 };
export const STAMP = { up: [266, 164] as [number, number], down: [268, 188] as [number, number] };

/** Your arm at the desk, and the three answers' buttons (Watch, Reject, Not now) under the hand. */
export const YOU: Rig = { sx: 222, sy: 217, l1: 42, l2: 40, bend: 1 };
export const BUTTONS = { watch: [176, 286] as [number, number], reject: [232, 286] as [number, number], later: [288, 286] as [number, number] };
/** How far above a button's base the hand hovers, and where it presses. */
export const HOVER = 30, PRESS = 22;
