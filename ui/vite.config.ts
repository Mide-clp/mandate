import { svelte } from '@sveltejs/vite-plugin-svelte';
import { defineConfig } from 'vitest/config';

/**
 * platform/ui's own build: the stories app (stories/index.html), which renders every shared component in every
 * state in Paper and Night, with motion full, reduced and none. `npm run build` writes dist/, which the motion gate
 * reads (`npm run check:motion`) and the story tests serve. Unit tests run under vitest in node.
 */
export default defineConfig({
  root: 'stories',
  publicDir: 'public',
  base: './',
  plugins: [svelte()],
  build: { outDir: '../dist', emptyOutDir: true, target: 'es2022' },
  server: { fs: { allow: ['..'] } },
  test: { root: '.', include: ['tests/unit/**/*.test.ts'], environment: 'node' },
});
