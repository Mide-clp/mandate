// Navigation never reloads the page. Opens the demo team, marks the window, then clicks through the sidebar (desk),
// the tab bar (phone) and the in-page links, and checks the mark survives every click.
// Run: MANDATE_URL=http://127.0.0.1:18803 PLAYWRIGHT_FROM=/path/with/node_modules/playwright node web/tests/nav.mjs
import { createRequire } from 'node:module';
const require = createRequire((process.env.PLAYWRIGHT_FROM ?? process.cwd()).replace(/\/?$/, '/'));
const { chromium } = require('playwright');
const base = process.env.MANDATE_URL ?? 'http://127.0.0.1:18803';
const b = await chromium.launch();
let bad = 0;
async function run(w, h, nav) {
  const p = await (await b.newContext({ viewport: { width: w, height: h } })).newPage();
  await p.goto(base + '/t/1', { waitUntil: 'networkidle' });
  await p.evaluate(() => (window.__mark = 1));
  const hrefs = await p.$$eval(nav, (as) => as.map((a) => a.getAttribute('href')).filter(Boolean));
  for (const href of hrefs) {
    // a link outside the team frame (Guide, Account) has no sidebar: come back the way a person would
    while (!(await p.$(`${nav}[href="${href}"]`))) await p.goBack();
    await p.click(`${nav}[href="${href}"]`);
    await p.waitForURL((u) => u.pathname === href.split('#')[0], { timeout: 5000 }).catch(() => {});
    // one in-page link on the new page, when there is one that stays inside the team
    const inner = await p.$$eval('main a[href^="/t/"]', (as) => as.map((a) => a.getAttribute('href'))[0] ?? null);
    if (inner) await p.click(`main a[href="${inner}"]`).catch(() => {});
    const ok = await p.evaluate(() => window.__mark === 1);
    console.log(`${w}px ${href}${inner ? ' then ' + inner : ''}: ${ok ? 'no reload' : 'RELOADED'}`);
    if (!ok) bad++;
    await p.evaluate(() => (window.__mark = 1));
  }
  if (!hrefs.length) { console.log(`${w}px: no links found for ${nav}`); bad++; }
}
await run(1440, 900, 'nav.nav a');
await run(390, 844, 'nav.tabbar a');
// the front door to the check-up and back: the sample's link, a line of the four, the field, Check another address.
// Uses the drawn sample (?fixture=1) on the dev server; against a build it needs the core's sample block.
{
  const fx = process.env.MANDATE_FIXTURE === '0' ? '' : '?fixture=1';
  const p = await (await b.newContext({ viewport: { width: 1440, height: 900 } })).newPage();
  await p.goto(base + '/' + fx, { waitUntil: 'networkidle' });
  await p.evaluate(() => (window.__mark = 1));
  const steps = [
    ['Open the sample check-up', () => p.getByRole('link', { name: 'Open the sample check-up' }).click()],
    ['a line of the four', () => p.locator('.four a.stretch').nth(1).click()],
    ['the logo, to the front door', () => p.getByRole('link', { name: 'Mandate, home' }).click()],
    ['Check', async () => { await p.fill('#addr', '1'.repeat(32)); await p.getByRole('button', { name: 'Check this address', exact: true }).click(); }]
  ];
  for (const [name, act] of steps) {
    await act().catch((e) => console.log(`check-up ${name}: ${e.message.split('\n')[0]}`));
    await p.waitForTimeout(800);
    const ok = await p.evaluate(() => window.__mark === 1);
    console.log(`1440px check-up ${name}: ${ok ? 'no reload' : 'RELOADED'}`);
    if (!ok) bad++;
  }
}
await b.close();
process.exit(bad ? 1 : 0);
