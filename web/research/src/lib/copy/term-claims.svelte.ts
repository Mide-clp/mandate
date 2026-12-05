/**
 * First occurrence per page: a term gets its quick tip the first time it appears on a page, not every time. Each
 * <Termed> claims the slugs it wraps when it mounts and gives them back when it unmounts (a page change unmounts
 * the page), so the claims follow document order on every page.
 */
// eslint-disable-next-line svelte/prefer-svelte-reactivity -- bookkeeping, never rendered
const owners = new Map<string, symbol>();
export const claimTerm = (slug: string, owner: symbol) => {
  const o = owners.get(slug);
  if (!o) { owners.set(slug, owner); return true; }
  return o === owner;
};
export const releaseTerms = (owner: symbol) => { for (const [k, v] of owners) if (v === owner) owners.delete(k); };
