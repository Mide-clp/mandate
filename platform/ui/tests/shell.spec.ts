import { test, expect } from '@playwright/test';

test.describe('shell parts', () => {
  test.beforeEach(async ({ page }) => { await page.goto('/#story=shell&theme=paper&motion=full'); });

  test('the kill switch takes two steps', async ({ page }) => {
    await page.getByTestId('kill-switch').click();
    const dialog = page.getByRole('alertdialog');
    await expect(dialog).toBeVisible();
    await dialog.getByRole('button', { name: 'Stop everything' }).click();
    await expect(page.getByTestId('kill-switch')).toHaveText(/Resume/);
  });

  test('the command bar filters, searches and runs the chosen item', async ({ page }) => {
    await page.getByRole('button', { name: 'Command bar' }).click();
    await page.keyboard.type('fil');
    await expect(page.locator('.cmd-item')).toContainText(['Fills']);
    await page.keyboard.press('Enter');
    await expect(page.getByText('Went to Fills')).toBeVisible();
  });

  test('the shortcut sheet lists and filters', async ({ page }) => {
    await page.getByRole('button', { name: 'Keyboard shortcuts' }).click();
    await expect(page.locator('[data-component="ShortcutSheet"] .row')).toHaveCount(4);
    await page.getByRole('searchbox', { name: 'Filter shortcuts' }).fill('book');
    await expect(page.locator('[data-component="ShortcutSheet"] .row')).toHaveCount(2);
  });
});

test('sign-in: a wrong token shakes and stays, a right one unlocks and closes', async ({ page }) => {
  await page.goto('/#story=shell&theme=paper&motion=full');
  await page.getByRole('button', { name: 'Sign in' }).first().click();
  const dlg = page.locator('[data-component="SignInDialog"]');
  await expect(dlg).toBeVisible();
  await page.keyboard.type('wrong');
  await page.keyboard.press('Enter');
  await expect(dlg.getByRole('alert')).toBeVisible();
  await expect(dlg).toHaveAttribute('data-phase', 'error');
  await page.keyboard.type('right-token');
  await page.keyboard.press('Enter');
  await expect(dlg).toHaveAttribute('data-phase', 'success');
  await expect(page.getByText('Sign-in done')).toBeVisible({ timeout: 4000 });
});

test('the switcher lists every app and the platform pages, moves by keys and asks the console to open its kill switch', async ({ page }) => {
  await page.goto('/#story=switcher&theme=paper&motion=full');
  const sw = page.locator('[data-component="AppSwitcher"][data-current="research"]');
  await sw.getByRole('button', { name: 'Switch app or open a platform page' }).click();
  const menu = sw.getByRole('menu', { name: 'Apps and platform' });
  await expect(menu).toBeVisible();
  await expect(menu.locator('[data-app="research"][aria-current="true"]')).toContainText('you are here');
  await expect(menu.locator('a[data-app="meme"]')).toHaveAttribute('href', '/meme/');
  await expect(menu.locator('[data-platform-link="platform"]')).toHaveAttribute('href', '/platform');
  await expect(menu.locator('[data-platform-link="alerts"]')).toHaveAttribute('href', '/platform/notifications');
  await expect(menu.locator('[data-bell-split]')).toHaveText('1 Research · 1 Meme Desk · 1 Platform');
  await expect(menu.locator('[role="menuitem"]').first()).toBeFocused();
  await page.keyboard.press('ArrowDown');
  await expect(menu.locator('a[data-app="meme"]')).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(menu).toHaveCount(0);
  await sw.getByRole('button', { name: 'Switch app or open a platform page' }).click();
  await menu.locator('[data-kill]').click();
  await expect(page.locator('[data-killed]')).toHaveText('Kill switch asked 1 time.');
});

test('the bell links to the one Notification Center and names the split by app', async ({ page }) => {
  await page.goto('/#story=switcher&theme=paper&motion=full');
  const bell = page.locator('[data-component="PlatformBell"]').first();
  await expect(bell).toHaveAttribute('aria-label', 'Notifications for every app, 3 unread: 1 Research, 1 Meme Desk, 1 Platform');
  await page.getByRole('button', { name: 'One more unread' }).click();
  await expect(bell.locator('[data-bell-count]')).toHaveText('4');
});

test('wallet sign-in: signs in to a short address; a refusal reads as cancelled; a server refusal offers Try again', async ({ page }) => {
  await page.goto('/#story=wallet&theme=paper&motion=full');
  const all = page.locator('[data-component="WalletSignIn"]');
  await all.nth(0).getByRole('button', { name: 'Connect a wallet' }).click();
  await expect(all.nth(0)).toHaveAttribute('data-phase', 'signed', { timeout: 5000 });
  await expect(all.nth(0)).toContainText('Signed in as ExampL...XXXX');
  await all.nth(1).getByRole('button', { name: 'Connect a wallet' }).click();
  await expect(all.nth(1)).toHaveAttribute('data-phase', 'cancelled', { timeout: 5000 });
  await expect(all.nth(1).getByRole('alert')).toHaveCount(0);
  await all.nth(2).getByRole('button', { name: 'Connect a wallet' }).click();
  await expect(all.nth(2)).toHaveAttribute('data-phase', 'error', { timeout: 5000 });
  await expect(all.nth(2).getByRole('alert')).toContainText('The signature was not accepted');
  await expect(all.nth(2).getByRole('button', { name: 'Try again' })).toBeVisible();
  await expect(page.locator('[data-component="WalletSignIn"] input')).toHaveCount(0);
});
