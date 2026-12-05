/**
 * The isometric direction's projection: 2:1 dimetric (the pixel-art "isometric", 26.57 degrees), origin at the
 * middle of the 480 x 320 frame. x runs down and right, y runs down and left, z is up. Light comes from the top
 * left, so a top face takes the ramp's highlight, the face looking down-left (the +y face) its base and the face
 * looking down-right (the +x face) its shade; cast shadows fall along +x.
 * Flat drawings are put onto a face with an affine matrix: LEFT for the +y face, RIGHT for the +x face, TOP for a top.
 */
export const OX = 240;
export const OY = 170;

export type Pt = [number, number];

export const P = (x: number, y: number, z = 0): Pt => [OX + (x - y), OY + (x + y) / 2 - z];

export const pts = (...ps: Pt[]) => ps.map(([a, b]) => `${+a.toFixed(2)},${+b.toFixed(2)}`).join(' ');

/** matrix() that maps a flat drawing (u right, v down) onto a face whose origin sits at iso point (x, y, z). */
export const LEFT = (x: number, y: number, z: number) => { const [a, b] = P(x, y, z); return `matrix(1 0.5 0 1 ${a} ${b})`; };
export const RIGHT = (x: number, y: number, z: number) => { const [a, b] = P(x, y, z); return `matrix(1 -0.5 0 1 ${a} ${b})`; };
export const TOP = (x: number, y: number, z: number) => { const [a, b] = P(x, y, z); return `matrix(1 0.5 -1 0.5 ${a} ${b})`; };
