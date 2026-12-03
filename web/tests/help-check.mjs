// Help marks in the app (@platform/ui InfoTip fed from src/lib/help.ts), ported from the designer's
// docs/design/tools/help-check.mjs and help-inventory.mjs. Behaviour: hover, keyboard focus, Escape, a badge
// explaining itself, phone tap and tap outside, glossary links, screen-reader wiring, and that a bubble never covers
// its own column or badge. Inventory: every label the designer's selectors find, whether the copy file has a
// sentence for it, and whether the app shows a mark for it.
// Run: MANDATE_URL=http://127.0.0.1:18803 PLAYWRIGHT_FROM=/path/with/node_modules/playwright node web/tests/help-check.mjs [--inventory]
import { createRequire } from 'node:module';
const require = createRequire((process.env.PLAYWRIGHT_FROM ?? process.cwd()).replace(/\/?$/, '/'));
const { chromium } = require('playwright');
const base = process.env.MANDATE_URL ?? 'http://127.0.0.1:18803';
const b = await chromium.launch();
const ov = (a, c) => Math.max(0, Math.min(a.right, c.right) - Math.max(a.left, c.left)) * Math.max(0, Math.min(a.bottom, c.bottom) - Math.max(a.top, c.top));
const res = [];
const ok = (name, cond, extra = '') => res.push(`${cond ? 'pass' : 'FAIL'}  ${name}${extra ? '  ' + extra : ''}`);
const bubble = (p) => p.evaluate(() => { const t = document.querySelector('[data-infotip-bubble]'); if (!t) return null; const r = t.getBoundingClientRect(); return { left: r.left, top: r.top, right: r.right, bottom: r.bottom, text: t.innerText, link: t.querySelector('a')?.getAttribute('href') ?? null }; });
const settle = (p, ms = 300) => p.waitForTimeout(ms);

{
  const ctx = await b.newContext({ viewport: { width: 1440, height: 900 }, reducedMotion: 'reduce' });
  const p = await ctx.newPage(); await p.goto(base + '/t/1', { waitUntil: 'networkidle' }); await settle(p, 800);
  const n = await p.$$eval('[data-component="InfoTip"]', (e) => e.length); ok('Home has marks', n > 10, `${n} marks`);
  const mark = p.locator('[role="columnheader"] button[aria-label="What this means: Now"]');
  await mark.hover(); await settle(p);
  const t = await bubble(p); ok('hover opens', !!t, t ? JSON.stringify(t.text.slice(0, 60)) : '');
  const col = await mark.evaluate((m) => { const r = m.closest('[role="columnheader"]').getBoundingClientRect(); return { left: r.left, right: r.right, top: r.top, bottom: innerHeight }; });
  ok('does not cover its column', t && ov(t, col) === 0);
  const sameLine = await mark.evaluate((m) => { const h = m.closest('[role="columnheader"]'); const s = h.querySelector('button:not([aria-label])').getBoundingClientRect(), r = m.getBoundingClientRect(); return Math.abs(s.top + s.height / 2 - (r.top + r.height / 2)) < 4; });
  ok('sort button and mark on one line', sameLine);
  const desc = await mark.getAttribute('aria-describedby'); const said = desc && (await p.$eval('#' + desc, (e) => e.textContent));
  ok('described for screen readers', !!said, said ? JSON.stringify(said.slice(0, 40)) : '');
  await p.mouse.move(5, 500); await settle(p, 400); ok('closes on leave', !(await bubble(p)));
  // keyboard: Tab onto the mark from the sort button before it
  await p.locator('[role="columnheader"] button', { hasText: 'Now' }).first().focus(); await p.keyboard.press('Tab'); await settle(p);
  ok('focus opens', !!(await bubble(p)));
  await p.keyboard.press('Escape'); await settle(p, 100); ok('Escape closes', !(await bubble(p)));
  // a badge is its own trigger (dotted word); its row does not open
  const badge = p.locator('.st-w button.word').first();
  const url0 = p.url(); await badge.click(); await settle(p);
  const bt = await bubble(p); ok('badge explains itself', !!bt, bt ? JSON.stringify(bt.text.slice(0, 50)) : '');
  const bb = await badge.boundingBox(); ok('badge bubble beside, not over, the badge', bt && ov(bt, { left: bb.x, right: bb.x + bb.width, top: bb.y, bottom: bb.y + bb.height }) === 0);
  ok('a badge click does not open its row', p.url() === url0 && !(await p.$('aside.panel, .sheet-panel[open]')), '');
  // How it works is not linked until it is built (review 1, finding 2): no bubble links to it
  await p.locator('[role="columnheader"] button[aria-label="What this means: Rule"]').hover(); await settle(p);
  const g = await bubble(p); ok('no link to the unbuilt Guide', g && g.link === null, g?.link ?? '');
  await ctx.close();
}
{
  const ctx = await b.newContext({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true, reducedMotion: 'reduce' });
  const p = await ctx.newPage(); await p.goto(base + '/t/1/vault', { waitUntil: 'networkidle' }); await settle(p, 800);
  const m = p.locator('[data-component="InfoTip"] button').first(); await m.scrollIntoViewIfNeeded(); const box = await m.boundingBox();
  await p.touchscreen.tap(box.x + box.width / 2, box.y + box.height / 2); await settle(p);
  const t = await bubble(p); ok('phone: tap opens', !!t, t ? JSON.stringify(t.text.slice(0, 50)) : '');
  ok('phone: inside the screen', t && t.left >= 0 && t.right <= 390);
  await p.touchscreen.tap(195, 120); await settle(p); ok('phone: tap outside closes', !(await bubble(p)));
  await ctx.close();
}
console.log(res.join('\n'));

if (process.argv.includes('--inventory')) {
  const SEL = [['column', 'th, [role="columnheader"], .pr.ph > span'], ['heading', '.bar > span:first-child, .stage-body h2, .below h2, .why-h h2, .memo-h h3, .lab, .grp, .fx-k > span, dt, .sigs-h > b, .spend .of, .rt-h'], ['badge', '.stampmark b, .st-w > span > b'], ['chart', 'svg text']];
  const PAGES = ['/t/1', '/t/1/vault', '/t/1/controls', '/t/1/cases', '/t/1/cases/1', '/t/1/cases/1/proposal', '/t/1/record', '/t/1/reviews', '/account'];
  const ctx = await b.newContext({ viewport: { width: 1440, height: 900 }, reducedMotion: 'reduce' });
  for (const path of PAGES) {
    const p = await ctx.newPage(); await p.goto(base + path, { waitUntil: 'networkidle' }); await settle(p, 700);
    const r = await p.evaluate((SEL) => {
      const out = [], seen = new Set(), H = window.__help, pg = H.page();
      for (const [kind, sel] of SEL) document.querySelectorAll(sel).forEach((el) => {
        if (!el.getBoundingClientRect().width || el.closest('.top, .nav, .tabbar, [data-infotip-bubble], .sr-only')) return;
        const t = Array.from(el.childNodes).filter((n) => !(n.nodeType === 1 && n.matches('[data-component="InfoTip"]'))).map((n) => n.textContent).join(' ').replace(/\s+/g, ' ').trim();
        if (!t || t.length > 48 || /^[\d$.,%:+\-–x ]+$/.test(t)) return;
        const k = kind + '|' + t; if (seen.has(k)) return; seen.add(k);
        const has = !!H.helpFor(pg, t), mark = !!el.querySelector('[data-component="InfoTip"]') || el.closest('[data-component="InfoTip"]') || el.nextElementSibling?.matches?.('[data-component="InfoTip"]');
        out.push(`${has ? (mark ? '  ok    ' : '  NO MARK') : '  --    '} ${kind.padEnd(8)}${t}`);
      });
      return out;
    }, SEL);
    console.log(path); r.forEach((x) => console.log(x));
    await p.close();
  }
}
await b.close();
process.exit(res.some((r) => r.startsWith('FAIL')) ? 1 : 0);
