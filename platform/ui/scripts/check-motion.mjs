// Motion gate (platform/ui, decision D23; from the research console's scripts/check-motion.mjs), run on a console's
// built CSS: no transition over 300 ms (var() resolved), no layout or colour transition, keyframes only from the
// allow-lists, each within its maximum duration, and no global reduced-motion override. Prints "motion ok".
//
//   node check-motion.mjs --app meme --css <dir>    a console's build (every .css file under <dir>, recursively)
//   node check-motion.mjs --self                    platform/ui's own stories build (dist/)
//   --extra-allow <dir>                             also read every *.json in <dir> (a console's own allow-lists)
//
// Allow-lists: the base keyframes below, every motion-allow/shared-*.json (the package's own effects and components),
// and every motion-allow/<app>-*.json for the app named, one file per screen area ({ "name": maxMs }), so parallel
// branches never edit the same line. A keyframe allowed for one app is not allowed for another.
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';

const args = process.argv.slice(2);
const opt = (k) => { const i = args.indexOf(k); return i >= 0 ? args[i + 1] : undefined; };
const self = args.includes('--self');
const app = opt('--app') ?? (self ? 'shared' : undefined);
const dir = opt('--css') ?? (self ? new URL('../dist/', import.meta.url).pathname : undefined);
if (!app || !dir) { console.error('usage: check-motion.mjs --app <app> --css <dir> | --self'); process.exit(2); }

const walk = (d) => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : [p]; });
let css = walk(dir).filter((f) => f.endsWith('.css')).map((f) => readFileSync(f, 'utf8')).join('\n');
if (!css) { console.error(`no CSS under ${dir}`); process.exit(2); }
css = css.replace(/@keyframes\s+(?:swipe-out-[\w-]+|sonner-[\w-]+)\s*\{(?:[^{}]*\{[^{}]*\})*[^{}]*\}/g, '')
         .replace(/[^{}]*(?:data-sonner|\.sonner-)[^{}]*\{[^{}]*\}/g, '');

const allowedFor = (appName) => {
  const allowed = { 'dim-in': 400, 'skeleton-pulse': 1200, 'dot-pulse': 1200, spin: 800, flash: 300, 'ink-in': 200, 'panel-in': 200, 'dialog-in': 200 };
  const allowDir = new URL('./motion-allow/', import.meta.url).pathname;
  for (const f of readdirSync(allowDir).filter((n) => n.endsWith('.json')).sort()) {
    if (f.startsWith('shared-') || f.startsWith(`${appName}-`)) Object.assign(allowed, JSON.parse(readFileSync(allowDir + f, 'utf8')));
  }
  const extra = opt('--extra-allow');
  if (extra) for (const f of readdirSync(extra).filter((n) => n.endsWith('.json')).sort()) Object.assign(allowed, JSON.parse(readFileSync(join(extra, f), 'utf8')));
  return allowed;
};
const allowed = allowedFor(app);

const toMs = (n, u) => (u === 's' ? +n * 1000 : +n);
const vars = {};
for (const m of css.matchAll(/--motion-([\w-]+)\s*:\s*(\d*\.?\d+)(ms|s)\b/g)) vars[`--motion-${m[1]}`] = toMs(m[2], m[3]);
const fail = [];
for (const m of css.matchAll(/transition(?:-duration|-property)?\s*:([^;}]*)/g)) {
  const v = m[1].replace(/var\((--motion-[\w-]+)\)/g, (_, k) => (k in vars ? `${vars[k]}ms` : `9999ms`));
  for (const d of v.matchAll(/(\d*\.?\d+)(ms|s)\b/g)) if (toMs(d[1], d[2]) > 300) fail.push(`transition over 300ms: ${m[0].slice(0, 90)}`);
  if (/\b(all|height|width|margin|padding|color|background|background-color|border-color|box-shadow|filter)\b/.test(v)) fail.push(`layout or colour transition: ${m[0].slice(0, 90)}`);
}
// The minifier may put the duration before the name (animation:1.8s linear infinite scan-drift), so the name is the
// one token that is not a time, a number, a timing function or a keyword.
const KW = /^(linear|ease|ease-in|ease-out|ease-in-out|step-start|step-end|infinite|both|forwards|backwards|none|normal|reverse|alternate|alternate-reverse|running|paused|initial|inherit|unset)$/;
for (const m of css.matchAll(/animation\s*:\s*([^;}]*)/g)) {
  const v = m[1].replace(/var\((--motion-[\w-]+)\)/g, (_, k) => `${vars[k] ?? 9999}ms`);
  for (const part of v.split(/,(?![^(]*\))/)) {
    const tokens = part.replace(/(cubic-bezier|steps|var|calc)\([^)]*\)/g, ' ').split(/\s+/).filter(Boolean);
    const name = tokens.find((t) => !/^-?\d*\.?\d+(ms|s)?$/.test(t) && !KW.test(t));
    if (!name) continue;
    const d = part.match(/(\d*\.?\d+)(ms|s)\b/);
    if (!(name in allowed)) fail.push(`animation ${name} is in no ${app} allow-list: ${m[0].slice(0, 90)}`);
    else if (d && toMs(d[1], d[2]) > allowed[name]) fail.push(`animation ${name} runs ${toMs(d[1], d[2])}ms, over its ${allowed[name]}ms: ${m[0].slice(0, 90)}`);
  }
}
for (const m of css.matchAll(/@keyframes\s+([\w-]+)/g)) if (!(m[1] in allowed)) fail.push(`unlisted keyframes ${m[1]} (add it to motion-allow/${app}-<area>.json)`);
if (/animation-duration\s*:\s*0?\.01ms/.test(css)) fail.push('global reduced-motion override present');
if (fail.length) { console.error([...new Set(fail)].join('\n')); process.exit(1); }
console.log(`motion ok (${app}: ${Object.keys(allowed).length} keyframes allowed)`);
