// /check?a={address} starts that check-up straight away; with no address the page asks for one.
import { redirect } from '@sveltejs/kit';

export const load = ({ url }: { url: URL }) => {
  const a = (url.searchParams.get('a') ?? '').trim();
  if (a) redirect(307, `/checkup?a=${encodeURIComponent(a)}`);
};
