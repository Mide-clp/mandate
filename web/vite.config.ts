import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

// The dev server runs on 5803, against a core on 8803. MANDATE_CORE changes the core.
// @platform/ui comes from source (../platform/ui/src, see svelte.config.js). Its svelte imports use this app's node_modules.
const core = (globalThis as { process?: { env: Record<string, string | undefined> } }).process?.env.MANDATE_CORE || 'http://127.0.0.1:8803';

export default defineConfig({
  plugins: [sveltekit()],
  resolve: { dedupe: ['svelte'] },
  server: {
    port: 5803,
    strictPort: true,
    fs: { allow: ['..'] },
    // A dev server on another port (1880x) writes as the core's own page, because the core allows only its listed origins.
    proxy: Object.fromEntries(['/api', '/auth'].map((k) => [k, { target: core, configure: (p: { on: (e: 'proxyReq', f: (r: { getHeader: (h: string) => unknown; setHeader: (h: string, v: string) => void }) => void) => void }) => p.on('proxyReq', (r) => { if (r.getHeader('origin')) r.setHeader('origin', new URL(core).origin); }) }]))
  }
});
