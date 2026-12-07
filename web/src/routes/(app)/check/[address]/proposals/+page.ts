// Proposals became Suggestions: Mandate suggests the change and a member proposes it in Squads. Old links land there.
import { redirect } from '@sveltejs/kit';
export const load = ({ params }) => redirect(308, `/check/${encodeURIComponent(params.address ?? '')}/suggestions`);
