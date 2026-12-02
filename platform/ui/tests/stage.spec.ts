import { test, expect } from '@playwright/test';

test.describe('stage', () => {
  test.beforeEach(async ({ page }) => { await page.goto('/#story=stage&theme=paper&motion=full'); });

  test('F expands the stage and Escape returns', async ({ page }) => {
    const frame = page.locator('[data-component="Stage"]');
    await expect(frame).not.toHaveClass(/focus/);
    await page.keyboard.press('f');
    await expect(frame).toHaveClass(/focus/);
    await page.keyboard.press('Escape');
    await expect(frame).not.toHaveClass(/focus/);
  });

  test('] steps forward and the panel swaps', async ({ page }) => {
    await page.keyboard.press(']');
    await expect(page.locator('[data-component="Stage"] .canvas')).toContainText('PIXEL');
  });

  test('tabs move with the arrow keys', async ({ page }) => {
    const tab = page.locator('[data-component="Stage"] [role="tab"]').first();
    await tab.focus();
    await page.keyboard.press('ArrowRight');
    await expect(page.locator('[data-component="Stage"] [role="tab"][aria-selected="true"]')).toContainText('Closed today');
  });
});
