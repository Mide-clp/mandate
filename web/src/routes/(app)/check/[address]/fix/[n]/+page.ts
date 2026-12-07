// A fix Mandate proposed is now a suggestion; an old link to one opens the team's suggestions.
import { redirect } from '@sveltejs/kit';
export const load = ({ params }) => redirect(308, `/check/${encodeURIComponent(params.address ?? '')}/suggestions`);
