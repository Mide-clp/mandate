// No em or en dashes anywhere in platform/ui (the platform's writing rule): source, stories, tests, scripts, docs.
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
const root = new URL('..', import.meta.url).pathname;
const skip = new Set(['node_modules', 'dist', 'generated', 'public', 'test-results', 'playwright-report']);
const walk = (d) => readdirSync(d).flatMap((f) => { if (skip.has(f)) return []; const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : [p]; });
const files = ['src', 'stories', 'tests', 'scripts'].flatMap((d) => walk(join(root, d))).concat([join(root, 'README.md'), join(root, 'package.json')]);
const bad = [];
for (const f of files) {
  let s; try { s = readFileSync(f, 'utf8'); } catch { continue; }
  s.split('\n').forEach((l, i) => { if (/[\u2013\u2014]/.test(l)) bad.push(`${f.slice(root.length)}:${i + 1}`); });
}
if (bad.length) { console.error(`dashes found:\n${bad.join('\n')}`); process.exit(1); }
console.log(`dashes ok: ${files.length} files`);
