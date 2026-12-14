// The coin page's drawings: flat-shaded isometric solids.
// Each solid has three flat tones (top, left, right), an ink hairline and a hard flat shadow. No gradients, blur or glow.
// Every function returns an SVG as text, made from numbers. Every word in an SVG goes through esc().
// A drawing never shows a number that the page does not also print.

export const esc = (s: unknown) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c] as string);
type Fam = 'g' | 's' | 'o' | 'c' | 'k';
type Pt = [number, number];

/** The kit, on a unit grid: a box, a cylinder, and a shadow for each. */
export function iso(u: number, ox: number, oy: number) {
  const P = (x: number, y: number, z: number): Pt => [+(ox + (x - y) * u * 0.866).toFixed(1), +(oy + (x + y) * u * 0.5 - z * u).toFixed(1)];
  const pts = (a: Pt[]) => a.map((p) => p.join(',')).join(' ');
  return {
    P,
    box: (x: number, y: number, z: number, w: number, d: number, hh: number, f: Fam) =>
      `<g class="f-${f}"><polygon class="l" points="${pts([P(x, y + d, z + hh), P(x + w, y + d, z + hh), P(x + w, y + d, z), P(x, y + d, z)])}"/><polygon class="r" points="${pts([P(x + w, y, z + hh), P(x + w, y + d, z + hh), P(x + w, y + d, z), P(x + w, y, z)])}"/><polygon class="t" points="${pts([P(x, y, z + hh), P(x + w, y, z + hh), P(x + w, y + d, z + hh), P(x, y + d, z + hh)])}"/></g>`,
    cyl: (x: number, y: number, z: number, r: number, hh: number, f: Fam) => {
      const [cx, cy] = P(x, y, z), rx = +(r * u * 1.2247).toFixed(1), ry = +(r * u * 0.7071).toFixed(1), H = hh * u;
      return `<g class="f-${f}"><path class="l" d="M${cx - rx},${cy - H}L${cx - rx},${cy}A${rx},${ry} 0 0 0 ${cx + rx},${cy}L${cx + rx},${cy - H}Z"/><path class="r" d="M${cx},${cy + ry}A${rx},${ry} 0 0 0 ${cx + rx},${cy}L${cx + rx},${cy - H}A${rx},${ry} 0 0 1 ${cx},${cy - H + ry}Z"/><ellipse class="t" cx="${cx}" cy="${cy - H}" rx="${rx}" ry="${ry}"/></g>`;
    },
    shadow: (x: number, y: number, w: number, d: number, off = 0.35) => `<polygon class="sh" points="${pts([P(x + off, y + off, 0), P(x + w + off, y + off, 0), P(x + w + off, y + d + off, 0), P(x + off, y + d + off, 0)])}"/>`,
    disc: (x: number, y: number, r: number, off = 0.3) => {
      const [cx, cy] = P(x + off, y + off, 0);
      return `<ellipse class="sh" cx="${cx}" cy="${cy}" rx="${(r * u * 1.2247).toFixed(1)}" ry="${(r * u * 0.7071).toFixed(1)}"/>`;
    }
  };
}
type Kit = ReturnType<typeof iso>;

/**
 * Places stacked labels so that none sits on another. Each label starts at the height of its anchor.
 * Labels that are too close move apart in both directions and keep their order. They stay within lo and hi if possible.
 * The distance from one label's top to the next is never less than gap.
 * Returns one height for each label, in the order of the anchors.
 */
export function column(want: number[], gap: number, lo = -Infinity, hi = Infinity): number[] {
  const ord = want.map((_, i) => i).sort((a, b) => want[a] - want[b] || a - b), y = [...want];
  for (let n = 0; n < 40; n++) {
    let moved = false;
    for (let k = 1; k < ord.length; k++) {
      const lack = gap - (y[ord[k]] - y[ord[k - 1]]);
      if (lack > 0.01) { y[ord[k - 1]] -= lack / 2; y[ord[k]] += lack / 2; moved = true; }
    }
    ord.forEach((i) => (y[i] = Math.max(lo, Math.min(hi, y[i]))));
    if (!moved) break;
  }
  // A last pass up from the bottom, then down from the top. The gap wins over the bounds.
  for (let k = ord.length - 1; k >= 0; k--) y[ord[k]] = Math.min(y[ord[k]], hi, k < ord.length - 1 ? y[ord[k + 1]] - gap : Infinity);
  for (let k = 0; k < ord.length; k++) y[ord[k]] = Math.max(y[ord[k]], lo, k ? y[ord[k - 1]] + gap : -Infinity);
  return y;
}
/** A leader line from an anchor to its label. It goes out level with the anchor, then bends to the label's height. */
const leader = (ax: number, ay: number, lx: number, ly: number) =>
  `<path class="lead" d="M${ax},${ay}${Math.abs(ly - ay) > 1 ? `H${(ax + (lx - ax) * 0.4).toFixed(1)}L${(lx - 4).toFixed(1)},${ly.toFixed(1)}` : ''}H${lx.toFixed(1)}"/>`;
const svg = (w: number, hh: number, body: string, label: string) => `<svg class="iso" data-w="${w}" width="${w}" height="${hh}" viewBox="0 0 ${w} ${hh}" role="img" aria-label="${esc(label)}">${body}</svg>`;
const stack = (I: Kit, x: number, y: number, n: number, f: Fam, r = 1, t = 0.22) => {
  let s = I.disc(x, y, r);
  for (let i = 0; i < n; i++) s += I.cyl(x, y, i * t, r, t, f);
  return s;
};

/** Crops each drawing under a node to its content. It sets the requested width, but never more than the space. */
export function fit(node: HTMLElement) {
  const run = () =>
    node.querySelectorAll<SVGSVGElement>('svg.iso[data-w]').forEach((el) => {
      const b = el.getBBox(), w = Number(el.dataset.w);
      if (!b.width || !w) return;
      const k = w / (b.width + 8);
      el.setAttribute('viewBox', `${(b.x - 4).toFixed(1)} ${(b.y - 4).toFixed(1)} ${(b.width + 8).toFixed(1)} ${(b.height + 8).toFixed(1)}`);
      el.setAttribute('width', String(w));
      el.setAttribute('height', String(Math.round((b.height + 8) * k)));
      el.style.maxWidth = '100%';
      el.style.height = 'auto';
      el.removeAttribute('data-w');
    });
  run();
  const mo = new MutationObserver(run);
  mo.observe(node, { childList: true, subtree: true });
  return { destroy: () => mo.disconnect() };
}

/** One form for every price on the page. From $0.10: two decimals. Below: the leading zeros and two significant digits. */
export const usd = (n: number) => {
  const a = Math.abs(n);
  if (!a) return '$0.00';
  if (a >= 0.1) return (n < 0 ? '−' : '') + '$' + a.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  return (n < 0 ? '−' : '') + '$' + a.toFixed(Math.min(12, 1 - Math.floor(Math.log10(a))));
};
export type PostState = 'ok' | 'wait' | 'close' | 'broken' | 'unknown';

export const ART = {
  /** One coin on a plinth, with a tick when everything holds. */
  verdict: (holds: boolean) => {
    const I = iso(15, 96, 62);
    let s = I.shadow(0, 0, 4, 4, 0.5) + I.box(0, 0, 0, 4, 4, 0.5, 's') + I.box(0.5, 0.5, 0.5, 3, 3, 0.4, 's');
    s += I.cyl(2, 2, 0.9, 1.15, 0.35, 'o') + I.cyl(2, 2, 1.25, 1.15, 0.35, holds ? 'g' : 'c');
    const [cx, cy] = I.P(2, 2, 1.6);
    if (holds) s += `<path d="M${cx - 9},${cy}l6,5l12,-10" fill="none" style="stroke:var(--on-green);stroke-width:3;stroke-linecap:round"/>`;
    return svg(150, 130, s, holds ? 'A coin on a plinth, ticked' : 'A coin on a plinth');
  },
  /** What it is: the coin at the centre, with one block for each category around it. */
  hub: (n: number, sym: string) => {
    const I = iso(17, 150, 46);
    let s = I.shadow(0, 0, 7, 7, 0.4) + I.box(0, 0, 0, 7, 7, 0.25, 's');
    const spots = ([[0.6, 0.6], [3, 0.3], [5.4, 0.6], [0.3, 3], [5.7, 3], [0.6, 5.4], [3, 5.7], [5.4, 5.4]] as Pt[]).slice(0, Math.max(0, Math.min(8, n)));
    const fam: Fam[] = ['o', 'c', 'k', 'o', 'k', 'c', 'o', 'k'];
    const order = spots.map((p, i) => [p, i] as [Pt, number]).concat([[[2.5, 2.5], -1]]).sort((a, b) => a[0][0] + a[0][1] - (b[0][0] + b[0][1]));
    for (const [p, i] of order)
      s += i < 0 ? I.cyl(3.5, 3.5, 0.25, 1.25, 0.5, 'g') + I.cyl(3.5, 3.5, 0.75, 1.25, 0.5, 'g') + I.cyl(3.5, 3.5, 1.25, 0.8, 0.9, 'g') : I.box(p[0], p[1], 0.25, 1, 1, 0.6 + (i % 3) * 0.35, fam[i]);
    return svg(300, 210, s, `${sym} at the centre of ${spots.length} kinds of product`);
  },
  /** Supply: two stacks of coins, what is out and what is locked. */
  supply: (outPct: number, sym: string) => {
    const I = iso(22, 118, 150), a = Math.max(0, Math.min(10, Math.round(outPct / 10))), b = 10 - a, T = 0.3;
    const s = stack(I, 0, 3.6, b, 's', 1.5, T) + stack(I, 3.6, 0, a, 'g', 1.5, T);
    const p1 = I.P(3.6, 0, a * T), p2 = I.P(0, 3.6, b * T);
    return svg(300, 230, s + `<text class="b" x="${p1[0]}" y="${p1[1] - 34}" text-anchor="middle" style="font-size:14px">Out: ${outPct.toFixed(0)}%</text><text class="b" x="${p2[0]}" y="${p2[1] - 34}" text-anchor="middle" style="font-size:14px">Locked: ${(100 - outPct).toFixed(0)}%</text>`, `${outPct.toFixed(0)}% of all ${sym} is out, the rest is locked`);
  },
  /** Price: one block for each period. Up is green, down is clay. */
  moves: (ch: Record<string, number | null | undefined>) => {
    const I = iso(16, 124, 28), ks = ['24h', '7d', '30d', '90d'].filter((k) => ch[k] != null);
    let s = I.shadow(0, 0, 8.4, 2.2, 0.4) + I.box(0, 0, 0, 8.4, 2.2, 0.2, 's'), lab = '';
    ks.forEach((k, i) => {
      const v = ch[k] as number, hh = Math.max(0.35, Math.min(4, Math.abs(v) / 5)), x = 0.5 + i * 2;
      s += I.box(x, 0.5, 0.2, 1.3, 1.2, hh, v >= 0 ? 'g' : 'c');
      const p = I.P(x + 1.6, 2.0, 0);
      lab += `<text x="${p[0] - 16}" y="${p[1] + 22}" text-anchor="middle">${({ '24h': '1 day', '7d': '7 days', '30d': '30 days', '90d': '90 days' } as Record<string, string>)[k]}</text>`;
    });
    return svg(260, 200, s + lab, 'The price moves over a day, a week, a month and three months');
  },
  /** Conditions: one post for each. Checked and holds: green, with a cap. No check yet: sand. Close: ochre. Broken: a clay stump. */
  posts: (states: PostState[]) => {
    const I = iso(15, 60, 70), n = Math.max(1, states.length);
    let s = I.shadow(0, 0, n * 1.2 + 0.4, 2, 0.4) + I.box(0, 0, 0, n * 1.2 + 0.4, 2, 0.25, 's');
    states.forEach((st, i) => {
      const x = 0.5 + i * 1.2, f: Fam = st === 'ok' ? 'g' : st === 'wait' ? 's' : st === 'close' || st === 'unknown' ? 'o' : 'c';
      const post = I.box(x, 0.6, 0.25, 0.7, 0.7, st === 'broken' ? 0.4 : st === 'unknown' ? 1.1 : 2.2, f);
      s += st === 'unknown' ? `<g class="hollow">${post}</g>` : post;
      if (st === 'ok') s += I.box(x - 0.1, 0.5, 2.45, 0.9, 0.9, 0.18, 'k');
    });
    return svg(Math.min(300, 60 + 24 * n), 190, s, `${states.length} conditions, each a post`);
  },
  /** The evidence: the sources as a pile of sheets, and their claims as blocks. */
  pile: (src: number, f: number, a: number) => {
    const I = iso(16, 104, 80);
    let s = I.shadow(0, 0, 3.2, 4.2, 0.4);
    for (let i = 0; i < Math.min(src, 24); i++) s += I.box((i % 3) * 0.08, (i % 2) * 0.1, i * 0.13, 3, 4, 0.13, i % 5 === 4 ? 'o' : 's');
    const I2 = iso(16, 232, 96);
    let t = I2.shadow(0, 0, 3.4, 3.4, 0.3);
    const cells: Pt[] = [];
    for (let y = 0; y < 3; y++) for (let x = 0; x < 3; x++) cells.push([x, y]);
    const tot = Math.min(f + a, 45);
    cells.forEach(([x, y], ci) => {
      const n = Math.ceil((tot - ci) / 9);
      for (let z = 0; z < n; z++) t += I2.box(x * 1.15, y * 1.15, z * 0.85, 0.95, 0.95, 0.75, ci + z * 9 >= f ? 'c' : 'g');
    });
    return svg(290, 220, s + t, `${src} sources read and ${f + a} claims taken from them`);
  },
  /** Valuation: the low case, fair value, the price and the high case as columns. */
  cols: (vals: [string, number, Fam][]) => {
    const I = iso(16, 96, 150), mx = Math.max(...vals.map((v) => v[1]), 0.000001);
    let s = I.shadow(0, 0, 18, 2.2, 0.4) + I.box(0, 0, 0, 18, 2.2, 0.2, 's');
    const hs = vals.map((v) => Math.max(0.3, (v[1] / mx) * 6.2)), at = vals.map((_, i) => I.P(0.6 + i * 4.9 + 0.85, 1.1, 0.2 + hs[i]));
    vals.forEach(([, , f], i) => (s += `<g class="col">${I.box(0.6 + i * 4.9, 0.5, 0.2, 1.7, 1.2, hs[i], f)}</g>`));
    // Each label sits over its own column. It rises above a taller column just in front of it.
    // It also rises above the next label when the two are too wide to fit side by side (about 7.5 px for each letter).
    const top = at.map((p, i) => (i + 1 < vals.length ? Math.min(p[1], I.P(0.6 + (i + 1) * 4.9, 0.5, 0.2 + hs[i + 1])[1] + 22) : p[1]));
    const wide = (i: number) => Math.max(usd(vals[i][1]).length * 7.5, vals[i][0].length * 6);
    for (let i = vals.length - 2; i >= 0; i--) if ((wide(i) + wide(i + 1)) / 2 + 6 > at[i + 1][0] - at[i][0] && top[i] > top[i + 1] - 34) top[i] = top[i + 1] - 34;
    const lab = vals.map(([n, v], i) => `<g class="lab">${top[i] < at[i][1] - 1 ? `<path class="lead" d="M${at[i][0]},${at[i][1] - 4}V${(top[i] - 15).toFixed(1)}"/>` : ''}<text class="b" x="${at[i][0]}" y="${(top[i] - 33).toFixed(1)}" text-anchor="middle" style="font-size:13px">${usd(v)}</text><text x="${at[i][0]}" y="${(top[i] - 19).toFixed(1)}" text-anchor="middle" style="font-size:11px">${esc(n)}</text></g>`).join('');
    return svg(400, 250, s + lab, 'The low case, fair value, the price today and the high case');
  },
  tower: (parts: [string, number, Fam][], sym: string) => {
    const I = iso(18, 96, 190);
    let z = 0, s = I.shadow(0, 0, 3, 3, 0.4);
    const mids: Pt[] = [], shown = parts.filter((x) => x[1] > 0);
    for (const [, pct, f] of shown) {
      const hh = (pct / 100) * 8.2;
      s += I.box(0, 0, z, 3, 3, hh, f);
      mids.push(I.P(3, 1.5, z + hh / 2));
      z += hh;
    }
    const lx = Math.max(...mids.map((m) => m[0])) + 34, ys = column(mids.map((m) => m[1]), 38);
    // Each label has a pin on its layer, a leader, a swatch in the layer's tone, then the share and the words.
    const lab = shown.map(([n, pct, f], i) => `<g class="lab"><circle class="pin" cx="${mids[i][0] - 1}" cy="${mids[i][1]}" r="2"/>${leader(mids[i][0] + 2, mids[i][1], lx - 6, ys[i])}<g class="f-${f}"><rect class="r" x="${lx}" y="${(ys[i] - 10).toFixed(1)}" width="10" height="10"/></g><text class="b" x="${lx + 15}" y="${(ys[i] - 1).toFixed(1)}">${pct.toFixed(1)}%</text><text x="${lx + 15}" y="${(ys[i] + 13).toFixed(1)}">${esc(n)}</text></g>`).join('');
    return svg(300, 250, s + lab, 'Who holds ' + sym);
  },
  crowd: (n: number) => {
    const I = iso(15, 150, 30);
    let s = I.shadow(0, 0, 7.5, 5, 0.4) + I.box(0, 0, 0, 7.5, 5, 0.2, 's');
    const spots: Pt[] = [];
    for (let y = 0; y < 3; y++) for (let x = 0; x < 5; x++) spots.push([0.9 + x * 1.4 + (y % 2) * 0.5, 0.9 + y * 1.5]);
    const shown = spots.slice(0, Math.max(2, Math.min(15, n))), on = Math.min(7, shown.length - 1);
    shown.forEach(([x, y], i) => {
      const f: Fam = i === on ? 'g' : 's';
      s += I.cyl(x, y, 0.2, 0.42, 1.0, f) + I.cyl(x, y, 1.25, 0.3, 0.42, f === 'g' ? 'g' : 'k');
    });
    return svg(300, 190, s, 'Members, with the one online in green');
  },
  /** Yours: a wallet with one coin. */
  wallet: () => {
    const I = iso(13, 62, 34);
    return svg(120, 110, I.shadow(0, 0, 5, 3.4, 0.4) + I.box(0, 0, 0, 5, 3.4, 2.2, 'k') + I.box(3.3, 1.0, 2.2, 1.4, 1.4, 0.12, 'o') + I.cyl(1.7, 1.7, 2.2, 0.95, 0.3, 'g'), 'A wallet');
  },
  shield: (ok: boolean) =>
    `<svg width="40" height="44" viewBox="0 0 40 44" aria-hidden="true"><path d="M23,7l14,5v11c0,9 -6,15 -14,18c-8,-3 -14,-9 -14,-18v-11z" fill="var(--i-shadow)"/><path d="M19,3l14,5v11c0,9 -6,15 -14,18c-8,-3 -14,-9 -14,-18v-11z" fill="var(--${ok ? 'g' : 'c'}-l)" stroke="var(--i-line)"/><path d="M19,3l14,5v11c0,9 -6,15 -14,18z" fill="var(--${ok ? 'g' : 'c'}-r)" stroke="var(--i-line)"/>${ok ? '<path d="M12,19l5,5l9,-10" fill="none" stroke="var(--on-green)" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"/>' : ''}</svg>`
};

/* ---------- flat charts: these use the page's own tokens, not the illustration tones ---------- */

/** A half-circle dial from 0 to 100. */
export function dial(pct: number, big: string, cap: string, tone: 'ink' | 'green' | 'amber-line' = 'ink') {
  const r = 46, cx = 56, cy = 56, a = Math.PI * (1 - Math.max(0, Math.min(100, pct)) / 100), x = cx + r * Math.cos(a), y = cy - r * Math.sin(a);
  return `<svg class="dial" viewBox="0 0 112 78" role="img" aria-label="${esc(cap + ': ' + big)}"><path d="M10,56A46,46 0 0 1 102,56" fill="none" stroke="var(--sunk)" stroke-width="12"/><path d="M10,56A46,46 0 0 1 102,56" fill="none" stroke="var(--rule-2)" stroke-width="12" stroke-dasharray="1 13.45"/><path d="M10,56A46,46 0 0 1 ${x.toFixed(1)},${y.toFixed(1)}" fill="none" stroke="var(--${tone})" stroke-width="12"/><text x="56" y="54" text-anchor="middle" font-size="22" font-weight="700">${esc(big)}</text><text class="cap" x="56" y="72" text-anchor="middle">${esc(cap.toUpperCase())}</text></svg>`;
}
/** One quiet line. */
export function spark(vs: number[], w: number, hh: number) {
  if (vs.length < 2) return '';
  const mn = Math.min(...vs), mx = Math.max(...vs);
  const X = (i: number) => ((i / (vs.length - 1)) * (w - 6) + 3).toFixed(1), Y = (v: number) => (hh - 4 - ((v - mn) / (mx - mn || 1)) * (hh - 8)).toFixed(1);
  return `<svg viewBox="0 0 ${w} ${hh}" width="100%" height="${hh}" preserveAspectRatio="none" aria-hidden="true"><polyline points="${vs.map((v, i) => X(i) + ',' + Y(v)).join(' ')}" fill="none" stroke="var(--ink)" stroke-width="1.6" vector-effect="non-scaling-stroke"/></svg>`;
}
/** The call: the possible end of the coin against its benchmark, and the band for "within". */
export function bandViz(band: number, sym: string, bench: string, said: 'within' | 'ahead' | 'behind' | string = 'within', ended: number | null = null) {
  const W = 360, b = Math.max(1, Math.min(18, band)), X = (p: number) => 180 + p * 8, B = esc(bench);
  const side = said === 'ahead' || said === 'behind' ? said : null;
  const zone = side === 'behind' ? [20, X(-b) - 20] : side === 'ahead' ? [X(b), 340 - X(b)] : [X(-b), b * 16];
  // After the week, a dot marks where the coin ended against the benchmark. A result off the scale sits at its end.
  const over = ended != null;
  const endAt = over ? `. It ended ${Math.abs(ended) < 0.05 ? `level with ${bench}` : `${Math.abs(ended).toFixed(1)}% ${ended > 0 ? 'ahead of' : 'behind'} ${bench}`}` : '';
  const dot = over ? `<circle cx="${X(Math.max(-19, Math.min(19, ended))).toFixed(1)}" cy="27" r="5.5" fill="var(--ink)" stroke="var(--sheet)" stroke-width="2"/>` : '';
  const right = over ? 'was right if' : 'is right if', ends = over ? 'ended' : 'ends';
  const label = (side ? `The call ${right} ${sym} ${ends} the week more than ${band}% ${side === 'ahead' ? 'ahead of' : 'behind'} ${bench}'s move` : `The call ${right} ${sym} ${ends} the week within ${band}% of ${bench}'s move, up or down`) + endAt;
  const on = 'font-weight="700" fill="var(--ink)"', off = 'fill="var(--ink-3)"';
  // Each letter of an edge's words is about 7 px wide. The words stay on their side of the middle and inside the picture.
  const lw = `${band}% worse`.length * 7, rw = `${band}% better`.length * 7;
  const le = Math.max(lw + 4, Math.min(X(-b) - 6, 172)), rs = Math.min(W - 4 - rw, Math.max(X(b) + 6, 188));
  const tick = (ex: number, tx: number) => (Math.abs(ex - tx) > 6 ? `<path class="lead" d="M${ex},40L${tx},47"/>` : '');
  return `<svg viewBox="0 -3 ${W} 67" role="img" aria-label="${esc(label)}"><rect x="20" y="20" width="320" height="14" rx="2" fill="var(--sunk)" stroke="var(--rule-2)"/><rect x="${zone[0]}" y="16" width="${zone[1]}" height="22" rx="3" fill="var(--green)" stroke="var(--i-line)"/><line x1="180" y1="16" x2="180" y2="40" stroke="${side ? 'var(--ink-3)' : 'var(--on-green)'}" stroke-width="2"/><text x="180" y="11" text-anchor="middle" font-size="11.5" ${side ? off : on}>Level with ${B}</text>${tick(X(-b), le - 2)}${tick(X(b), rs + 2)}<text x="${le}" y="58" text-anchor="end" font-size="11.5" fill="var(--ink-3)">${band}% worse</text><text x="${rs}" y="58" font-size="11.5" fill="var(--ink-3)">${band}% better</text><text x="20" y="11" font-size="11.5" ${side === 'behind' ? on : off}>Behind ${B}</text><text x="340" y="11" text-anchor="end" font-size="11.5" ${side === 'ahead' ? on : off}>Ahead of ${B}</text>${dot}</svg>`;
}
export type Way = { name: string; chance: number; move: number };
/** Three curves from today to the end of the period. A more likely case has a thicker curve. The level band is shaded. */
export function fanViz(ways: Way[], o: { band: number | null; days: number; bench: string; from: string; to: string; narrow: boolean }) {
  const nar = o.narrow, x0 = nar ? 8 : 46, x1 = nar ? 196 : 356, hx = (x1 - x0) / 2;
  const inBand = (m: number) => o.band != null && m !== 0 && Math.abs(m) <= o.band;
  const endWord = (m: number) => (m === 0 ? 'level with ' + o.bench : (inBand(m) ? 'level, ' : '') + Math.abs(m) + '% ' + (m > 0 ? 'ahead' : 'behind'));
  const from = (nar ? '' : 'Today, ') + o.from, to = (nar ? '' : o.days + ' days on, ') + o.to, key = o.band != null ? 'Level: within ' + o.band + '% of ' + o.bench + "'s move, up or down" : '';
  // At every width, the band's key has its own line under the dates.
  const H = 250 + (key ? 24 : 0), W = Math.max(nar ? 350 : 520, Math.ceil(x1 + 31 + Math.max(...ways.map((w) => endWord(w.move).length)) * 7.2 + 4)), ax = 242;
  const top = Math.max(40, ...ways.map((w) => Math.abs(w.move))), k = 100 / top, Y = (m: number) => 122 - m * k;
  const col: Record<string, string> = { bull: 'var(--green)', base: 'var(--ink)', bear: 'var(--red-solid)' }, B = esc(o.bench);
  // The end labels stay 46 px apart, top to top. Two close labels move apart in both directions, each tied to its dot.
  const ly = column(ways.map((w) => Y(w.move)), 46, 24, 204);
  return `<svg viewBox="0 0 ${W} ${H}" role="img" aria-label="${esc(`Three ways the next ${o.days} days could go against ${o.bench}`)}">${o.band != null ? `<rect x="${x0}" y="${Y(o.band)}" width="${x1 - x0}" height="${(o.band * 2 * k).toFixed(1)}" fill="var(--sunk)"/>` : ''}<line x1="${x0}" y1="${Y(0)}" x2="${x1}" y2="${Y(0)}" stroke="var(--ink-3)" stroke-dasharray="2 4"/>${[...ways]
    .sort((a, b) => a.chance - b.chance)
    .map((w) => `<path d="M${x0},${Y(0)}C${x0 + hx},${Y(0)} ${x1 - hx},${Y(w.move)} ${x1},${Y(w.move)}" fill="none" stroke="${col[w.name] ?? 'var(--ink)'}" stroke-width="${(2 + w.chance / 7).toFixed(1)}" stroke-linecap="round"/>`)
    .join('')}${key ? `<g class="key"><rect x="${x0}" y="${H - 17}" width="12" height="8" fill="var(--sunk)" stroke="var(--ink-3)" stroke-width="0.75"/><text x="${x0 + 18}" y="${H - 8}" font-size="12.5" fill="var(--ink-3)">${key}</text></g>` : ''}${ways
    .map((w, i) => `<circle cx="${x1}" cy="${Y(w.move)}" r="6" fill="${col[w.name] ?? 'var(--ink)'}" stroke="var(--sheet)" stroke-width="2"/><g class="lab">${Math.abs(ly[i] - Y(w.move)) > 6 ? `<line x1="${x1 + 7}" y1="${Y(w.move)}" x2="${x1 + 12}" y2="${ly[i] + 2}" stroke="var(--ink-3)" stroke-width="1"/>` : ''}<rect x="${x1 + 14}" y="${ly[i] - 10}" width="12" height="4" rx="1" fill="${col[w.name] ?? 'var(--ink)'}"/><text x="${x1 + 31}" y="${ly[i] - 2}" font-size="20" font-weight="700" fill="var(--ink)">${w.chance}%</text><text x="${x1 + 31}" y="${ly[i] + 14}" font-size="13" fill="var(--ink-2)">${esc(endWord(w.move))}</text></g>`)
    .join('')}<circle cx="${x0}" cy="${Y(0)}" r="5" fill="var(--ink)"/><text x="${x0}" y="${ax}" font-size="13" fill="var(--ink-3)">${esc(from)}</text><text x="${x1}" y="${ax}" text-anchor="end" font-size="13" fill="var(--ink-3)">${esc(to)}</text></svg>`;
}
/** The price over one period, with the band where a condition breaks, if known. */
export function priceChart(pts: { t: number; v: number }[], o: { sym: string; period: string; floor: number | null; label: (t: number) => string }) {
  if (pts.length < 2) return '';
  const W = 760, H = 250, l = 8, t = 14, b = 26, vs = pts.map((p) => p.v);
  const mn = Math.min(...vs, o.floor ?? Infinity) * 0.97, mx = Math.max(...vs, o.floor ?? -Infinity) * 1.02;
  const r = 16 + Math.max(...[mx, mn].map((v) => usd(v).length)) * 7.4;
  const X = (i: number) => l + (i / (pts.length - 1)) * (W - l - r), Y = (v: number) => t + ((mx - v) / (mx - mn || 1)) * (H - t - b);
  const last = pts[pts.length - 1], up = last.v >= pts[0].v, tk = [mx - (mx - mn) * 0.06, (mx + mn) / 2, mn + (mx - mn) * 0.06];
  const fl = o.floor;
  return `<svg viewBox="0 0 ${W} ${H}" role="img" aria-label="${esc(`${o.sym} price over ${o.period}`)}">${tk.map((v) => `<line x1="${l}" x2="${W - r}" y1="${Y(v).toFixed(1)}" y2="${Y(v).toFixed(1)}" stroke="var(--rule)"/><text class="ax" x="${W - r + 8}" y="${(Y(v) + 4).toFixed(1)}">${usd(v)}</text>`).join('')}${
    fl != null && fl > mn ? `<rect x="${l}" y="${Y(fl).toFixed(1)}" width="${W - l - r}" height="${(H - b - Y(fl)).toFixed(1)}" fill="var(--amber-wash)"/><line x1="${l}" x2="${W - r}" y1="${Y(fl).toFixed(1)}" y2="${Y(fl).toFixed(1)}" stroke="var(--amber-line)" stroke-dasharray="5 4"/><text class="fl" x="${l + 6}" y="${(Y(fl) - 6 < t + 12 ? Y(fl) + 16 : Y(fl) - 6).toFixed(1)}">A condition breaks below ${usd(fl)}</text>` : ''
  }<polyline points="${pts.map((p, i) => X(i).toFixed(1) + ',' + Y(p.v).toFixed(1)).join(' ')}" fill="none" stroke="var(--ink)" stroke-width="1.8" stroke-linejoin="round"/><circle cx="${X(pts.length - 1).toFixed(1)}" cy="${Y(last.v).toFixed(1)}" r="5" fill="var(--${up ? 'green' : 'red-solid'})" stroke="var(--sheet)" stroke-width="2"/><text class="ax" x="${l}" y="${H - 6}">${esc(o.label(pts[0].t))}</text><text class="ax" x="${(W - r + l) / 2}" y="${H - 6}" text-anchor="middle">${esc(o.label(pts[pts.length >> 1].t))}</text><text class="ax" x="${W - r}" y="${H - 6}" text-anchor="end">${esc(o.label(last.t))}</text></svg>`;
}
