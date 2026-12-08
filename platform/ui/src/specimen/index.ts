/**
 * The 3D medallion. Specimen renders a subject with its nodes in orbit. Its fallback is the flat struck face.
 * SpecimenMark is the face at mark size. three loads only when a Specimen mounts.
 */
export { default as Specimen } from './Specimen.svelte';
export { default as SpecimenMark } from './SpecimenMark.svelte';
export type { SpecimenSubject, SpecimenNode, SpecimenStance } from './types';
export { symbolOf, hueOf, webglProbe, thumbnail as faceThumbnail, paintFace, type Inscription, type FaceSubject } from './face';
export { createSpecimen, type SpecimenInput, type SpecimenClaim, type SpecimenHandle } from './stage';
