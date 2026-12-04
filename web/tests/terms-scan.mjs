// The designer's terms scan (docs/design/tools/terms-scan.mjs) run against the built app: every screen's text, closed
// disclosures opened and each tab visited, plus the app's help copy, for words PRODUCT-VOICE.md's Mandate term list
// says not to use. Usage: PLAYWRIGHT_FROM=<dir with playwright> MANDATE_URL=http://127.0.0.1:18803 node tests/terms-scan.mjs [--count]
import { createRequire } from 'node:module';
import fs from 'node:fs';
const require = createRequire((process.env.PLAYWRIGHT_FROM ?? '.') + '/');
const { chromium } = require('playwright');
const URL = process.env.MANDATE_URL ?? 'http://127.0.0.1:18803';
// path, then the tabs to visit by their text
// the check-up states read the drawn sample (?fixture=, dev server only); against a build they show the core's answer
const CU = ['squads', 'wallet', 'partial', 'at2', 'failed', 'notfound'].map((f) => [`/checkup/fx${f}?fixture=${f}`]).concat([['/r/fxshared?fixture=shared'], ['/checkup?a=fixture-squads&fixture=limit'], ['/checkup?a=abc']]);
const PAGES = [['/'], ...CU, ['/t/1', 'All rules'], ['/t/1/vault', 'Who can sign'], ['/t/1/cases', 'Closed'], ['/t/1/cases/1', 'Who checked it', 'Sales it compared', 'Every step'],
  ['/t/1/cases/1/proposal', 'Safety checks', 'History'], ['/t/1/record', 'Practice runs', 'Every decision'], ['/t/1/controls', 'Spending and limits', "The agent's key", 'Members'],
  ['/coin/JUP'], ['/t/1/reviews'], ['/t/1/more'], ['/account'], ['/admin'], ['/nope']];
const BAN = [
  'vault', 'multisig', 'clauses?', 'polic(y|ies)', 'ceiling', 'floor', 'threshold', 'hourly loop', 'tripping', 'breach\\w*', 'violat\\w*',
  'confirmed', 'unchecked', 'no reading', 'cases?', 'incident', 'investigat\\w*', 'analys\\w*', 'research', 'AI team', 'roles?', 'bot',
  'proposals?', 'rebalanc\\w*', 'options?', 'advice', 'filed', 'filing', 'files?', 'sent', 'send\\w*', 'submit\\w*', 'votes?', 'voting', 'approvers?',
  'voters?', 'seats?', 'guards?', 'preflight', 'simulat\\w*', 'stations?', 'lifecycle', 'rounds?', 'reviews?', 'grade[sd]?', 'grading', 'grader', 'retro',
  'kill switch', 'pause all', 'halt', 'recorded data', 'this copy', 'replay', 'demo data', 'evidence', 'stored answer', 'provenance', 'receipts?',
  'the chain', 'on-?chain', 'RPC', 'execut\\w*', 'declin\\w*', 'say no', 'memo', 'challenger', 'turns?', 'One token too big', 'without moving the price',
  'Fix proposed', 'Not filed', 'Not sent', 'Sign the fix', '\\d mo\\b', 'Coming soon', 'not built', 'n/a', 'today', 'tool answers?', 'priced treasury',
  'Largest position', 'Execute', 'Printed', '[—–]', 'to spare', 'pts', 'liquidity', 'Watch', 'Investigate',
  // HANDOFF 5 Dec, Tools and checks (v3.1): the deck's and the rewritten voice file's words
  'readings?', 'read from', 'priced', 'time lock', 'Signing setup', 'made before', 'measured', 'route', 'nothing here is live',
  'Something went wrong', 'in the glossary',
];
// Matched with their case: "Holds" is the old rule state, while "Your treasury holds $X" is the deck's own headline.
const BAN_CASED = ['Holds'];
const count = process.argv.includes('--count');
const RX = new RegExp(`\\b(${BAN.join('|')})\\b`, 'gi');
const RX_CASED = new RegExp(`\\b(${BAN_CASED.join('|')})\\b`, 'g');
const hits = {};
const add = (where, text) => {
  for (const line of text.split(/\n+/)) for (const rx of [RX, RX_CASED]) { let m; rx.lastIndex = 0; while ((m = rx.exec(line))) { const k = rx === RX ? m[0].toLowerCase() : m[0]; (hits[k] ||= []).push(`${where}: ${line.slice(Math.max(0, m.index - 50), m.index + 70).trim()}`); } }
};
const grab = (p) => p.evaluate(() => { document.querySelectorAll('details').forEach((d) => (d.open = true)); const c = document.body.cloneNode(true); c.querySelectorAll('script, style, [data-infotip-bubble]').forEach((e) => e.remove()); return c.innerText + '\n' + Array.from(document.querySelectorAll('[aria-label], [title]')).map((e) => (e.getAttribute('aria-label') || '') + ' ' + (e.getAttribute('title') || '')).join('\n') + '\n' + document.title; });
const b = await chromium.launch();
const ctx = await b.newContext({ viewport: { width: 1440, height: 900 }, reducedMotion: 'reduce' });
for (const [path, ...tabs] of PAGES) {
  const p = await ctx.newPage();
  await p.goto(URL + path, { waitUntil: 'load' }); await p.waitForTimeout(1200);
  add(path, await grab(p));
  for (const t of tabs) { const ok = await p.getByRole('tab', { name: t, exact: false }).first().click({ timeout: 2000 }).then(() => true, () => false); if (ok) { await p.waitForTimeout(600); add(`${path} [${t}]`, await grab(p)); } }
  await p.close();
}
await b.close();
// the help copy as the app shows it (help.ts with helpVoice.ts applied is checked by eye; help.ts is scanned as ported)
add('help.ts', fs.readFileSync(new globalThis.URL('../src/lib/help.ts', import.meta.url), 'utf8').replace(/","/g, '\n'));
const keys = Object.keys(hits).sort((a, b) => hits[b].length - hits[a].length);
for (const k of keys) { console.log(`\n== ${k} (${hits[k].length})`); if (!count) console.log([...new Set(hits[k])].join('\n')); }
