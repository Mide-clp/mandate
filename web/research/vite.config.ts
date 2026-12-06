import tailwindcss from '@tailwindcss/vite';
import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig, type Plugin } from 'vite';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

/**
 * The four breakpoints are declared once, as @custom-media in src/lib/base.css (layout skill). Lightning CSS expands
 * custom media per stylesheet, so a component <style> block that uses (--bp-*) gets those same four lines prepended
 * here, read from base.css; nothing else declares a breakpoint.
 */
export const breakpoints = (): Plugin => {
  const decls = readFileSync(new URL('./src/lib/base.css', import.meta.url), 'utf8').split('\n').filter((l) => l.startsWith('@custom-media')).join('\n');
  return {
    name: 'mandate-breakpoints',
    enforce: 'pre',
    transform(code, id) {
      if (!/[?&]type=style/.test(id) || !code.includes('(--bp-') || id.includes('base.css')) return null;
      return { code: `${decls}\n${code}`, map: null };
    },
  };
};

const core = process.env.MANDATE_CORE ?? 'http://127.0.0.1:8803';
// Dev only: RESEARCH_CORE names a research core reached directly; /api/research/x is then sent to its /api/x.
const direct = process.env.RESEARCH_CORE;
const proxy = { ...(direct ? { '/api/research': { target: direct, rewrite: (p: string) => p.replace(/^\/api\/research\/healthz/, '/healthz').replace(/^\/api\/research/, '/api') } } : {}), '/api': core, '/auth': core };

/** The platform design system's shared code (decision D23), linked as @platform/ui. One copy of each runtime the
 *  package shares with the console, and the package's folder readable by the dev server. */
export const platformUi = { dedupe: ['svelte', 'bits-ui', '@lucide/svelte', 'three', '@tanstack/svelte-table'], allow: fileURLToPath(new URL('./vendor/platform-ui', import.meta.url)) };

/** Static single-page build served by the Go core from console/build. */
export default defineConfig({
  plugins: [
    breakpoints(),
    tailwindcss(),
    sveltekit({
      adapter: adapter({ pages: '../build/research', assets: '../build/research', fallback: 'console.html', strict: false }),
      // Absolute asset paths so the compiled CSS keeps url(/fonts/...) (typography skill check) for the SPA served at /.
      paths: { base: '/research', relative: false },
    }),
  ],
  // Lightning CSS expands the four @custom-media breakpoints declared once in src/lib/base.css.
  css: { transformer: 'lightningcss', lightningcss: { drafts: { customMedia: true } } },
  // vite preview uses this proxy too. MANDATE_CORE lets Playwright point it at a stand-in core (tests/support/core.ts)
  // so a spec can hold real streams open and no test run ever reaches the live core.
  resolve: { dedupe: platformUi.dedupe },
  server: { fs: { allow: ['.', platformUi.allow] }, proxy },
});
