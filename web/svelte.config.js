import adapter from '@sveltejs/adapter-static';
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';

/* A single-page build. The core serves build/, with index.html for every app route (core/internal/api/web.go).
   The build writes the page's CSP as a meta tag, with a hash for each inline script from SvelteKit.
   The core adds frame-ancestors as a header. */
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
        // Coin logos in the search list come only from CoinGecko's image host.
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
