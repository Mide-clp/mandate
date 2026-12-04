// Help marks in the app (@platform/ui InfoTip fed from src/lib/help.ts), ported from the designer's 15 checks in
// docs/design/tools/help-check.mjs (4 Dec, cross-check finding 5) and help-inventory.mjs. Behaviour: hover, keyboard
// focus, Escape, phone tap and tap outside, screen-reader wiring, that a bubble never covers its own column, that a
// status is never a control (the badge is plain words and not focusable, its help a separate "?" beside it, the
// bubble clear of both), and a chart's label. One deliberate difference: the designer's "links to the glossary"
// is "no link to the unbuilt Guide" here (product review 1, finding 2; GUIDE_LINKED in helpFor.ts).
// Inventory: every label the designer's selectors find, whether the copy file has a sentence for it, and whether
// the app shows a mark for it.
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
  // 1
  const n = await p.$$eval('[data-component="InfoTip"]', (e) => e.length); ok('Home has marks', n > 10, `${n} marks`);
  const mark = p.locator('[role="columnheader"] button[aria-label="What this means: Now"]');
  // 2, 3
  await mark.hover(); await settle(p);
  const t = await bubble(p); ok('hover opens', !!t, t ? JSON.stringify(t.text.slice(0, 60)) : '');
  const col = await mark.evaluate((m) => { const r = m.closest('[role="columnheader"]').getBoundingClientRect(); return { left: r.left, right: r.right, top: r.top, bottom: innerHeight }; });
  ok('does not cover its column', t && ov(t, col) === 0);
  const sameLine = await mark.evaluate((m) => { const h = m.closest('[role="columnheader"]'); const s = h.querySelector('button:not([aria-label])').getBoundingClientRect(), r = m.getBoundingClientRect(); return Math.abs(s.top + s.height / 2 - (r.top + r.height / 2)) < 4; });
  ok('sort button and mark on one line', sameLine);
  // 4 (the designer's "links to the glossary"; How it works is not linked until it is built)
  await p.mouse.move(5, 500); await settle(p, 400);
  await p.locator('[role="columnheader"] button[aria-label="What this means: Rule"]').hover(); await settle(p);
  const g = await bubble(p); ok('no link to the unbuilt Guide', g && g.link === null, g?.link ?? '');
  await p.mouse.move(5, 500); await settle(p, 400);
  // 5, 6
  await mark.hover(); await settle(p);
  const desc = await mark.getAttribute('aria-describedby'); const said = desc && (await p.$eval('#' + desc, (e) => e.textContent));
  ok('described for screen readers', !!said, said ? JSON.stringify(said.slice(0, 40)) : '');
  await p.mouse.move(5, 500); await settle(p, 400); ok('closes on leave', !(await bubble(p)));
  // 7, 8: Tab onto the mark from the sort button before it
  await p.locator('[role="columnheader"] button', { hasText: 'Now' }).first().focus(); await p.keyboard.press('Tab'); await settle(p);
  ok('focus opens', !!(await bubble(p)));
  await p.keyboard.press('Escape'); await settle(p, 100); ok('Escape closes', !(await bubble(p)));
  // 9 to 11: a status is never a control; its help is a separate mark beside it, kept with it (.hb)
  const unit = p.locator('.st-w .hb').first();
  const notControl = await unit.evaluate((u) => { const words = Array.from(u.childNodes).filter((x) => (x.nodeType === 1 || x.nodeType === 3) && !(x.nodeType === 1 && x.matches('.help-w'))); return words.every((x) => x.nodeType === 3 || (!x.matches('button, a, [tabindex], [role="button"]') && !x.querySelector('button, a, [tabindex], [role="button"]'))) && !u.closest('button, a, [role="button"]'); });
  const pills = await p.$$eval('.stampmark', (s) => s.filter((x) => x.closest('button, a, [role="button"]') === null && (x.matches('[tabindex], [role="button"]') || x.querySelector('button, [tabindex], [role="button"]'))).length);
  ok('badge is not focusable', notControl && pills === 0, `${pills} pills with a control inside`);
  const mk = unit.locator('[data-component="InfoTip"] > button');
  const url0 = p.url(); await mk.click(); await settle(p);
  const bt = await bubble(p); ok('badge explains itself', !!bt, bt ? JSON.stringify(bt.text.slice(0, 50)) : '');
  const bb = await unit.evaluate((u) => { const r = document.createRange(); r.selectNodeContents(u); const a = Array.from(u.childNodes).filter((x) => (x.nodeType === 1 || (x.nodeType === 3 && x.textContent.trim())) && !(x.nodeType === 1 && x.matches('.help-w'))); r.setStartBefore(a[0]); r.setEndAfter(a[a.length - 1]); const q = r.getBoundingClientRect(), m = u.querySelector('.help-w button').getBoundingClientRect(); return { left: Math.min(q.left, m.left), top: Math.min(q.top, m.top), right: Math.max(q.right, m.right), bottom: Math.max(q.bottom, m.bottom) }; });
  ok('badge popover beside, not over, the badge', bt && ov(bt, bb) === 0, JSON.stringify([bt && [bt.left, bt.top, bt.right, bt.bottom].map(Math.round), Object.values(bb).map(Math.round)]));
  ok('a mark click does not open its row', p.url() === url0 && !(await p.$('aside.panel, .sheet-panel[open]')));
  await ctx.close();
}
{
  // 12 to 14
  const ctx = await b.newContext({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true, reducedMotion: 'reduce' });
  const p = await ctx.newPage(); await p.goto(base + '/t/1/vault', { waitUntil: 'networkidle' }); await settle(p, 800);
  const m = p.locator('[data-component="InfoTip"] button').first(); await m.scrollIntoViewIfNeeded(); const box = await m.boundingBox();
  await p.touchscreen.tap(box.x + box.width / 2, box.y + box.height / 2); await settle(p);
  const t = await bubble(p); ok('phone: tap opens', !!t, t ? JSON.stringify(t.text.slice(0, 50)) : '');
  ok('phone: inside the screen', t && t.left >= 0 && t.right <= 390);
  await p.touchscreen.tap(195, 120); await settle(p); ok('phone: tap outside closes', !(await bubble(p)));
  await ctx.close();
}
{
  // 15: a chart's label (the spend chart on Controls is labelled by "Spent since 00:00 UTC") opens, clear of the chart
  const ctx = await b.newContext({ viewport: { width: 1440, height: 900 }, reducedMotion: 'reduce' });
  const p = await ctx.newPage(); await p.goto(base + '/t/1/controls', { waitUntil: 'networkidle' }); await settle(p, 800);
  const m = p.locator('.spend-h [data-component="InfoTip"] > button').first();
  await m.focus(); await p.keyboard.press('Shift+Tab'); await p.keyboard.press('Tab'); await settle(p);
  const t = await bubble(p);
  const chart = await p.locator('.spend svg').first().boundingBox();
  ok('chart label opens', !!t && (!chart || ov(t, { left: chart.x, top: chart.y, right: chart.x + chart.width, bottom: chart.y + chart.height }) === 0), t ? JSON.stringify(t.text.slice(0, 50)) : '');
  await ctx.close();
}
console.log(res.join('\n'));

if (process.argv.includes('--inventory')) {
  const SEL = [['column', 'th, [role="columnheader"], .pr.ph > span'], ['heading', '.bar > span:first-child, .stage-body h2, .below h2, .why-h h2, .memo-h h3, .lab, .grp, .fx-k > span, dt, .sigs-h > b, .spend .of, .rt-h'], ['badge', '.stampmark, .st-w > span > b'], ['chart', 'svg text']];
  const PAGES = ['/t/1', '/t/1/vault', '/t/1/controls', '/t/1/cases', '/t/1/cases/1', '/t/1/cases/1/proposal', '/t/1/record', '/t/1/reviews', '/account'];
  const ctx = await b.newContext({ viewport: { width: 1440, height: 900 }, reducedMotion: 'reduce' });
  for (const path of PAGES) {
    const p = await ctx.newPage(); await p.goto(base + path, { waitUntil: 'networkidle' }); await settle(p, 700);
    const r = await p.evaluate((SEL) => {
      const out = [], seen = new Set(), H = window.__help, pg = H.page();
      for (const [kind, sel] of SEL) document.querySelectorAll(sel).forEach((el) => {
        if (!el.getBoundingClientRect().width || el.closest('.top, .nav, .tabbar, [data-infotip-bubble], .sr-only')) return;
        const t = Array.from(el.childNodes).filter((n) => !(n.nodeType === 1 && n.matches('[data-component="InfoTip"], .help-w'))).map((n) => n.textContent).join(' ').replace(/\s+/g, ' ').trim();
        if (!t || t.length > 48 || /^[\d$.,%:+\-–x ]+$/.test(t)) return;
        const k = kind + '|' + t; if (seen.has(k)) return; seen.add(k);
        const has = !!H.helpFor(pg, t), mark = !!el.querySelector('[data-component="InfoTip"]') || el.closest('[data-component="InfoTip"]') || el.closest('.hb')?.querySelector('[data-component="InfoTip"]') || el.nextElementSibling?.matches?.('[data-component="InfoTip"]');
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
