/**
 * The style study (guide/study, 11 Oct 2026): three candidate directions for the Guide's pictures, each drawing the
 * same four scenes so the operator can compare like with like on /guide/styles. Nothing here is linked from the nav.
 */
import type { Component } from 'svelte';
import IsoListed from './iso/IsoListed.svelte';
import IsoDeepDive from './iso/IsoDeepDive.svelte';
import IsoDeepDiveLive from './iso/IsoDeepDiveLive.svelte';
import IsoDesk from './iso/IsoDesk.svelte';
import IsoGuardRails from './iso/IsoGuardRails.svelte';
import FlatListed from './flat/FlatListed.svelte';
import FlatDeepDive from './flat/FlatDeepDive.svelte';
import FlatDeepDiveLive from './flat/FlatDeepDiveLive.svelte';
import FlatDesk from './flat/FlatDesk.svelte';
import FlatGuardRails from './flat/FlatGuardRails.svelte';
import LayerListed from './layer/LayerListed.svelte';
import LayerDeepDive from './layer/LayerDeepDive.svelte';
import LayerDeepDiveLive from './layer/LayerDeepDiveLive.svelte';
import LayerDesk from './layer/LayerDesk.svelte';
import LayerGuardRails from './layer/LayerGuardRails.svelte';

export type SceneId = 'listed' | 'deep-dive' | 'your-desk' | 'guard-rails';

export const scenes: { id: SceneId; title: string; line: string }[] = [
  { id: 'listed', title: 'A coin is listed', line: 'A new coin appears and passes the safety checkpoint before anyone spends a cent on it.' },
  { id: 'deep-dive', title: 'The deep dive', line: 'Four researchers each bring their own tool, and the devil’s advocate argues the other side.' },
  { id: 'your-desk', title: 'Waiting on you', line: 'The finished case lands on your desk with three answers: Watch, Reject, Not now.' },
  { id: 'guard-rails', title: 'The guard rails', line: 'A daily budget, a switch for each AI, and the big stop button that halts everything.' },
];

export type Direction = {
  id: 'iso' | 'flat' | 'layer';
  name: string;
  kicker: string;
  about: string;
  motion: string;
  scenes: Partial<Record<SceneId, Component>>;
  live?: Component;
};

export const directions: Direction[] = [
  {
    id: 'iso', name: 'Workbench', kicker: 'Direction 1 · Isometric',
    about: 'Every idea becomes a small machine on one shared stage, drawn on a 2:1 isometric grid. Each object is three faces of one hue ramp, lit from the top left, with cast shadows and warm rim light; people are small and faceless so the mechanism stays the hero.',
    motion: 'Mechanical: parts tick, slide and blink in step, with short holds, like a model railway.',
    scenes: { listed: IsoListed, 'deep-dive': IsoDeepDive, 'your-desk': IsoDesk, 'guard-rails': IsoGuardRails },
    live: IsoDeepDiveLive,
  },
  {
    id: 'flat', name: 'Storybook', kicker: 'Direction 2 · Flat editorial',
    about: 'Characters carry the story: front-on scenes with real expressions, built from solid fills with no outlines, a shade shape on the side away from the light and a fine grain over every fill. Bold, simple objects, one organic ground shape behind each scene, red only for what stops or rejects.',
    motion: 'Character: blinks, nods and gestures with follow-through, on springy easing, staggered so the scene breathes.',
    scenes: { listed: FlatListed, 'deep-dive': FlatDeepDive, 'your-desk': FlatDesk, 'guard-rails': FlatGuardRails },
    live: FlatDeepDiveLive,
  },
  {
    id: 'layer', name: 'Diorama', kicker: 'Direction 3 · Layered 2.5D',
    about: 'Each scene is a paper diorama: four to five cut-paper planes from a hazy back wall to a near frame, each casting a soft shadow on the one behind, lit by one warm key light. Depth does the explaining: what happens first sits far away and small, what matters now comes forward.',
    motion: 'Depth: the planes drift at different rates, the light breathes and motes rise; slow, ambient loops.',
    scenes: { listed: LayerListed, 'deep-dive': LayerDeepDive, 'your-desk': LayerDesk, 'guard-rails': LayerGuardRails },
    live: LayerDeepDiveLive,
  },
];
