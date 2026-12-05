// /checkup with no address has nothing to check: Home has the paste box (audit S10).
import { redirect } from '@sveltejs/kit';

export const load = ({ url }: { url: URL }) => {
  if (!(url.searchParams.get('a') ?? '').trim()) redirect(307, '/');
};
