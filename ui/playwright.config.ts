import { defineConfig, devices } from '@playwright/test';

/**
 * Story tests for platform/ui: the built stories app (npm run build) served by vite preview on its own port
 * (PW_PORT, default 4583; never 4173, 4273 or 4473, which other consoles' runs use). Two workers at most.
 */
const port = Number(process.env.PW_PORT ?? 4583);
// UI_DIST lets parallel runs build and serve their own copy (npx vite build --outDir ../dist-<name>).
const dist = process.env.UI_DIST ?? 'dist';
export default defineConfig({
  testDir: 'tests',
  testMatch: /.*\.spec\.ts/,
  workers: 2,
  fullyParallel: true,
  reporter: [['list']],
  use: { baseURL: `http://127.0.0.1:${port}`, trace: 'off' },
  webServer: { command: `npx vite preview --outDir ../${dist} --port ${port} --strictPort --host 127.0.0.1`, url: `http://127.0.0.1:${port}`, reuseExistingServer: false, timeout: 60_000 },
  projects: [
    { name: 'desk', use: { ...devices['Desktop Chrome'], viewport: { width: 1440, height: 900 } } },
    { name: 'hand', use: { ...devices['Desktop Chrome'], viewport: { width: 390, height: 844 }, hasTouch: false } },
  ],
});
