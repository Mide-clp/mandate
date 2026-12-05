/**
 * The Guide's cast: one look per role, the same in the isometric scenes and the front-on close-ups, so a reader
 * meets the same people wherever the Guide draws them. Each entry is Person's props (clothes, hair, skin, glasses,
 * horns, mood); what each one holds is drawn by the scene. Generic, friendly and invented: no real people.
 * Skin tones are spread across the roles, and the red is the devil's advocate's alone.
 */
import type { Mood, Hair } from './Person.svelte';

export type Look = {
  shirt: string; pants: string; skin: string; hair: string; hairStyle: Hair; hairTone?: string; mood: Mood;
  glasses?: boolean; horns?: boolean; beard?: boolean; layer?: 'jacket' | 'vest' | 'cardigan'; layerTone?: string;
  lower?: 'pants' | 'skirt'; collar?: boolean;
};

export const cast = {
  /** You, the operator: a sage shirt under a sand cardigan, the one who decides. */
  you: { shirt: 'sg', pants: 'sl', skin: 'sk2', hair: 'ink', hairStyle: 'swoop', mood: 'calm', layer: 'cardigan', layerTone: 'sa' },
  /** The lookout on the listing dock: a sage jacket and a bob; works the spotlight that picks out the coin worth following. */
  scout: { shirt: 'sa', pants: 'sl', skin: 'sk3', hair: 'ink', hairStyle: 'bob', mood: 'focus', layer: 'jacket', layerTone: 'sg' },
  /** The safety inspector at the checkpoint: a slate cap and a sand vest, a clipboard. */
  inspector: { shirt: 'sl', pants: 'pl', skin: 'sk1', hair: 'sl3', hairStyle: 'cap', mood: 'focus', layer: 'vest', layerTone: 'sa' },
  /** The project researcher: glasses, a bun, a plum jacket; reads the project's own pages and plans. */
  project: { shirt: 'sa', pants: 'sl', skin: 'sk3', hair: 'ink', hairStyle: 'bun', mood: 'focus', glasses: true, layer: 'jacket', layerTone: 'pl' },
  /** The wallet data researcher: curls and a beard, a sage vest; follows the money on the blockchain. */
  wallet: { shirt: 'sl', pants: 'pl', skin: 'sk2', hair: 'ink', hairStyle: 'curly', mood: 'smile', beard: true, layer: 'vest', layerTone: 'sg' },
  /** The social media researcher: a sand head wrap, a slate top; listens to the chatter. */
  social: { shirt: 'sl', pants: 'sa', skin: 'sk3', hair: 'ink', hairStyle: 'wrap', hairTone: 'sa', mood: 'wonder', collar: true },
  /** The market story researcher: long auburn hair, a sand shirt; reads the price and the news. */
  market: { shirt: 'sa', pants: 'sl', skin: 'sk1', hair: 'sa3', hairStyle: 'long', mood: 'smile', collar: true },
  /** The devil's advocate: a red jumper and two small horns; argues the other side, on purpose. */
  devil: { shirt: 'rd', pants: 'pl', skin: 'sk2', hair: 'ink', hairStyle: 'crop', mood: 'smirk', horns: true },
  /** The final reviewer: locs, glasses, a slate jacket over a plum skirt; weighs it all and stamps the report. */
  reviewer: { shirt: 'ppr', pants: 'pl', skin: 'sk3', hair: 'ink', hairStyle: 'locs', mood: 'calm', glasses: true, layer: 'jacket', layerTone: 'sl', lower: 'skirt' },
} satisfies Record<string, Look>;

export type Role = keyof typeof cast;
