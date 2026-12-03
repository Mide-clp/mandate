import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

// Dev on 5803 against a core on 8803 (MANDATE_CORE to change it). @platform/ui is read from source
// (../platform/ui/src, see svelte.config.js); its imports of svelte resolve from this app's node_modules.
const core = (globalThis as { process?: { env: Record<string, string | undefined> } }).process?.env.MANDATE_CORE || 'http://127.0.0.1:8803';

export default defineConfig({
  plugins: [sveltekit()],
  resolve: { dedupe: ['svelte'] },
  server: {
    port: 5803,
    strictPort: true,
    fs: { allow: ['..'] },
    proxy: { '/api': core, '/auth': core }
  }
});
