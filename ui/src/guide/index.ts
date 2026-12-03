/**
 * @platform/ui/guide (PLATFORM-CHANGES S6): the Guide's page parts, moved from the research console with every word
 * passed in, plus the PlateStepper for the construction drawing that opens every app's Guide. The film, the Journey
 * and the isometric kit stay in the research console.
 */
export { default as GuideBody, type GuidePart } from './GuideBody.svelte';
export { default as Feature } from './Feature.svelte';
export { default as Tour } from './Tour.svelte';
export { default as Glossary } from './Glossary.svelte';
export { default as Keys } from './Keys.svelte';
export { default as LiveFigures } from './LiveFigures.svelte';
export { default as PlateStepper } from './PlateStepper.svelte';
export { Live, createLive, fill, type Figures, type LiveReader } from './live.svelte';
export { matchTerms, aliasesOf, findTerm } from './glossary';
export type { GuideFeature, GuideLink, GuideWord, TourPage, GuideTerm, TermGroup, KeyRow, KeyGroup, LiveRow, Plate } from './types';
