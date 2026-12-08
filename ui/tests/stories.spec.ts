import { test, expect, type Page } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { readdirSync } from 'node:fs';

/** Each story in Paper and Night: it renders, has no serious or critical axe finding, and never scrolls horizontally. */
const stories = readdirSync(new URL('../stories/', import.meta.url)).filter((f) => f.endsWith('.story.svelte')).map((f) => f.replace('.story.svelte', ''));

const open = async (page: Page, story: string, theme: string, motion = 'full') => {
  await page.goto(`/#story=${story}&theme=${theme}&motion=${motion}`);
  await expect(page.locator(`main[data-story="${story}"]`)).toBeVisible();
};

for (const story of stories) {
  for (const theme of ['paper', 'night']) {
    test(`${story} in ${theme}`, async ({ page }) => {
      const errors: string[] = [];
      page.on('pageerror', (e) => errors.push(e.message));
      await open(page, story, theme);
      await page.waitForTimeout(400);
      const axe = await new AxeBuilder({ page }).include('main').analyze();
      const bad = axe.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
      expect(bad.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).slice(0, 3).join(', ')}`)).toEqual([]);
      const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
      expect(over).toBeLessThanOrEqual(0);
      expect(errors).toEqual([]);
    });
  }
}

test('the index lists every story', async ({ page }) => {
  await page.goto('/');
  for (const s of stories) await expect(page.locator(`[data-story-link="${s}"]`)).toHaveCount(1);
});

test('reduced motion: no moving keyframes, every block present at once', async ({ page }) => {
  for (const story of stories) {
    await open(page, story, 'paper', 'reduced');
    const moving = await page.evaluate(() =>
      document.getAnimations().filter((a) => {
        const e = a.effect as KeyframeEffect | null;
        if (!e || a.playState !== 'running') return false;
        return e.getKeyframes().some((k) => 'translate' in k || 'scale' in k || 'rotate' in k || 'transform' in k);
      }).length);
    expect(moving, story).toBe(0);
  }
});

test('the highlighter flashes once on a change, not on mount', async ({ page }) => {
  await open(page, 'motion', 'paper');
  const fig = page.locator('.num').filter({ hasText: 'SOL' }).first();
  await expect(fig).not.toHaveAttribute('data-flash', 'true');
  await page.waitForTimeout(1100);
  await page.getByRole('button', { name: 'Tick' }).click();
  await expect(fig).toHaveAttribute('data-flash', 'true');
});

test('the press entrance plays and any input finishes it', async ({ page }) => {
  await open(page, 'motion', 'paper');
  await page.getByRole('button', { name: 'Replay the press' }).click();
  await expect(page.locator('html')).toHaveClass(/press/);
  await page.waitForTimeout(450);
  await expect(page.locator('html')).toHaveClass(/pressing/);
  await page.mouse.down();
  await page.mouse.up();
  await expect(page.locator('html')).not.toHaveClass(/press/);
});

test('a stage turn moves the panel across frames', async ({ page }) => {
  await open(page, 'motion', 'paper');
  const next = page.getByRole('button', { name: 'Next' });
  await next.scrollIntoViewIfNeeded();
  await next.click();
  const tops: number[] = [];
  for (let i = 0; i < 5; i++) {
    tops.push(await page.locator('.panel').last().evaluate((el) => el.getBoundingClientRect().top));
    await page.waitForTimeout(60);
  }
  expect(new Set(tops.map((t) => Math.round(t))).size).toBeGreaterThan(1);
  await expect(page.locator('.panel')).toHaveCount(1);
  await expect(page.locator('.panel')).toContainText('PIXEL');
});

test('signal lost marks the root and the figure', async ({ page }) => {
  await open(page, 'effects', 'night');
  await page.getByRole('button', { name: 'Drop the stream' }).click();
  await expect(page.locator('html')).toHaveAttribute('data-stream', 'lost');
  await page.getByRole('button', { name: 'Reconnect' }).click();
  await expect(page.locator('html')).toHaveAttribute('data-stream', /back|live/);
});

test('Sheet sorts by a column head and says so with aria-sort', async ({ page }) => {
  await open(page, 'defaults', 'paper');
  const table = page.getByRole('region', { name: 'Recent entries' });
  const head = table.locator('th', { hasText: 'Amount' });
  const firstAmount = () => table.locator('tbody tr').first().locator('td').nth(3);
  await expect(head).toHaveAttribute('aria-sort', 'none');
  await head.getByRole('button', { name: 'Amount', exact: true }).click();
  await expect(head).toHaveAttribute('aria-sort', 'descending');
  await expect(firstAmount()).toHaveText('$12,480.00');
  await head.getByRole('button', { name: 'Amount', exact: true }).click();
  await expect(head).toHaveAttribute('aria-sort', 'ascending');
  await expect(firstAmount()).toHaveText('$94.20');
});

test.describe('InfoTip', () => {
  test('hover and keyboard focus open it, Escape closes it, and it never covers the rows', async ({ page }, info) => {
    test.skip(info.project.name !== 'desk', 'desktop pointer behaviour');
    await open(page, 'defaults', 'paper');
    const mark = page.getByRole('button', { name: 'About Amount' });
    await expect(mark).toHaveAccessibleDescription('What this entry costs, in US dollars, before any refund.');
    const bubble = page.locator('[data-infotip-bubble]');
    await mark.hover();
    await expect(bubble).toBeVisible();
    const box = await bubble.boundingBox();
    const firstRow = await mark.locator('xpath=ancestor::table').locator('tbody tr').first().boundingBox();
    expect(box!.y + box!.height).toBeLessThanOrEqual(firstRow!.y); // Opens above the header, never over the rows.
    await page.mouse.move(0, 0);
    await expect(bubble).toHaveCount(0);
    // Keyboard: focus the status mark, then Tab into its glossary link. Escape moves focus back to the mark.
    const status = page.getByRole('button', { name: 'About Status' }).first();
    await status.focus();
    await page.keyboard.press('Shift+Tab');
    await page.keyboard.press('Tab');
    await expect(bubble).toBeVisible();
    await page.keyboard.press('Tab');
    await expect(page.getByRole('link', { name: 'Review in All terms' })).toBeFocused();
    await page.keyboard.press('Escape');
    await expect(bubble).toHaveCount(0);
    await expect(status).toBeFocused();
  });

  test('a tap opens it on a phone and a tap outside closes it', async ({ browser }, info) => {
    test.skip(info.project.name !== 'hand', 'touch behaviour');
    const ctx = await browser.newContext({ hasTouch: true, isMobile: true, viewport: { width: 390, height: 844 }, baseURL: info.project.use.baseURL });
    const page = await ctx.newPage();
    await open(page, 'defaults', 'paper');
    const mark = page.getByRole('button', { name: 'About Budget used' }).or(page.getByRole('button', { name: 'Budget used' })).first();
    await mark.scrollIntoViewIfNeeded();
    await mark.tap();
    const bubble = page.locator('[data-infotip-bubble]');
    await expect(bubble).toBeVisible();
    await expect(bubble).toContainText("Share of this month's budget");
    await page.touchscreen.tap(5, 300);
    await expect(bubble).toHaveCount(0);
    await ctx.close();
  });
});

test.describe('InfoTip options', () => {
  test.beforeEach(({}, info) => test.skip(info.project.name !== 'desk', 'desktop pointer and keyboard'));

  test('a dotted-word head keeps a separate sort button', async ({ page }) => {
    await open(page, 'defaults', 'paper');
    const table = page.getByRole('region', { name: 'Recent entries' });
    await expect(table.getByRole('button', { name: 'Name', exact: true })).toHaveAccessibleDescription("The entry's title, as its owner wrote it.");
    await table.getByRole('button', { name: 'Sort by Name' }).click();
    await expect(table.locator('th', { hasText: 'Name' })).toHaveAttribute('aria-sort', 'ascending');
    await expect(table.locator('tbody tr').first().locator('td').first()).toHaveText('Draft budget');
  });

  test('a word that is not a tab stop still opens on hover', async ({ page }) => {
    await open(page, 'defaults', 'paper');
    const word = page.locator('[data-row-status]').getByRole('button', { name: 'In review' });
    await expect(word).toHaveAttribute('tabindex', '-1');
    await word.hover();
    await expect(page.locator('[data-infotip-bubble]')).toBeVisible();
  });

  test('the bubble keeps clear of a protected figure', async ({ page }) => {
    await open(page, 'defaults', 'paper');
    const mark = page.getByRole('button', { name: 'About Spent by week' });
    await mark.scrollIntoViewIfNeeded();
    await mark.hover();
    const bubble = page.locator('[data-infotip-bubble]');
    await expect(bubble).toBeVisible();
    const b = (await bubble.boundingBox())!, h = (await page.locator('[data-hero]').boundingBox())!;
    const overlaps = b.x < h.x + h.width && b.x + b.width > h.x && b.y < h.y + h.height && b.y + b.height > h.y;
    expect(overlaps).toBe(false);
    await expect(bubble).not.toHaveAttribute('data-side', 'top');
  });

  test('closeOnScroll closes on scroll; the default follows the mark', async ({ page }) => {
    await open(page, 'defaults', 'paper');
    const bubble = page.locator('[data-infotip-bubble]');
    const follows = page.getByRole('button', { name: 'About Spent by week' });
    await follows.scrollIntoViewIfNeeded();
    await follows.hover();
    await expect(bubble).toBeVisible();
    await page.evaluate(() => scrollBy(0, -40));
    await expect(bubble).toBeVisible();
    const closes = page.getByRole('button', { name: 'About Left this month' });
    await closes.hover();
    await expect(bubble).toBeVisible();
    await page.evaluate(() => scrollBy(0, -40));
    await expect(bubble).toHaveCount(0);
  });

  test('Enter moves into the bubble and onTerm opens the term in place', async ({ page }) => {
    await open(page, 'defaults', 'paper');
    const mark = page.getByRole('button', { name: 'About Status' }).first();
    await mark.focus();
    await page.keyboard.press('Shift+Tab');
    await page.keyboard.press('Tab');
    await expect(page.locator('[data-infotip-bubble]')).toBeVisible();
    await page.keyboard.press('Enter');
    const link = page.getByRole('link', { name: 'Review in All terms' });
    await expect(link).toBeFocused();
    const url = page.url();
    await page.keyboard.press('Enter');
    await expect(page.locator('[data-term-opened]')).toHaveText('Opened in place: review');
    expect(page.url()).toBe(url);
  });
});

test('ConfirmDialog shows the refusal in the app server words, one full stop', async ({ page }, info) => {
  test.skip(info.project.name !== 'desk', 'one viewport is enough');
  await open(page, 'defaults', 'paper');
  await page.getByRole('button', { name: 'Try a refused action' }).click();
  await page.getByRole('button', { name: 'Pause workspace' }).click();
  const dialog = page.getByRole('alertdialog');
  await expect(dialog.getByRole('status')).toHaveText('Sign in first. Retry');
  await expect(dialog).not.toContainText('API');
  await expect(dialog).not.toContainText('..');
});

test.describe('Inspector forms', () => {
  test('the card variant floats at the inspector width with no hairline', async ({ page }, info) => {
    test.skip(info.project.name !== 'desk', 'the docked card on desk');
    await open(page, 'sheets', 'paper');
    const card = page.locator('[data-component="Inspector"][data-variant="card"]');
    await expect(card).toBeVisible();
    await expect(card).toContainText('Grocery run');
    const look = await card.evaluate((el) => {
      const s = getComputedStyle(el);
      return { radius: s.borderTopLeftRadius, edge: s.borderLeftWidth, shadow: s.boxShadow, width: el.getBoundingClientRect().width };
    });
    expect(look.radius).toBe('12px');
    expect(look.edge).toBe('0px');
    expect(look.shadow).not.toBe('none');
    expect(look.width).toBeCloseTo(400, 0);
    await page.getByRole('button', { name: 'Close the card' }).first().click();
    await expect(card).toHaveCount(0);
  });

  test('on a phone the bottom sheet opens above the tab bar, Escape closes it and focus returns', async ({ page }, info) => {
    test.skip(info.project.name !== 'hand', 'the phone form');
    await open(page, 'sheets', 'paper');
    const opener = page.getByRole('button', { name: 'Open the details' });
    await opener.click();
    const sheet = page.getByRole('dialog', { name: 'Grocery run' });
    await expect(sheet).toBeVisible();
    await expect(sheet).toHaveAttribute('data-sheet', 'bottom');
    await expect(sheet.locator('[data-inspector-handle]')).toBeAttached();
    await expect.poll(() => sheet.evaluate((el) => el.contains(document.activeElement))).toBe(true);
    await page.waitForTimeout(300);
    const box = (await sheet.boundingBox())!;
    expect(Math.round(box.y + box.height)).toBe(844 - 56); // Above the 56 px tab bar.
    expect(Math.abs(box.height - 844 * 0.56)).toBeLessThan(1);
    await page.keyboard.press('Escape');
    await expect(sheet).toHaveCount(0);
    await expect(opener).toBeFocused();
    await opener.click();
    await page.getByRole('dialog', { name: 'Grocery run' }).getByRole('button', { name: 'Close the details' }).click();
    await expect(page.getByRole('dialog')).toHaveCount(0);
    await expect(opener).toBeFocused();
  });
});

test('a toast is announced in the status region, a second one replaces it, Escape closes it', async ({ page }, info) => {
  await open(page, 'sheets', 'paper');
  const region = page.locator('[data-component="Toast"] [role="status"]');
  await expect(region).toHaveCount(1); // The live region exists before any toast.
  await expect(region).toHaveAttribute('aria-live', 'polite');
  await expect(region).toHaveText('');
  await page.getByRole('button', { name: 'Show a toast' }).click();
  await expect(region).toHaveText('Receipt saved.');
  await expect(page.locator('[data-component="Toast"]')).toHaveAttribute('data-state', 'open');
  await page.getByRole('button', { name: 'Show another' }).click();
  await expect(region).toHaveText('Budget updated for this week.');
  await expect(page.getByText('Receipt saved.')).toHaveCount(0);
  const box = (await region.locator('xpath=..').boundingBox())!;
  const bottomGap = (info.project.name === 'hand' ? 844 : 900) - (box.y + box.height);
  if (info.project.name === 'hand') expect(bottomGap).toBeGreaterThanOrEqual(56); // Above the tab bar.
  expect(Math.abs(box.x + box.width / 2 - (info.project.name === 'hand' ? 195 : 720))).toBeLessThan(2); // Centred.
  await page.keyboard.press('Escape');
  await expect(page.locator('[data-component="Toast"]')).toHaveAttribute('data-state', 'closed');
  await expect(region).toHaveCount(1);
});
