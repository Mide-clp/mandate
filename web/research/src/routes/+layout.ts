import { redirect } from '@sveltejs/kit';
import { legacyTarget } from '#lib/nav/legacy';

export const ssr = false;
export const prerender = false;

export const load = ({ url }: { url: URL }) => {
  const hash = typeof location === 'undefined' ? '' : location.hash;
  const to = legacyTarget(url.pathname, url.search, hash);
  if (to) redirect(301, to);
};
