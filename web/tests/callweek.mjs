// Opens one coin's page five times, each time with its 7-day call at another point: the week still running, the week ended
// with no result yet, the call marked, a new note being written after the week, and a coin nobody has whose checks stopped. The coin's own answers are read once
// from a running Mandate and only the call's dates and result are changed, so the check does not depend on the day it runs.
// It checks the words a reader must see at each point, and that a call whose week has ended is never told as still running.
// Usage: PLAYWRIGHT_FROM=<dir with node_modules/playwright> MANDATE_URL=http://127.0.0.1:8803 node tests/callweek.mjs [shots dir]
//   MANDATE_DATA=<a running Mandate> reads the coin's answers from there instead (for a build with no core behind it).
//   MANDATE_COIN=<mint> picks the coin; it needs a note.
import { createRequire } from 'node:module';
import path from 'node:path';
const require = createRequire(path.resolve(process.env.PLAYWRIGHT_FROM ?? '.') + '/');
const { chromium } = require('playwright');
const base = process.env.MANDATE_URL ?? 'http://127.0.0.1:8803';
const data = process.env.MANDATE_DATA ?? base;
const MINT = process.env.MANDATE_COIN ?? 'JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN';
const shots = process.argv[2];

const get = async (p) => { const r = await fetch(data + p); if (!r.ok) throw new Error(`${p}: ${r.status}`); return r.json(); };
const desk0 = await get(`/api/coin/${MINT}`), read0 = await get(`/api/coin/${MINT}/research`);
if (desk0.state !== 'ready' || !desk0.note?.call) { console.log('BAD  the coin has no note with a call to check'); process.exit(1); }
const sym = desk0.symbol, H = 3600e3, D = 24 * H, now = Date.now();
const iso = (t) => new Date(t).toISOString();
const MON = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const dd = (t) => `${new Date(t).getUTCDate()} ${MON[new Date(t).getUTCMonth()]}`;

/** The coin with its note written `age` ago and the call as given. The daily check ran an hour ago. */
function coin(age, call, extra = {}) {
  const d = structuredClone(desk0), written = now - age;
  d.checked_daily = true;
  d.note.written_at = iso(written);
  d.note.call = { ...d.note.call, said: 'ahead', said_words: "Ends the week more than 5% ahead of SOL's move", benchmark: 'SOL', band_points: 5, stands: true, off_since: null, due_at: iso(written + 7 * D), result: null, ...call };
  d.versions = (d.versions ?? []).map((v) => (v.current ? { ...v, written_at: d.note.written_at, due_at: d.note.call.due_at, result: d.note.call.result } : v));
  d.last_check_at = iso(now - H);
  delete d.writing_since;
  return { ...d, ...extra };
}
const wrong = { right: false, came: 'within', points: 2.6, words: `${sym} ended the week 2.6% ahead of SOL`, at: iso(now - 20 * H) };
const right = { right: true, came: 'ahead', points: 8.1, words: `${sym} ended the week 8.1% ahead of SOL`, at: iso(now - 20 * H) };
// Words that only fit a week still running.
const RUNNING = ['Until then', 'Right if', 'Marked right or wrong on', 'is marked right or wrong'];
const CASES = [
  ['week running', coin(2 * D, {}),
    ["Ends the week more than 5% ahead of SOL's move", `The call is marked right or wrong on ${dd(now + 5 * D)}`, 'Until then Mandate checks each condition', `Right if ${sym} ends in the green part on ${dd(now + 5 * D)}`],
    ['The week ended', 'Marked wrong on', 'Marked right on', 'needed to end', 'writing a new note']],
  ['week ended, no result yet', coin(7 * D + 2 * H, {}),
    [`The week ended on ${dd(now - 2 * H)}. It is marked as soon as the closing prices are in.`, `${sym} needed to end the week more than 5% ahead of SOL's move`, 'The call stays on the Record', 'Mandate still checks each condition every day until a new call is written'],
    [...RUNNING, 'Marked wrong on', 'Marked right on']],
  ['marked wrong', coin(8 * D, { result: wrong }),
    [`Marked wrong on ${dd(now - 20 * H)}: ${sym} ended the week 2.6% ahead of SOL, inside the 5% band.`, `${sym} needed to end the week more than 5% ahead of SOL's move`, `The dot is where ${sym} ended, outside the green part`, 'How sure Mandate was of the call'],
    [...RUNNING, 'The week ended on', 'writing a new note']],
  ['marked right, new note being written', coin(8 * D, { result: right }, { writing_since: iso(now - 30e3) }),
    [`Marked right on ${dd(now - 20 * H)}: ${sym} ended the week 8.1% ahead of SOL.`, `The dot is where ${sym} ended, inside the green part`, `Mandate is writing a new note on ${sym}.`, 'It takes about a minute'],
    [...RUNNING, 'The week ended on']]
];

// A coin nobody has, after its week: nothing checks it any more, and its facts are a week old. No line promises a check or an update.
const idle = coin(9 * D, { result: wrong }, { checked_daily: false, next_update_at: null });
idle.last_check_at = iso(now - 7 * D);
const readIdle = structuredClone(read0), factsAt = iso(now - 8 * D);
readIdle.next_refresh_at = null;
for (const k of ['overview', 'onchain']) readIdle.sections[k] = { ...readIdle.sections[k], at: factsAt, due_at: null };
readIdle.price.at = factsAt;
readIdle.thesis.next_check_at = null;
readIdle.thesis.conditions = readIdle.thesis.conditions.map((c) => ({ ...c, status: c.status === 'broken' ? 'holds' : c.status, checked_at: idle.last_check_at }));
readIdle.thesis.state = 'holds';
if (readIdle.conditions) readIdle.conditions.state = 'holds';
readIdle.research.view.next_check_at = null;
readIdle.research.view.conditions = (readIdle.research.view.conditions ?? []).map((c) => ({ ...c, status: 'holds', checked_at: idle.last_check_at }));
CASES.push(['week ended, nobody has the coin', idle,
  [`Last checked ${dd(now - 7 * D)}`, 'Mandate checks a coin every day while its call runs or someone has it in a wallet or on a list.', `Holds as of ${dd(now - 7 * D)}`, `Facts last read ${dd(now - 8 * D)}`, `Price, read ${dd(now - 8 * D)}`, `last checked ${dd(now - 7 * D)}`],
  [...RUNNING, 'Checked every day', 'checked every day', 'checked every night', 'next update', 'still checks each condition', 'reads every day'],
  readIdle]);
// The same coin while its call runs: the daily check covers it and the page says so.
CASES[0][2].push('Checked every day at');

const b = await chromium.launch();
let bad = 0;
for (const [i, [label, desk, must, never, read = read0]] of CASES.entries()) {
  const ctx = await b.newContext({ viewport: i % 2 ? { width: 390, height: 844 } : { width: 1440, height: 900 } });
  await ctx.route('**/api/**', (route) => {
    const u = new URL(route.request().url());
    if (u.pathname === `/api/coin/${MINT}`) return route.fulfill({ json: desk });
    if (u.pathname === `/api/coin/${MINT}/research`) return route.fulfill({ json: read });
    if (u.pathname === '/api/me') return route.fulfill({ json: { signed_in: false } });
    return data === base ? route.continue() : route.fulfill({ status: 404, json: { error: 'not_found' } });
  });
  const p = await ctx.newPage();
  const errs = [];
  p.on('pageerror', (e) => errs.push(String(e)));
  await p.goto(`${base}/coin/${MINT}`, { waitUntil: 'domcontentloaded' });
  await p.waitForSelector('#conditions', { timeout: 30000 }).catch(() => {});
  await p.waitForTimeout(700);
  const raw = await p.evaluate(() => document.body.innerText), text = raw.replace(/\s+/g, ' ');
  const has = (m) => text.toLowerCase().includes(m.toLowerCase());
  const problems = [...errs.map((e) => 'page error: ' + e.slice(0, 160)), ...must.filter((m) => !has(m)).map((m) => `missing "${m}"`), ...never.filter(has).map((m) => `shows "${m}"`)];
  if (await p.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth + 1)) problems.push('scrolls sideways');
  // the band's picture carries the dot only once there is a result
  const dots = await p.locator('#conditions .callviz svg circle').count();
  if (dots !== (desk.note.call.result ? 1 : 0)) problems.push(`the call's band shows ${dots} end dots`);
  if (shots) await p.screenshot({ path: path.join(shots, `callweek-${i + 1}.png`), fullPage: true });
  console.log(problems.length ? 'BAD ' : 'ok  ', label, problems.join('; '));
  bad += problems.length;
  await ctx.close();
}
await b.close();
process.exit(bad ? 1 : 0);
