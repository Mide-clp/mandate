/**
 * The 3D medallion (platform/ui, decision D23). Specimen renders a subject with its nodes in orbit and falls back to
 * the flat struck face; SpecimenMark is the face at mark size. three is loaded only when a Specimen mounts.
 */
export { default as Specimen } from './Specimen.svelte';
export { default as SpecimenMark } from './SpecimenMark.svelte';
export type { SpecimenSubject, SpecimenNode, SpecimenStance } from './types';
export { symbolOf, hueOf, webglProbe, thumbnail as faceThumbnail, paintFace, RESEARCH_WORDS, type Inscription, type FaceSubject } from './face';
export { createSpecimen, type SpecimenInput, type SpecimenClaim, type SpecimenHandle } from './stage';
