import adapter from '@sveltejs/adapter-static';
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';

/* A single-page build: the core serves build/ and falls back to index.html for every app route
   (core/internal/api/web.go). The page's CSP is written by the build as a meta tag with a hash for each
   inline script SvelteKit adds; the core adds frame-ancestors as a header. */
export default {
  preprocess: vitePreprocess(),
  kit: {
    adapter: adapter({ pages: 'build', assets: 'build', fallback: 'index.html', strict: false }),
    alias: { '@platform/ui': '../platform/ui/src' },
    csp: {
      mode: 'hash',
      directives: {
        'default-src': ['self'],
        'script-src': ['self'],
        'style-src': ['self', 'unsafe-inline'],
        // coin logos in the search list come from CoinGecko's image host, and from nowhere else
        'img-src': ['self', 'data:', 'https://coin-images.coingecko.com'],
        'font-src': ['self'],
        'connect-src': ['self'],
        'object-src': ['none'],
        'base-uri': ['self'],
        'form-action': ['self']
      }
    }
  }
};
