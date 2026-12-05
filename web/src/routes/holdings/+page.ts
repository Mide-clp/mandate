// Holdings is now Wallets: the old address keeps working.
import { redirect } from '@sveltejs/kit';

export const load = ({ url }: { url: URL }) => {
  redirect(308, '/wallet' + url.search);
};
