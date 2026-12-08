/**
 * The subject contract of the shared 3D medallion. An app maps its own data to it.
 * Examples: a researched asset with its claims, or a token with its sources and signals.
 * weight is 0 to 1 (bead size). stance sets the bead colour (for: success, against: danger, neutral: muted).
 * label is the tooltip and the screen reader line of the bead.
 */
import type { Inscription } from './face';

export type SpecimenStance = 'for' | 'against' | 'neutral';
export type SpecimenNode = { id: string; weight: number; stance: SpecimenStance; label: string; source?: string };
export type SpecimenSubject = {
  id: string;
  name: string;
  symbol: string;
  /** 0 to 360. Default: a stable hue from the name. */
  hue?: number;
  /** Out of 100, a printed figure, or null. */
  score?: number | string | null;
  /** A short state word, struck into the ring (Watching, Open position). */
  stage?: string;
  inscription?: Inscription;
  nodes: SpecimenNode[];
};
