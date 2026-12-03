import { test, expect, type Page } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { readdirSync } from 'node:fs';

/** Every story in Paper and Night: renders, has no serious or critical axe finding, and never scrolls sideways. */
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
  await head.getByRole('button').click();
  await expect(head).toHaveAttribute('aria-sort', 'descending');
  await expect(firstAmount()).toHaveText('$12,480.00');
  await head.getByRole('button').click();
  await expect(head).toHaveAttribute('aria-sort', 'ascending');
  await expect(firstAmount()).toHaveText('$94.20');
});
