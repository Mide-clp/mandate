import { test, expect } from '@playwright/test';

test('attribution: the guide\'s text forms, linked with the app\'s referral tag', async ({ page }) => {
  await page.goto('/#story=attribution&theme=paper&motion=full');
  const market = page.locator('[data-block="market-text"] [data-component="Attribution"]');
  await expect(market).toHaveText([/^Data provided by\s+CoinGecko/, /^Price data by\s+CoinGecko/, /^Source:\s+CoinGecko/, /^Powered by\s+CoinGecko API/]);
  await expect(market.nth(0).locator('a')).toHaveAttribute('href', 'https://www.coingecko.com?utm_source=tare&utm_medium=referral');
  await expect(market.nth(3).locator('a')).toHaveAttribute('href', 'https://www.coingecko.com/en/api/?utm_source=tare&utm_medium=referral');
  const chain = page.locator('[data-block="onchain-text"] [data-component="Attribution"]');
  await expect(chain).toHaveText([/^On-chain data provided by\s+GeckoTerminal/, /^Powered by\s+GeckoTerminal/, /^Source:\s+GeckoTerminal/, /^Powered by\s+CoinGecko API/]);
  await expect(chain.nth(0).locator('a')).toHaveAttribute('href', 'https://www.geckoterminal.com?utm_source=reckoner&utm_medium=referral');
  await expect(chain.nth(0).locator('a')).toHaveAttribute('rel', 'noopener noreferrer');
  await expect(page.locator('[data-block="earlier"] [data-component="Attribution"]').first()).toHaveText(/^Data provided by\s+CoinGecko/);
});

for (const theme of ['paper', 'night'] as const) {
  test(`attribution: the official logo for ${theme}, with the guide's lead words`, async ({ page }) => {
    await page.goto(`/#story=attribution&theme=${theme}&motion=full`);
    const rows = page.locator('[data-block="logo"] [data-component="Attribution"]');
    await expect(rows.locator('.lead')).toHaveText(['Data powered by', 'Price data provided by', 'On-chain data provided by', 'On-chain data powered by']);
    const shown = theme === 'night' ? 'night' : 'light';
    const hidden = theme === 'night' ? 'light' : 'night';
    for (let i = 0; i < 4; i++) {
      const img = rows.nth(i).locator(`img.${shown}`);
      await expect(img).toBeVisible();
      await expect(rows.nth(i).locator(`img.${hidden}`)).toBeHidden();
      await expect(img).toHaveAttribute('alt', i < 2 ? 'CoinGecko' : 'GeckoTerminal');
      expect(await img.evaluate((el: HTMLImageElement) => el.complete && el.naturalWidth > 0)).toBe(true);
    }
    await expect(rows.nth(2).locator('a')).toHaveAttribute('href', 'https://www.geckoterminal.com?utm_source=mandate&utm_medium=referral');
    if (process.env.ATTR_SHOT) await page.screenshot({ path: `${process.env.ATTR_SHOT}-${theme}-${test.info().project.name}.png`, fullPage: true });
  });
}
