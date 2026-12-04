// Phone tap targets (review 1, phone notes). Usage: PLAYWRIGHT_FROM=<dir with playwright> node tests/targets.mjs [base]: the coordinator's sweep, measuring the tap area a finger actually gets: from each target's
// centre, how far elementFromPoint still lands on it (its ::after hit area counts; a neighbour on top does not).
import { createRequire } from 'node:module';
const require = createRequire((process.env.PLAYWRIGHT_FROM ?? '.') + '/');
const { chromium } = require('playwright');
const base = process.argv[2] ?? 'http://127.0.0.1:18803';
const b = await chromium.launch();
const pages = ['/', '/checkup/fxsquads?fixture=squads', '/checkup/fxat2?fixture=at2', '/checkup/fxwallet?fixture=wallet', '/r/fxshared?fixture=shared', '/t/1', '/t/1/vault', '/t/1/cases', '/t/1/cases/1', '/t/1/cases/1/proposal', '/t/1/record', '/t/1/reviews', '/t/1/controls', '/t/1/more', '/account', '/nope'];
for (const scheme of ['light', 'dark']) for (const path of pages) {
  const p = await b.newPage({ viewport: { width: 390, height: 844 }, colorScheme: scheme, hasTouch: true, isMobile: true });
  await p.goto(base + path, { waitUntil: 'networkidle' }); await p.waitForTimeout(500);
  const r = await p.evaluate(async () => {
    const out = { sideways: document.documentElement.scrollWidth > window.innerWidth + 1, small: [] };
    const els = [...document.querySelectorAll('a[href], button, [role=button], [role=tab], input, select, [tabindex="0"]')];
    for (const el of els) {
      let bx = el.getBoundingClientRect(); const cs = getComputedStyle(el);
      if (!bx.width || !bx.height || cs.visibility === 'hidden' || cs.display === 'none' || el.closest('.sr-only')) continue;
      if (getComputedStyle(el.closest('.panel') ?? el).position !== 'fixed') { el.scrollIntoView({ block: 'center', inline: 'nearest' }); bx = el.getBoundingClientRect(); }
      const cx = bx.left + bx.width / 2, cy = bx.top + bx.height / 2;
      if (cy < 0 || cy > innerHeight) continue; // a closed sheet's body, off screen
      const on = (x, y) => { const t = document.elementFromPoint(x, y); return !!t && (t === el || el.contains(t)); };
      if (!document.elementFromPoint(cx, cy)) continue; // off screen
      let clipped = false; for (let a = el.parentElement; a; a = a.parentElement) { const o = getComputedStyle(a); if (o.overflow !== 'visible') { const q = a.getBoundingClientRect(); if (cx < q.left || cx > q.right || cy < q.top || cy > q.bottom) clipped = true; } }
      if (clipped) continue; // inside a closed disclosure: not on screen until it opens
      if (!on(cx, cy)) { out.small.push(`${name(el)} covered`); continue; }
      const reach = (dx, dy) => { let n = 0; while (n < 40 && on(cx + dx * (n + 1), cy + dy * (n + 1))) n++; return n; };
      const w = reach(-1, 0) + reach(1, 0) + 1, h = reach(0, -1) + reach(0, 1) + 1;
      const inline = el.tagName === 'A' && getComputedStyle(el).display === 'inline' && /\w/.test((el.parentElement?.textContent ?? '').replace(el.textContent ?? '', ''));
      if (w < 44 || h < 44) out.small.push(`${name(el)} ${w}x${h}${inline ? ' (inline link in text)' : ''}`);
    }
    function name(el) { return (el.getAttribute('aria-label') || el.textContent || el.tagName).trim().replace(/\s+/g, ' ').slice(0, 40); }
    return out;
  });
  console.log(scheme, path, r.sideways ? 'SIDEWAYS SCROLL' : 'ok', '| small:', [...new Set(r.small)].join('; '));
  await p.close();
}
await b.close();
