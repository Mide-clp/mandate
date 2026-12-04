// How it works is not built yet (copy deck 4 Dec 2026, section 11): /guide goes to the front door until it is.
import { redirect } from '@sveltejs/kit';

export function load() {
  redirect(307, '/');
}
