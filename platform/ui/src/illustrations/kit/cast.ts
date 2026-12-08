/**
 * The cast of the Guide: one look for each role.
 * The look is the same in the isometric scenes and the front-on close-ups.
 * Thus a reader sees the same people in each drawing of the Guide.
 * Each entry is the props of Person (clothes, hair, skin, glasses, horns, mood). The scene draws what each person holds.
 * They are generic, friendly and invented. They are not real people.
 * Skin tones are spread across the roles. Only the devil's advocate uses red.
 */
import type { Mood, Hair } from './Person.svelte';

export type Look = {
  shirt: string; pants: string; skin: string; hair: string; hairStyle: Hair; hairTone?: string; mood: Mood;
  glasses?: boolean; horns?: boolean; beard?: boolean; layer?: 'jacket' | 'vest' | 'cardigan'; layerTone?: string;
  lower?: 'pants' | 'skirt'; collar?: boolean;
};

export const cast = {
  /** You, the operator: a sage shirt below a sand cardigan. You decide. */
  you: { shirt: 'sg', pants: 'sl', skin: 'sk2', hair: 'ink', hairStyle: 'swoop', mood: 'calm', layer: 'cardigan', layerTone: 'sa' },
  /** The lookout on the listing dock: a sage jacket and a bob. Uses the spotlight that shows the coin to follow. */
  scout: { shirt: 'sa', pants: 'sl', skin: 'sk3', hair: 'ink', hairStyle: 'bob', mood: 'focus', layer: 'jacket', layerTone: 'sg' },
  /** The safety inspector at the checkpoint: a slate cap, a sand vest and a clipboard. */
  inspector: { shirt: 'sl', pants: 'pl', skin: 'sk1', hair: 'sl3', hairStyle: 'cap', mood: 'focus', layer: 'vest', layerTone: 'sa' },
  /** The project researcher: glasses, a bun and a plum jacket. Reads the pages and plans of the project. */
  project: { shirt: 'sa', pants: 'sl', skin: 'sk3', hair: 'ink', hairStyle: 'bun', mood: 'focus', glasses: true, layer: 'jacket', layerTone: 'pl' },
  /** The wallet data researcher: curls, a beard and a sage vest. Follows the money on the blockchain. */
  wallet: { shirt: 'sl', pants: 'pl', skin: 'sk2', hair: 'ink', hairStyle: 'curly', mood: 'smile', beard: true, layer: 'vest', layerTone: 'sg' },
  /** The social media researcher: a sand head wrap and a slate top. Listens to the chatter. */
  social: { shirt: 'sl', pants: 'sa', skin: 'sk3', hair: 'ink', hairStyle: 'wrap', hairTone: 'sa', mood: 'wonder', collar: true },
  /** The market story researcher: long auburn hair and a sand shirt. Reads the price and the news. */
  market: { shirt: 'sa', pants: 'sl', skin: 'sk1', hair: 'sa3', hairStyle: 'long', mood: 'smile', collar: true },
  /** The devil's advocate: a red jumper and two small horns. Argues the other side, on purpose. */
  devil: { shirt: 'rd', pants: 'pl', skin: 'sk2', hair: 'ink', hairStyle: 'crop', mood: 'smirk', horns: true },
  /** The final reviewer: locs, glasses, and a slate jacket over a plum skirt. Weighs all the evidence and stamps the report. */
  reviewer: { shirt: 'ppr', pants: 'pl', skin: 'sk3', hair: 'ink', hairStyle: 'locs', mood: 'calm', glasses: true, layer: 'jacket', layerTone: 'sl', lower: 'skirt' },
} satisfies Record<string, Look>;

export type Role = keyof typeof cast;
