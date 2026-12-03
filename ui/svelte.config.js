// For apps that use @platform/ui from source: svelte-check and the language server find this file before
// vite.config.ts, which needs the platform's own node_modules. It imports nothing; Svelte 5 reads the components'
// TypeScript without a preprocessor.
export default {};
