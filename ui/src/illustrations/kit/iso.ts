/**
 * The Guide's isometric projection (the Workbench direction, chosen 11 Oct 2026): 2:1 dimetric, the pixel-art
 * "isometric" (26.57 degrees). World x runs down and right on screen, y runs down and left, z is up; the origin is
 * wherever the drawing translates it. Light comes from the top left, so a top face takes a ramp's highlight, a face
 * looking down-left (+y normal) its base and a face looking down-right (+x normal) its shade, and cast shadows fall
 * along +x. Flat drawings go onto a face with an affine matrix: LEFT for a +y face, RIGHT for a +x face, TOP for a top.
 */
export type Pt = [number, number];

/** Screen point of world point (x, y, z). */
export const P = (x: number, y: number, z = 0): Pt => [x - y, (x + y) / 2 - z];
/** "x,y x,y ..." for a polygon or polyline. */
export const pts = (...ps: Pt[]) => ps.map(([a, b]) => `${+a.toFixed(2)},${+b.toFixed(2)}`).join(' ');
/** "x y" for a translate(). */
export const at = (x: number, y: number, z = 0) => { const [a, b] = P(x, y, z); return `${+a.toFixed(2)} ${+b.toFixed(2)}`; };

/** matrix() that maps a flat drawing (u right, v down) onto a face whose origin sits at world point (x, y, z). */
export const LEFT = (x: number, y: number, z: number) => `matrix(1 0.5 0 1 ${at(x, y, z)})`;
export const RIGHT = (x: number, y: number, z: number) => `matrix(1 -0.5 0 1 ${at(x, y, z)})`;
export const TOP = (x: number, y: number, z: number) => `matrix(1 0.5 -1 0.5 ${at(x, y, z)})`;

/** A world footprint as a polygon: a rectangle, a regular n-gon (a circle at 32), or an octagon with cut corners. */
export const rect = (x: number, y: number, w: number, d: number): [number, number][] => [[x, y], [x + w, y], [x + w, y + d], [x, y + d]];
export const ngon = (cx: number, cy: number, r: number, n = 32, rot = 0): [number, number][] =>
  Array.from({ length: n }, (_, i) => { const a = rot + (i / n) * Math.PI * 2; return [cx + Math.cos(a) * r, cy + Math.sin(a) * r]; });
export const octo = (x: number, y: number, w: number, d: number, c: number): [number, number][] =>
  [[x + c, y], [x + w - c, y], [x + w, y + c], [x + w, y + d - c], [x + w - c, y + d], [x + c, y + d], [x, y + d - c], [x, y + c]];
