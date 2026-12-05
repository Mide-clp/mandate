/**
 * The film's choreography: every moving part of the workshop (kit/world.ts, kit/stations) and the three close-ups
 * (kit/close) keyed on the script's clock (script.ts), chapter by chapter. One focal action at a time: the camera
 * settles before a part moves, a part finishes before the next begins, and secondary motion (a blink, a nod, a
 * belt's slats) supports the main one rather than competing with it. Things that travel ease in and out; things that
 * land overshoot a little and settle (follow-through); a stamp or a coin squashes as it lands.
 * Camera: two tracks, cam-c (the centre, as a translate) and cam-z (the zoom), so a pan and a zoom ease together and
 * the point being framed travels in a straight line.
 */
import { Timeline, type Ease } from './motion';
import { P, type Pt } from '../kit/iso';
import { STOPS, ST, CAMS, HUB_BOARD, TUBE, beltById, beltShift, type Stop, type CamId, type StationId } from '../kit/world';
import { DEVIL, STRIKE, REVIEWER, STAMP, YOU, BUTTONS, HOVER, PRESS, ik, type Rig } from '../kit/close/rig';
import { LENGTH } from './script';
import { GATE_UP } from '../kit/things/SignoffGate.svelte';

/** The stage's own size: a 16:9 view the camera frames into (a phone crops it to a square from the middle). */
export const VIEW = { w: 1600, h: 900 };
/** The close-up card, in view units, centred. */
export const CARD = { w: 900, h: 600 };

const tl = new Timeline(LENGTH);
const S = (s: Stop): Pt => P(...STOPS[s]);
const L = (st: StationId, x: number, y: number, z = 0): Pt => { const [a, b, c] = ST[st]; return P(a + x, b + y, c + z); };
const xy = ([x, y]: Pt) => ({ x: +x.toFixed(2), y: +y.toFixed(2) });

// The camera.
function cam(t: number, id: CamId, e: Ease = 'io') {
  const c = CAMS[id];
  tl.key('cam-c', t, { x: -c.x, y: -c.y }, e).key('cam-z', t, { s: +(VIEW.w / c.w).toFixed(4) }, e);
}
// A coin (hero, bad, n1-n3) to a point.
const go = (k: string, t: number, p: Pt, e: Ease = 'io', extra = {}) => tl.key(k, t, { ...xy(p), ...extra }, e);
// A belt's slats, moved the same distance as what it carries, in the same time and with the same easing.
const ran: Record<string, number> = {};
function run(id: string, t0: number, t1: number, d: number, e: Ease = 'io') {
  const b = beltById(id), u0 = ran[id] ?? 0, u1 = u0 + d;
  tl.key(`${id}-run`, t0, xy(beltShift(b, u0)), e).key(`${id}-run`, t1, xy(beltShift(b, u1)), 'lin');
  ran[id] = u1;
}
// A pop: appear with a little overshoot.
const pop = (k: string, t: number, d = 0.4) => tl.key(k, t, { o: 0, s: 0.5 }, 'back').key(k, t + d, { o: 1, s: 1 }, 'io');
const hide = (k: string, t: number, d = 0.3) => tl.key(k, t, { o: 1 }, 'io').key(k, t + d, { o: 0 }, 'io');
const show = (k: string, t: number, d = 0.3) => tl.key(k, t, { o: 0 }, 'io').key(k, t + d, { o: 1 }, 'io');
// A blink: the eyes close for a moment.
const blink = (k: string, t: number) => tl.key(`${k}-eyes`, t, { sy: 1 }, 'in').key(`${k}-eyes`, t + 0.07, { sy: 0.1 }, 'out').key(`${k}-eyes`, t + 0.16, { sy: 1 }, 'io');
// A change of face: the second mood takes over.
const face = (k: string, t: number, second = true) => {
  tl.key(`${k}-m1`, t, { o: second ? 1 : 0 }).key(`${k}-m1`, t + 0.15, { o: second ? 0 : 1 });
  tl.key(`${k}-m2`, t, { o: second ? 0 : 1 }).key(`${k}-m2`, t + 0.15, { o: second ? 1 : 0 });
};
// A nod: down, back past level, settle (follow-through).
const nod = (k: string, t: number, a = 6) => tl.keys(`${k}-head`, [[t, { r: 0 }, 'io'], [t + 0.25, { r: a }, 'io'], [t + 0.55, { r: -a * 0.3 }, 'io'], [t + 0.8, { r: 0 }]]);
// A jointed arm's hand to (x, y): both joints, and the wrist kept upright when it holds a tool.
function reach(k: string, r: Rig, t: number, p: [number, number], e: Ease = 'io', wrist = false) {
  const [a1, a2] = ik(r, p[0], p[1]);
  tl.key(`${k}-up`, t, { r: a1 }, e).key(`${k}-fore`, t, { r: a2 }, e);
  if (wrist) tl.key(`${k}-wrist`, t, { r: -(a1 + a2) }, e);
}

/* -------- 1. A coin is listed (0 to 10) -------- */
cam(0, 'all'); cam(0.6, 'all'); cam(3.0, 'dock'); cam(3.4, 'dock'); cam(4.3, 'hopper'); cam(5.0, 'hopper'); cam(5.8, 'landing'); cam(6.9, 'landing');
for (let i = 1; i <= 3; i++) {
  const t = 2.2 + (i - 1) * 0.25;
  tl.keys(`dish${i}`, [[0, { r: 0 }], [t, { r: 0 }, 'io'], [t + 0.3, { r: 5 }, 'io'], [t + 0.8, { r: -8 }, 'io'], [t + 1.2, { r: 0 }]]);
  tl.keys(`wave${i}`, [[0, { o: 0, s: 0.7 }], [t + 0.5, { o: 0, s: 0.7 }, 'out'], [t + 1.1, { o: 1, s: 1 }, 'io'], [t + 2.2, { o: 0.15, s: 1.15 }], [t + 2.4, { o: 0.9, s: 1 }, 'io'], [t + 3.4, { o: 0.75, s: 1 }]]);
}
// Noise: three pale coins out of the hopper's front, down the short chute, into the bin.
const noise = (k: string, t: number) => {
  tl.key(k, 0, { ...xy(L('dock', -35, 14, 38)), o: 0, s: 0.6 });
  tl.key(k, t, { ...xy(L('dock', -35, 14, 38)), o: 0, s: 0.6 }, 'back');
  tl.key(k, t + 0.3, { ...xy(L('dock', -35, 16, 36)), o: 1, s: 1 }, 'in');
  tl.key(k, t + 0.8, { ...xy(L('dock', -35, 32, 28)), o: 1, s: 1 }, 'in');
  tl.key(k, t + 1.1, { ...xy(L('dock', -38, 46, 22)), o: 1, s: 1 }, 'in');
  tl.key(k, t + 1.3, { ...xy(L('dock', -38, 48, 14)), o: 0, s: 0.8 });
};
noise('n1', 3.4); noise('n2', 3.9); noise('n3', 4.4);
// The coin worth following: the hatch opens, it pops out, slides down, lands with a squash, and sparkles.
tl.keys('hatch', [[0, { r: 0 }], [4.9, { r: 0 }, 'out'], [5.1, { r: -70 }, 'io'], [6.0, { r: -70 }, 'io'], [6.4, { r: 0 }]]);
go('hero', 0, S('chute'), 'back', { o: 0, s: 0.5, sx: 1, sy: 1 });
go('hero', 5.0, S('chute'), 'back', { o: 0, s: 0.5 });
go('hero', 5.3, S('chute'), 'in', { o: 1, s: 1 });
go('hero', 5.8, S('slide'), 'in');
go('hero', 6.05, S('landed'), 'out', { sx: 1, sy: 1 });
tl.key('hero', 6.12, { sx: 1.12, sy: 0.84 }, 'out').key('hero', 6.3, { sx: 0.96, sy: 1.05 }, 'io').key('hero', 6.45, { sx: 1, sy: 1 });
tl.keys('hero-spark', [[0, { o: 0, s: 0.4, r: -30 }], [6.1, { o: 0, s: 0.4, r: -30 }, 'back'], [6.6, { o: 1, s: 1, r: 0 }]]);
// The spotlight: the lamp tips back (anticipation), swings to the coin and overshoots a little; its light comes up.
tl.keys('lamp', [[0, { r: 0 }], [5.4, { r: 0 }, 'io'], [5.7, { r: -8 }, 'io'], [6.3, { r: 6 }, 'io'], [6.6, { r: 4 }]]);
tl.keys('spot', [[0, { o: 0 }], [6.0, { o: 0 }, 'io'], [6.6, { o: 1 }]]);
// The lookout sees it: a blink, the arm comes up to point (a little anticipation back first), a grin.
blink('scout', 4.2);
tl.keys('scout-armN', [[0, { r: 0 }], [5.6, { r: 0 }, 'io'], [5.8, { r: 8 }, 'io'], [6.2, { r: -62 }, 'io'], [6.4, { r: -56 }, 'io'], [7.6, { r: -56 }, 'io'], [8.2, { r: 0 }]]);
face('scout', 6.3);
// Off it goes: along the dock belt and up the ramp, the camera following.
go('hero', 7.0, S('landed'), 'in'); run('b-dock', 7.0, 7.9, 64, 'in'); go('hero', 7.9, S('dockEnd'), 'lin');
run('b-ramp1', 7.9, 9.4, 106, 'out'); go('hero', 9.4, S('rampTop'), 'out');
cam(10.2, 'check');

/* -------- 2. Safety checks and a quick screen (10 to 22) -------- */
run('b-check', 9.9, 11.0, 80, 'io'); go('hero', 9.9, S('rampTop')); go('hero', 11.0, S('arch'));
cam(10.4, 'check'); cam(11.4, 'arch');
// The scan sweeps down; the three lamps light green one by one; the inspector ticks each off.
const scan = (t: number) => tl.keys('scan', [[t, { y: 0, o: 0 }, 'out'], [t + 0.15, { y: 0, o: 1 }, 'io'], [t + 1.3, { y: 54, o: 1 }, 'io'], [t + 1.5, { y: 54, o: 0 }], [t + 1.6, { y: 0, o: 0 }]]);
tl.key('scan', 0, { y: 0, o: 0 });
scan(11.4);
for (let i = 1; i <= 3; i++) {
  pop(`chk${i}-g`, 11.6 + i * 0.35, 0.3);
  tl.key(`chk${i}-g`, 0, { o: 0, s: 0.5 });
  tl.keys('insp-armN', [[11.55 + i * 0.35, { r: 0 }, 'io'], [11.7 + i * 0.35, { r: -7 }, 'io'], [11.85 + i * 0.35, { r: 0 }]]);
}
blink('insp', 10.8);
// On to the lens; the lamps reset; a second coin comes up behind and fails the third check.
for (let i = 1; i <= 3; i++) hide(`chk${i}-g`, 13.6, 0.3);
run('b-check', 13.6, 14.6, 90, 'io'); go('hero', 13.6, S('arch')); go('hero', 14.6, S('lens'));
go('bad', 0, S('rampTop'), 'io', { o: 0 }); go('bad', 13.4, S('rampTop'), 'io', { o: 0 });
go('bad', 13.6, S('rampTop'), 'io', { o: 1 }); go('bad', 14.6, S('arch'), 'io', { o: 1 });
cam(13.6, 'arch'); cam(14.4, 'check');
scan(14.7);
pop('chk1-g', 14.9, 0.3); pop('chk2-g', 15.25, 0.3);
tl.key('chk3-r', 0, { o: 0, s: 0.5 }); pop('chk3-r', 15.6, 0.3);
tl.keys('chk3-r', [[16.0, { o: 1 }, 'io'], [16.12, { o: 0.3 }, 'io'], [16.25, { o: 1 }, 'io'], [16.37, { o: 0.3 }, 'io'], [16.5, { o: 1 }]]);
face('insp', 15.8); nod('insp', 15.9, -5);
// The reject arm shoves it off the belt into the bin.
run('b-check', 16.0, 16.6, 45, 'io'); go('bad', 16.0, S('arch')); go('bad', 16.6, S('trap'), 'out');
const push = xy(P(0, 26, 0));
tl.keys('push', [[0, { x: 0, y: 0 }], [16.6, { x: 0, y: 0 }, 'back'], [16.95, push, 'io'], [17.4, push, 'io'], [17.8, { x: 0, y: 0 }]]);
go('bad', 16.75, S('trap'), 'out');
go('bad', 17.05, L('check', 1, 30, 52), 'in', { o: 1, s: 1 });
go('bad', 17.35, L('check', 1, 40, 26), 'io', { o: 0, s: 0.85 });
for (const i of [1, 2]) hide(`chk${i}-g`, 17.6, 0.3);
hide('chk3-r', 17.6, 0.3);
face('insp', 18.0, false);
// The quick screen: the lens swings over the coin, overshoots, settles, sweeps; one grade lights; it swings away.
tl.keys('lens', [[0, { r: -38 }], [17.7, { r: -38 }, 'io'], [18.5, { r: 4 }, 'io'], [18.75, { r: -1.5 }, 'io'], [18.95, { r: 0 }, 'io'],
  [19.2, { r: 0 }, 'io'], [19.6, { r: 5 }, 'io'], [20.0, { r: -3 }, 'io'], [20.3, { r: 0 }, 'io'], [21.0, { r: 0 }, 'io'], [21.7, { r: -38 }]]);
cam(17.6, 'lens');
for (let i = 1; i <= 3; i++) tl.key(`grade${i}`, 0, { o: 0, s: 0.5 });
pop('grade1', 20.3, 0.35);
// Down the long belt to the hub.
// It stops at the sign-off post: the barrier is down until you say Research this; the lamp goes green, the arm
// lifts, and the coin rides on to the hub.
run('b-up', 21.4, 22.3, 165, 'io'); go('hero', 21.4, S('lens')); go('hero', 21.55, S('checkOut'), 'lin');
go('hero', 22.3, S('signoff'), 'out'); go('hero', 22.85, S('signoff'), 'io');
tl.key('so-lamp', 0, { o: 0 }).key('so-lamp', 22.35, { o: 0 }, 'out').key('so-lamp', 22.5, { o: 1 });
tl.key('so-bar', 0, { r: 0 }).key('so-bar', 22.45, { r: 0 }, 'io').key('so-bar', 22.8, { r: GATE_UP['-x'] + 4 }, 'back').key('so-bar', 22.95, { r: GATE_UP['-x'] }, 'io')
  .key('so-bar', 23.9, { r: GATE_UP['-x'] }, 'io').key('so-bar', 24.4, { r: 0 }, 'io');
tl.key('so-lamp', 23.9, { o: 1 }, 'io').key('so-lamp', 24.3, { o: 0 });
run('b-up', 22.85, 23.6, 82, 'io'); go('hero', 23.6, S('hubIn'), 'io');
cam(21.4, 'lens'); cam(22.3, 'signoff'); cam(23.8, 'hub');

/* -------- 3. The deep dive (22 to 35) -------- */
run('b-in', 23.6, 24.6, 130, 'out'); go('hero', 24.6, P(380, -392, 10 + 15), 'out'); go('hero', 24.9, S('table'), 'out');
tl.key('hero', 25.0, { sx: 1, sy: 1 }, 'out').key('hero', 25.1, { sx: 1.08, sy: 0.9 }, 'out').key('hero', 25.3, { sx: 1, sy: 1 });
tl.keys('meter', [[0, { y: 30 }], [25.0, { y: 30 }, 'io'], [34.0, { y: 8 }]]);
// Each researcher in turn: their tool moves, then their claim flies up to the board.
const B = HUB_BOARD;
const pinned = (i: number) => { const [u, v] = B.slots[i]; return L('hub', B.x + u + 9, B.y, B.top - v - 7); };
const from = [L('hub', -90, 30, 70), L('hub', -78, -64, 80), L('hub', 86, -64, 70), L('hub', -86, 76, 46)];
const card = (i: number, t: number) => {
  const p = pinned(i), f = from[i], off = { x: +(f[0] - p[0]).toFixed(1), y: +(f[1] - p[1]).toFixed(1) };
  tl.keys(`card${i + 1}`, [[0, { ...off, o: 0, s: 0.4 }], [t, { ...off, o: 0, s: 0.4 }, 'out'], [t + 0.15, { ...off, o: 1, s: 0.6 }, 'io'], [t + 0.85, { x: 0, y: -4, o: 1, s: 1.05 }, 'out'], [t + 1.0, { x: 0, y: 0, o: 1, s: 1 }]]);
};
tl.keys('lensm', [[0, { r: 0 }], [25.2, { r: 0 }, 'io'], [25.6, { r: -14 }, 'io'], [26.0, { r: 8 }, 'io'], [26.3, { r: 0 }]]);
card(0, 26.1);
for (let i = 1; i <= 3; i++) { tl.key(`bub${i}`, 0, { o: 0, s: 0.4 }); pop(`bub${i}`, 26.6 + i * 0.22, 0.35); }
card(1, 27.3);
tl.keys('blk', [[0, { y: 0 }], [27.6, { y: 0 }, 'out'], [27.95, { y: -12 }, 'io'], [28.2, { y: -10 }, 'in'], [28.45, { y: 1.5 }, 'out'], [28.6, { y: 0 }]]);
card(2, 28.2);
tl.keys('tap', [[0, { o: 1 }], [28.2, { o: 1 }], [28.3, { o: 0 }], [28.5, { o: 1 }], [28.7, { o: 0 }], [28.9, { o: 1 }]]);
card(3, 28.6);
blink('mkt', 25.0); blink('soc', 27.9); blink('wal', 26.6); blink('prj', 27.2);
// The devil's advocate raises the pen: the camera closes on the board, and the close-up opens out of it.
tl.keys('dev-armN', [[0, { r: 0 }], [28.5, { r: 0 }, 'io'], [28.8, { r: 12 }, 'io'], [29.2, { r: -16 }]]);
face('dev', 28.9);
cam(24.8, 'hub'); cam(28.3, 'hub'); cam(29.4, 'board');
// The close-up card, and the page dimming behind it.
const card3 = (t0: number, t1: number) => {
  tl.key('vig', t0, { o: 0, s: 0.18 }, 'out').key('vig', t0 + 0.6, { o: 1, s: 1 }, 'io').key('vig', t1, { o: 1, s: 1 }, 'in').key('vig', t1 + 0.5, { o: 0, s: 0.18 });
  tl.key('vdim', t0, { o: 0 }, 'io').key('vdim', t0 + 0.5, { o: 1 }, 'io').key('vdim', t1, { o: 1 }, 'io').key('vdim', t1 + 0.5, { o: 0 });
};
tl.key('vig', 0, { o: 0, s: 0.18 }); tl.key('vdim', 0, { o: 0 });
card3(29.0, 34.5);
tl.key('v1', 0, { o: 1 }); tl.key('v2', 0, { o: 0 }); tl.key('v3', 0, { o: 0 });
// Close-up 1: the objection.
reach('v1d', DEVIL, 0, STRIKE.rest, 'io', true);
reach('v1d', DEVIL, 29.6, STRIKE.rest, 'out', true);
reach('v1d', DEVIL, 30.05, STRIKE.lift, 'in', true);
reach('v1d', DEVIL, 30.3, STRIKE.from, 'io', true);
reach('v1d', DEVIL, 30.75, STRIKE.to, 'out', true);
reach('v1d', DEVIL, 31.3, [360, 160], 'io', true);
tl.keys('v1-strike', [[0, { dash: 1 }], [30.3, { dash: 1 }, 'io'], [30.75, { dash: 0 }]]);
tl.key('v1-bub', 0, { o: 0, s: 0.4 }); pop('v1-bub', 29.95, 0.4);
tl.key('v1-x', 0, { o: 0, s: 0.4 }); pop('v1-x', 30.85, 0.35);
face('v1d', 30.85); face('v1w', 30.95);
tl.keys('v1w-head', [[0, { r: 0 }], [30.95, { r: 0 }, 'out'], [31.15, { r: -7 }, 'io'], [31.6, { r: 2 }, 'io'], [31.9, { r: 0 }]]);
tl.key('v1-tick', 0, { o: 0, s: 0.4 }); pop('v1-tick', 31.6, 0.35);
face('v1m', 31.7); nod('v1m', 31.75, 5);
blink('v1w', 29.9); blink('v1m', 30.4); blink('v1d', 29.5);
// Close-up 2: the final review, crossfaded in the same card.
hide('v1', 32.15, 0.35); show('v2', 32.15, 0.35);
reach('v2r', REVIEWER, 0, STAMP.up, 'io', true);
reach('v2r', REVIEWER, 32.6, STAMP.up, 'out', true);
reach('v2r', REVIEWER, 32.95, [STAMP.up[0] - 2, STAMP.up[1] - 8], 'in', true);
reach('v2r', REVIEWER, 33.2, STAMP.down, 'out', true);
tl.keys('v2-squash', [[0, { sx: 1, sy: 1 }], [33.2, { sx: 1, sy: 1 }, 'out'], [33.28, { sx: 1.14, sy: 0.84 }, 'io'], [33.45, { sx: 0.97, sy: 1.04 }, 'io'], [33.6, { sx: 1, sy: 1 }]]);
tl.key('v2-seal', 0, { o: 0, s: 0.6 }); tl.key('v2-seal', 33.2, { o: 0, s: 0.6 }, 'back').key('v2-seal', 33.3, { o: 1, s: 1.1 }, 'io').key('v2-seal', 33.6, { o: 1, s: 1 });
reach('v2r', REVIEWER, 33.65, STAMP.down, 'out', true);
reach('v2r', REVIEWER, 34.05, STAMP.up, 'io', true);
face('v2r', 33.75); nod('v2r', 33.8, 4); blink('v2r', 32.5);

/* -------- 4. The rating (35 to 45) -------- */
run('b-hub', 34.6, 35.9, 192, 'in'); go('hero', 34.6, S('table')); go('hero', 34.75, P(410, -420, 25), 'lin'); go('hero', 35.9, S('hubOut'), 'lin');
run('b-ramp2', 35.9, 36.5, 53, 'lin'); go('hero', 36.5, S('rateIn'), 'lin');
run('b-rate', 36.5, 37.1, 51, 'out'); go('hero', 37.1, S('lectern'), 'out');
cam(34.6, 'board'); cam(35.2, 'hub', 'in'); cam(37.0, 'rating', 'out');
tl.keys('rev-armN', [[0, { r: 0 }], [37.2, { r: 0 }, 'io'], [37.6, { r: -10 }, 'io'], [38.0, { r: 0 }], [39.7, { r: 0 }, 'io'], [40.1, { r: -46 }, 'io'], [40.3, { r: -40 }, 'io'], [42.6, { r: -40 }, 'io'], [43.1, { r: 0 }]]);
blink('rev', 37.0);
// The needle: from empty, past the mark, back, and settling (follow-through).
tl.keys('needle', [[0, { r: -90 }], [38.0, { r: -90 }, 'io'], [38.9, { r: 40 }, 'io'], [39.3, { r: 12 }, 'io'], [39.65, { r: 25 }, 'io'], [39.95, { r: 21.6 }]]);
for (let i = 1; i <= 10; i++) tl.key(`c${i}`, 0, { o: 0, s: 0.5 });
for (let i = 1; i <= 6; i++) pop(`c${i}`, 40.4 + (i - 1) * 0.42, 0.3);
face('rev', 43.2); nod('rev', 43.3, 4);
// Into the tube.
go('hero', 43.6, S('lectern'), 'io'); go('hero', 44.2, S('tubeIn'), 'io');
const tubeT = [44.2, 44.7, 45.0, 46.4, 46.75, 47.15];
TUBE.forEach((p, i) => go('hero', tubeT[i], P(p[0], p[1], p[2] + 15), i === TUBE.length - 1 ? 'out' : 'lin'));
run('b-rate', 43.6, 44.2, 56, 'io');
cam(43.6, 'rating'); cam(46.8, 'office');

/* -------- 5. Waiting on you (45 to 55) -------- */
go('hero', 47.5, S('desk'), 'out');
tl.key('hero', 47.55, { sx: 1, sy: 1 }, 'out').key('hero', 47.65, { sx: 1.1, sy: 0.88 }, 'io').key('hero', 47.85, { sx: 1, sy: 1 });
tl.keys('lampOn', [[0, { o: 0 }], [47.9, { o: 0 }], [47.95, { o: 0.9 }], [48.0, { o: 0.3 }], [48.1, { o: 1 }]]);
face('you', 48.2); nod('you', 48.25, 5); blink('you', 47.3);
cam(47.6, 'office'); cam(48.9, 'desk');
card3(48.9, 53.3);
hide('v2', 48.8, 0.05); show('v3', 48.8, 0.05);
// Close-up 3: your hand hovers over Not now, then Reject, then presses Watch.
const hov = (b: keyof typeof BUTTONS): [number, number] => [BUTTONS[b][0], BUTTONS[b][1] - HOVER];
const prs = (b: keyof typeof BUTTONS): [number, number] => [BUTTONS[b][0], BUTTONS[b][1] - PRESS];
reach('v3y', YOU, 0, hov('watch'));
reach('v3y', YOU, 49.6, [YOU.sx + 10, YOU.sy + 30], 'io');
reach('v3y', YOU, 50.2, hov('later'), 'io');
reach('v3y', YOU, 50.7, hov('later'), 'io');
reach('v3y', YOU, 51.2, hov('reject'), 'io');
reach('v3y', YOU, 51.7, hov('reject'), 'io');
reach('v3y', YOU, 52.2, hov('watch'), 'in');
reach('v3y', YOU, 52.35, prs('watch'), 'out');
reach('v3y', YOU, 52.6, hov('watch'), 'io');
tl.keys('v3y-head', [[0, { r: 0 }], [49.9, { r: 0 }, 'io'], [50.3, { r: 4 }, 'io'], [51.2, { r: 1 }, 'io'], [52.0, { r: -4 }, 'io'], [52.8, { r: 0 }]]);
tl.keys('v3-watch', [[0, { y: 0 }], [52.3, { y: 0 }, 'in'], [52.38, { y: 4 }, 'io'], [52.6, { y: -1 }, 'io'], [52.75, { y: 0 }]]);
tl.keys('v3-glow', [[0, { o: 0, s: 0.6 }], [52.35, { o: 0, s: 0.6 }, 'out'], [52.7, { o: 1, s: 1.1 }, 'io'], [53.2, { o: 0.8, s: 1 }]]);
face('v3y', 52.8); blink('v3y', 49.4); blink('v3y', 51.0);
tl.keys('b-watch', [[0, { y: 0 }], [52.3, { y: 0 }, 'in'], [52.38, { y: 2 }, 'io'], [52.7, { y: 0 }]]);
// Out of the office on the belt, to the watch deck.
go('hero', 53.6, S('desk'), 'io'); go('hero', 54.0, P(775, -800, 45), 'in');
run('b-out', 54.0, 56.1, 269, 'out'); go('hero', 56.1, S('outEnd'), 'out');
cam(53.3, 'desk'); cam(53.8, 'office'); cam(56.2, 'watch');

/* -------- 6. Watching and the paper portfolio (55 to 66) -------- */
// Up onto the board: an arc, a small overshoot as it is pinned.
go('hero', 56.3, S('outEnd'), 'out');
go('hero', 56.8, P(1070, -860, 120), 'in');
go('hero', 57.3, S('pinned'), 'out', { s: 1.08 });
tl.key('hero', 57.5, { s: 1 });
// Night: the sign turns to the moon, the deck dims, the binoculars sweep, every card gets its check; then day.
tl.key('night', 0, { o: 0 }).key('night', 57.7, { o: 0 }, 'io').key('night', 58.4, { o: 0.42 }, 'io').key('night', 60.6, { o: 0.42 }, 'io').key('night', 61.2, { o: 0 });
tl.key('sun', 0, { o: 1, r: 0 }).key('sun', 57.7, { o: 1, r: 0 }, 'io').key('sun', 58.2, { o: 0, r: -40 }, 'io').key('sun', 60.6, { o: 0, r: -40 }, 'io').key('sun', 61.1, { o: 1, r: 0 });
tl.key('moon', 0, { o: 0 }).key('moon', 57.9, { o: 0 }, 'io').key('moon', 58.3, { o: 1 }, 'io').key('moon', 60.5, { o: 1 }, 'io').key('moon', 60.9, { o: 0 });
tl.key('stars', 0, { o: 0 }).key('stars', 58.1, { o: 0 }, 'io').key('stars', 58.6, { o: 1 }, 'io').key('stars', 60.4, { o: 1 }, 'io').key('stars', 60.9, { o: 0 });
tl.keys('bino', [[0, { r: 0 }], [58.5, { r: 0 }, 'io'], [59.1, { r: -9 }, 'io'], [59.8, { r: 7 }, 'io'], [60.3, { r: 0 }]]);
for (let i = 1; i <= 5; i++) { tl.key(`nchk${i}`, 0, { o: 0, s: 0.5 }); pop(`nchk${i}`, 58.7 + i * 0.25, 0.3); }
// The paper portfolio: a practice trade printed on paper; a paper coin goes in the tray.
cam(57.0, 'watch'); cam(60.9, 'watch'); cam(61.8, 'book');
const certIn = xy(P(-20, 0, 0));
tl.keys('cert', [[0, { ...certIn, o: 0 }], [62.0, { ...certIn, o: 0 }, 'io'], [62.2, { ...certIn, o: 1 }, 'io'], [63.2, { x: 0, y: 0, o: 1 }]]);
tl.keys('you6-armN', [[0, { r: 0 }], [63.3, { r: 0 }, 'io'], [63.7, { r: -14 }, 'io'], [64.1, { r: 0 }]]);
tl.keys('pcoin', [[0, { o: 1 }], [63.75, { o: 1 }, 'io'], [63.95, { o: 0 }]]);
face('you6', 64.0); blink('you6', 62.6);
cam(64.2, 'book'); cam(66.6, 'jar');

/* -------- 7. The guard rails (66 to 80) -------- */
// Each AI call drops a coin into the budget jar; the level rises, under the red line; the bill check ticks.
tl.key('fill', 0, { y: 14 });
for (let i = 1; i <= 3; i++) {
  const t = 66.9 + (i - 1) * 0.9;
  tl.keys(`drop${i}`, [[0, { y: 0, o: 0 }], [t, { y: 0, o: 0 }, 'io'], [t + 0.15, { y: 0, o: 1 }, 'in'], [t + 0.6, { y: 56, o: 1 }, 'io'], [t + 0.7, { y: 60, o: 0 }]]);
  tl.key('fill', t + 0.6, { y: 14 - i * 2.6 }, 'out').key('fill', t + 0.85, { y: 14 - i * 2.6 - 0.8 }, 'io').key('fill', t + 1.0, { y: 14 - i * 2.6 });
}
tl.key('billok', 0, { o: 0, s: 0.5 }); pop('billok', 69.8, 0.35);
// A service that keeps failing: its lamp blinks red, its lever drops; the backup's lever goes up and its lamp lights.
tl.keys('ai1x', [[0, { o: 0 }], [70.9, { o: 0 }], [71.0, { o: 1 }], [71.25, { o: 0.2 }], [71.5, { o: 1 }], [71.75, { o: 0.2 }], [72.0, { o: 1 }], [72.6, { o: 1 }], [72.8, { o: 0 }]]);
tl.keys('ai1', [[0, { o: 1 }], [70.9, { o: 1 }], [71.0, { o: 0 }]]);
tl.keys('lev1', [[0, { y: 0 }], [72.2, { y: 0 }, 'in'], [72.5, { y: 13 }, 'io'], [72.65, { y: 12 }]]);
tl.keys('lev2', [[0, { y: 12 }], [72.8, { y: 12 }, 'in'], [73.1, { y: -1 }, 'io'], [73.25, { y: 0 }]]);
tl.keys('ai2', [[0, { o: 0 }], [73.2, { o: 0 }, 'io'], [73.4, { o: 1 }]]);
cam(69.9, 'jar'); cam(70.8, 'panel'); cam(73.6, 'panel'); cam(74.6, 'stop');
// Stop everything: the guard flips up, the press (anticipation, squash), a red ring, and everything goes still.
blink('you7', 73.8);
tl.keys('you7-armN', [[0, { r: 0 }], [74.4, { r: 0 }, 'io'], [74.9, { r: -24 }, 'io'], [75.6, { r: -28 }, 'in'], [75.95, { r: -12 }, 'out'], [76.6, { r: -14 }]]);
tl.keys('cover', [[0, { x: 0, y: 0, r: 0 }], [74.9, { x: 0, y: 0, r: 0 }, 'io'], [75.15, { x: 2, y: -10, r: 8 }, 'io'], [75.45, { x: 18, y: -30, r: 44 }, 'io'], [75.6, { x: 17, y: -28, r: 40 }]]);
tl.keys('btn', [[0, { y: 0 }], [75.8, { y: 0 }, 'in'], [76.0, { y: 6 }, 'io'], [76.3, { y: 4 }]]);
tl.keys('ring', [[0, { o: 0, s: 0.6 }], [76.0, { o: 0, s: 0.6 }, 'out'], [76.1, { o: 1, s: 0.8 }, 'out'], [77.2, { o: 0, s: 2.6 }]]);
tl.keys('ai2', [[76.1, { o: 1 }, 'io'], [76.4, { o: 0 }]]);
face('you7', 76.4);
cam(76.9, 'stop'); cam(79.4, 'all');

export const TRACKS = tl.tracks();
