// /checkup with no address has nothing to check: Squads (/check) asks for one.
import { redirect } from '@sveltejs/kit';

export const load = ({ url }: { url: URL }) => {
  if (!(url.searchParams.get('a') ?? '').trim()) redirect(307, '/check');
};
