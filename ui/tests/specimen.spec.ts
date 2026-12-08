import { test, expect } from '@playwright/test';

/** The shared 3D medallion: it renders and turns with WebGL, falls back to the flat face, and frees its context. */
test.describe('specimen', () => {
  test.skip(({ viewport }) => (viewport?.width ?? 0) < 1000, 'desk only');

  test('renders and turns with WebGL (forced past a software rasteriser)', async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem('longtail_specimen', 'force'));
    await page.goto('/#story=specimen&theme=paper&motion=full');
    const stage = page.locator('[data-testid="stage3d"] [data-component="Specimen"]');
    await expect(stage).toHaveAttribute('data-state', 'ready', { timeout: 20_000 });
    const canvas = stage.locator('canvas');
    await canvas.scrollIntoViewIfNeeded();
    await page.waitForTimeout(800);
    const a = await canvas.screenshot();
    const box = (await canvas.boundingBox())!;
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    await page.mouse.down();
    await page.mouse.move(box.x + box.width / 2 + 140, box.y + box.height / 2, { steps: 8 });
    await page.mouse.up();
    await page.waitForTimeout(300);
    const b = await canvas.screenshot();
    expect(Buffer.compare(a, b)).not.toBe(0);
    await page.getByRole('button', { name: 'Next token' }).click();
    await expect(stage).toHaveAttribute('aria-label', /PIXEL medallion/);
  });

  test('falls back to the flat face without WebGL', async ({ page }) => {
    await page.addInitScript(() => {
      const orig = HTMLCanvasElement.prototype.getContext;
      // @ts-expect-error narrowing the overloads for the stub
      HTMLCanvasElement.prototype.getContext = function (kind: string, ...rest: unknown[]) { return /webgl/.test(kind) ? null : orig.call(this, kind, ...rest); };
    });
    await page.goto('/#story=specimen&theme=night&motion=full');
    const stage = page.locator('[data-testid="stage3d"] [data-component="Specimen"]');
    await expect(stage).toHaveAttribute('data-state', 'flat');
    await expect(stage.locator('img')).toHaveCount(1);
    await expect(stage.locator('circle.bead')).toHaveCount(6);
  });

  test('reduced motion shows the still face', async ({ page }) => {
    await page.goto('/#story=specimen&theme=paper&motion=reduced');
    await expect(page.locator('[data-testid="stage3d"] [data-component="Specimen"]')).toHaveAttribute('data-state', 'flat');
  });

  test('leaving the story disposes the WebGL context', async ({ page }) => {
    await page.addInitScript(() => {
      localStorage.setItem('longtail_specimen', 'force');
      const w = window as unknown as { __lost: number };
      w.__lost = 0;
      const orig = HTMLCanvasElement.prototype.getContext;
      // @ts-expect-error narrowing the overloads for the stub
      HTMLCanvasElement.prototype.getContext = function (kind: string, ...rest: unknown[]) {
        const ctx = orig.call(this, kind, ...rest);
        if (ctx && /webgl/.test(kind)) this.addEventListener('webglcontextlost', () => { w.__lost++; });
        return ctx;
      };
    });
    await page.goto('/#story=specimen&theme=paper&motion=full');
    await expect(page.locator('[data-testid="stage3d"] [data-component="Specimen"]')).toHaveAttribute('data-state', 'ready', { timeout: 20_000 });
    const before = await page.evaluate(() => (window as unknown as { __lost: number }).__lost);
    await page.goto('/#story=buttons&theme=paper&motion=full');
    await expect(page.locator('main[data-story="buttons"]')).toBeVisible();
    await expect.poll(() => page.evaluate(() => (window as unknown as { __lost: number }).__lost)).toBeGreaterThan(before);
    await expect(page.locator('[data-component="Specimen"] canvas')).toHaveCount(0);
  });
});
