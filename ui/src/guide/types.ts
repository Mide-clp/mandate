/**
 * The Guide's content shapes (platform/ui guide, PLATFORM-CHANGES S6). Every word on a Guide is the app's: these types
 * carry it in, and the parts render it. Nothing here names an app, a service or a path.
 */
import type { GlossaryTerm } from '../context/glossary.svelte';

/** A link into the app ("Open Policy"), or into the glossary (slug of a term). */
export type GuideLink = { label: string; href: string };
export type GuideWord = { slug: string; label: string };

/** One illustrated feature: "You stay in charge" items and "What you can do" use-case cards. */
export type GuideFeature = {
  id: string; kicker: string; title: string; line: string; body?: string[];
  points?: { label: string; text: string }[];
  where?: GuideLink[]; words?: GuideWord[];
};

/** One line of "A tour of the pages": a screen's name and its one job, opening into its detail. */
export type TourPage = {
  id: string; name: string; kicker?: string; line: string; shows?: string; todo?: string[];
  words?: string[]; href?: string; chord?: string;
  /** A page reached from another page, listed under the second heading. */
  detail?: boolean;
};

/** A glossary entry (the shared context's term, with its topic). */
export type GuideTerm = GlossaryTerm;
export type TermGroup = { id: string; label: string; line?: string };

/** One shortcut row and the groups the Keys part shows, in order. */
export type KeyRow = { group: string; label: string; keys: string[] };
export type KeyGroup = { id: string; line?: string };

/** One row of a "Right now" block: a name, the figure read live, an optional note and tone. */
export type LiveRow = { k: string; v: string; note?: string; tone?: 'wait' | 'off' };

/** One plate of the construction drawing: its number is its place; the drawing is the app's snippet. */
export type Plate = { id: string; title: string; note?: string };
