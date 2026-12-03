// npm run check: svelte-check over the app, failing on any error or warning in Mandate's own files. Files under
// ../platform/ (imported as source through the @platform/ui alias) are checked by the platform's own CI; here
// svelte-check cannot load platform/ui/vite.config.ts without platform/ui's node_modules and reports that as an
// error on every imported platform file (requests/mandate.md, item 1). Those lines are shown and not counted.
import { spawnSync } from 'node:child_process';
const r = spawnSync('npx', ['svelte-check', '--tsconfig', './tsconfig.json', '--config', './svelte.config.js', '--output', 'machine'], { encoding: 'utf8' });
const lines = (r.stdout ?? '').split('\n').filter(Boolean);
let mine = 0, platform = 0;
for (const l of lines) {
  const m = l.match(/^\d+ (ERROR|WARNING) "([^"]+)"/);
  if (!m) continue;
  if (m[2].startsWith('../platform/')) { platform++; continue; }
  mine++;
  console.log(l);
}
const done = lines.find((l) => l.includes('COMPLETED'));
console.log(done ?? '', `\n${mine} problems in Mandate's files; ${platform} in platform files, not counted (svelte-check cannot load platform/ui's own vite config).`);
if (r.stderr) process.stderr.write(r.stderr);
process.exit(mine || r.status === null ? 1 : 0);
