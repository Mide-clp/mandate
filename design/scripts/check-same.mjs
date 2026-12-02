// The one-source guard (decision D21): platform/design is the single source of the design tokens and the shared
// fonts. Until the research console reads platform/design (after the platform step), it keeps its own copy; this
// fails when that copy and platform/design differ in any byte, or when a file is in one and not the other.
//   tokens: console/app/tokens/*.tokens.json   against platform/design/tokens/*.tokens.json
//   fonts:  console/app/static/fonts/*.woff2   against platform/design/fonts/*.woff2
// When the research console no longer has its own token folder it reads platform/design, and the check passes.
//   node platform/design/scripts/check-same.mjs        (from anywhere)
import { readFileSync, readdirSync, existsSync } from 'node:fs';
import { join, resolve, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const repo = resolve(here, '..', '..');
const pairs = [
  ['tokens', join(repo, 'console/app/tokens'), join(here, 'tokens'), (f) => f.endsWith('.tokens.json')],
  ['fonts', join(repo, 'console/app/static/fonts'), join(here, 'fonts'), (f) => f.endsWith('.woff2')],
];

let bad = 0, same = 0;
for (const [what, theirs, ours, keep] of pairs) {
  if (!existsSync(theirs)) { console.log(`${what}: the research console has no copy (it reads platform/design)`); continue; }
  const a = readdirSync(theirs).filter(keep).sort();
  const b = readdirSync(ours).filter(keep).sort();
  for (const f of new Set([...a, ...b])) {
    if (!a.includes(f)) { bad++; console.error(`FAIL: ${what}/${f} is in platform/design but not in the research console's copy`); continue; }
    if (!b.includes(f)) { bad++; console.error(`FAIL: ${what}/${f} is in the research console's copy but not in platform/design`); continue; }
    if (!readFileSync(join(theirs, f)).equals(readFileSync(join(ours, f)))) { bad++; console.error(`FAIL: ${what}/${f} differs between the research console and platform/design`); continue; }
    same++;
  }
}
if (bad) { console.error(`check-same: ${bad} difference(s); platform/design is the source, copy it over the research console's files (or the reverse while the research console still owns the edit)`); process.exit(1); }
console.log(`check-same ok: ${same} files identical in the research console and platform/design`);
