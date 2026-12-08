// Mandate gives suggestions, not fixes. A link to a fix opens the team's suggestions.
import { redirect } from '@sveltejs/kit';
export const load = ({ params }) => redirect(308, `/check/${encodeURIComponent(params.address ?? '')}/suggestions`);
