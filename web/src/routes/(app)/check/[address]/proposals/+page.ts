// Mandate suggests the change and a member proposes it in Squads. Links to /proposals go to the suggestions.
import { redirect } from '@sveltejs/kit';
export const load = ({ params }) => redirect(308, `/check/${encodeURIComponent(params.address ?? '')}/suggestions`);
